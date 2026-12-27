package webapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type quotaRT struct {
	asked  []string
	body   string
	header string
}

func (q *quotaRT) RoundTrip(r *http.Request) (*http.Response, error) {
	q.asked = append(q.asked, r.Method+" "+r.URL.Path)
	res := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: r}
	if r.URL.Path == "/v1/me/player" {
		res.StatusCode = 429
		res.Body = io.NopCloser(strings.NewReader(q.body))
		if q.header != "" {
			res.Header.Set("Retry-After", q.header)
		}
	}
	return res, nil
}

type fixedToken struct{}

func (fixedToken) GetAccessToken(context.Context) (string, error) { return "t", nil }

// aria.fm-bgo2: 1000 more requests went out in the half hour after the quota
// was used up.
func TestAUsedUpQuotaIsNotAskedAgain(t *testing.T) {
	rt := &quotaRT{body: `{"error":{"status":429,"message":"Too many requests","reason":"QUOTA_EXCEEDED"}}`, header: "43559"}
	c := New(fixedToken{})
	c.http = &http.Client{Transport: rt}
	for range 5 {
		_, err := c.GetPlaybackState(t.Context())
		until, spent := QuotaUntil(err)
		if wait := time.Until(until); !spent || wait < 12*time.Hour || wait > 13*time.Hour {
			t.Fatalf("err %v: spent %v for %v, want about 12 h", err, spent, wait)
		}
	}
	if len(rt.asked) != 1 {
		t.Errorf("asked %q, want once", rt.asked)
	}
	// Another endpoint has its own.
	if _, err := c.GetTrack(t.Context(), "3ingkfVylAi8mRt33wBCne"); err != nil {
		t.Errorf("a track was refused too: %v", err)
	}
	// So does the next account.
	c.ForgetQuota()
	_, _ = c.GetPlaybackState(t.Context())
	if len(rt.asked) != 3 {
		t.Errorf("asked %q after the quota was forgotten", rt.asked)
	}
}

func TestAQuotaWithoutARetryAfterStillWaits(t *testing.T) {
	rt := &quotaRT{body: `{"error":{"status":429,"message":"Too many requests","reason":"QUOTA_EXCEEDED"}}`}
	c := New(fixedToken{})
	c.http = &http.Client{Transport: rt}
	_, err := c.GetPlaybackState(t.Context())
	if until, spent := QuotaUntil(err); !spent || time.Until(until) < quotaWaitUnknown-time.Minute || len(rt.asked) != 1 {
		t.Errorf("until %v, spent %v, asked %d times", until, spent, len(rt.asked))
	}
}

func TestARateLimitIsNotAQuota(t *testing.T) {
	rt := &quotaRT{body: `{"error":{"status":429,"message":"API rate limit exceeded"}}`, header: "60"}
	c := New(fixedToken{})
	c.http = &http.Client{Transport: rt}
	_, err := c.GetPlaybackState(t.Context())
	var api *APIError
	if _, spent := QuotaUntil(err); spent || !errors.As(err, &api) {
		t.Errorf("err %v taken for a used-up quota", err)
	}
	_, _ = c.GetPlaybackState(t.Context())
	if len(rt.asked) != 2 {
		t.Errorf("asked %d times, want each time", len(rt.asked))
	}
}

func TestOneEndpointWhateverItsIDs(t *testing.T) {
	a := endpoint("GET", "/v1/albums/3ingkfVylAi8mRt33wBCne?market=US")
	if b := endpoint("GET", "/v1/albums/1NfR2Rl1O620fyQEXLwGBQ"); a != b || a != "GET /v1/albums/id" {
		t.Errorf("%q and %q", a, b)
	}
}
