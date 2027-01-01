package webapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// renewing holds a token and gives next for a refused one.
type renewing struct {
	held, next string
	err        error
	renewed    int
}

func (r *renewing) GetAccessToken(context.Context) (string, error) { return r.held, nil }

func (r *renewing) RenewAccessToken(_ context.Context, refused string) (string, error) {
	r.renewed++
	if r.err != nil {
		return "", r.err
	}
	if refused == r.held {
		r.held = r.next
	}
	return r.held, nil
}

// gatekeeper takes only the token "good", and keeps what it was sent.
type gatekeeper struct{ tokens, bodies []string }

func (g *gatekeeper) RoundTrip(r *http.Request) (*http.Response, error) {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	g.tokens = append(g.tokens, token)
	if r.Body != nil {
		b, _ := io.ReadAll(r.Body)
		g.bodies = append(g.bodies, string(b))
	}
	res := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: r}
	if token != "good" {
		res.StatusCode = 401
		res.Body = io.NopCloser(strings.NewReader(`{"error":{"status":401,"message":"Missing/invalid/expired access token"}}`))
	}
	return res, nil
}

// aria.fm-kw5t.6: after a long sleep every request went out with the same
// dead token, each refused.
func TestARefusedTokenIsRenewedAndTheRequestSentAgain(t *testing.T) {
	src, rt := &renewing{held: "stale", next: "good"}, &gatekeeper{}
	c := New(src)
	c.http = &http.Client{Transport: rt}
	if _, err := c.doRaw(t.Context(), "PUT", "/v1/me/player/play", map[string]string{"a": "b"}, nil); err != nil {
		t.Fatalf("refused: %v", err)
	}
	if got := strings.Join(rt.tokens, " "); got != "stale good" {
		t.Errorf("sent the tokens %q, want the stale one and then the good", got)
	}
	if len(rt.bodies) != 2 || rt.bodies[0] != `{"a":"b"}` || rt.bodies[1] != rt.bodies[0] {
		t.Errorf("sent the bodies %q, want the same twice", rt.bodies)
	}
}

func TestARefusalStandsWithNoOtherToken(t *testing.T) {
	for name, src := range map[string]*renewing{
		"the same token":  {held: "stale", next: "stale"},
		"a failed renew":  {held: "stale", err: errors.New("offline")},
		"another bad one": {held: "stale", next: "bad"},
	} {
		rt := &gatekeeper{}
		c := New(src)
		c.http = &http.Client{Transport: rt}
		_, err := c.GetPlaybackState(t.Context())
		var api *APIError
		if !errors.As(err, &api) || api.Status != 401 {
			t.Errorf("%s: err %v, want the 401", name, err)
		}
		if len(rt.tokens) > 2 || src.renewed != 1 {
			t.Errorf("%s: sent %d times, renewed %d", name, len(rt.tokens), src.renewed)
		}
	}
}

func TestTheQuotaWaitIsWallClockTime(t *testing.T) {
	rt := &quotaRT{body: `{"error":{"status":429,"message":"Too many requests","reason":"QUOTA_EXCEEDED"}}`, header: "43559"}
	c := New(fixedToken{})
	c.http = &http.Client{Transport: rt}
	_, err := c.GetPlaybackState(t.Context())
	if until, spent := QuotaUntil(err); !spent || until != until.Round(0) {
		t.Errorf("spent %v until %v, want a time without a monotonic reading", spent, until)
	}
}
