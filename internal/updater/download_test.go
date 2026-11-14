package updater

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// shortTimeouts scales the updater's two bounds down to what a test can
// wait for: total is the small requests' limit, the one that used to cover
// the whole download; stall is how long a download may go without data.
func shortTimeouts(t *testing.T, total, stall time.Duration) {
	t.Helper()
	oldTotal, oldStall := httpClient.Timeout, downloadStall
	httpClient.Timeout, downloadStall = total, stall
	t.Cleanup(func() { httpClient.Timeout, downloadStall = oldTotal, oldStall })
}

// drip serves chunks of a body with a pause before each, and then hangs if
// told to, until the client goes away.
func drip(t *testing.T, chunks int, pause time.Duration, thenHang bool) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for range chunks {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(pause):
			}
			_, _ = io.WriteString(w, "0123456789")
			w.(http.Flusher).Flush()
		}
		if thenHang {
			<-r.Context().Done()
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// A download that keeps arriving is not cut off for taking long. The
// client's 60s Timeout covered reading the body, so an update that needed
// more than a minute (15 MB at under 2 Mbit/s, more for the Mac zip) failed
// every time, at the same point (aria.fm-i24e.19.51).
func TestDownloadIsNotBoundByATotal(t *testing.T) {
	// Six chunks 60ms apart is 360ms of download against a 150ms total.
	shortTimeouts(t, 150*time.Millisecond, 2*time.Second)
	srv := drip(t, 6, 60*time.Millisecond, false)
	body, err := openDownload(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("openDownload: %v", err)
	}
	defer func() { _ = body.Close() }()
	got, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("a download still arriving was cut off after %d of 60 bytes: %v", len(got), err)
	}
	if len(got) != 60 {
		t.Errorf("read %d bytes, want 60", len(got))
	}
}

// One that stops arriving does end, and says why.
func TestDownloadThatStallsFails(t *testing.T) {
	shortTimeouts(t, time.Minute, 200*time.Millisecond)
	srv := drip(t, 2, 10*time.Millisecond, true)
	start := time.Now()
	body, err := openDownload(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("openDownload: %v", err)
	}
	defer func() { _ = body.Close() }()
	got, err := io.ReadAll(body)
	if err == nil {
		t.Fatalf("a stalled download read %d bytes and reported success", len(got))
	}
	if !strings.Contains(err.Error(), "no data for") {
		t.Errorf("the failure doesn't say the download stalled: %v", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("a stalled download took %v to give up", took)
	}
}

// Nor does a server that never answers hold it for ever.
func TestDownloadWithNoAnswerFails(t *testing.T) {
	shortTimeouts(t, time.Minute, 200*time.Millisecond)
	srv := drip(t, 0, 0, true)
	start := time.Now()
	body, err := openDownload(context.Background(), srv.URL)
	if err == nil {
		_, err = io.ReadAll(body)
		_ = body.Close()
	}
	if err == nil {
		t.Fatal("a server that never sent anything reported success")
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("it took %v to give up", took)
	}
}

// A refused asset is an error, and the caller's own cancel still works.
func TestDownloadStatusAndCancel(t *testing.T) {
	gone := httptest.NewServer(http.NotFoundHandler())
	defer gone.Close()
	if _, err := openDownload(context.Background(), gone.URL); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("a 404 gave %v", err)
	}
	srv := drip(t, 1, 10*time.Millisecond, true)
	ctx, cancel := context.WithCancel(context.Background())
	body, err := openDownload(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = body.Close() }()
	cancel()
	if _, err := io.ReadAll(body); err == nil {
		t.Error("a canceled download reported success")
	} else if strings.Contains(err.Error(), "no data for") {
		t.Errorf("a cancel was reported as a stall: %v", err)
	}
}
