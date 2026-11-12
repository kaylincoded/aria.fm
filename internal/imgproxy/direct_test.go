package imgproxy

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
)

// Image reads through the disk cache, so the second ask never reaches the
// CDN.
func TestImageCachesOnDisk(t *testing.T) {
	var hits int32
	s := newTestService(t, rtFunc(func(*http.Request) (*http.Response, error) {
		atomic.AddInt32(&hits, 1)
		return resp(200, "image/png", "PNGBYTES"), nil
	}))
	const raw = "https://i.img.example/image/abc123"
	for range 2 {
		b, err := s.Image(context.Background(), raw)
		if err != nil || string(b) != "PNGBYTES" {
			t.Fatalf("Image = %q, %v", b, err)
		}
	}
	if n := atomic.LoadInt32(&hits); n != 1 {
		t.Errorf("upstream hit %d times, want 1", n)
	}
}

// A host no provider declares is ErrNotProxied, which tells the caller to
// load it directly, and is never fetched (the SSRF guard). So is a URL that
// isn't http(s).
func TestImageRefusesUndeclaredHosts(t *testing.T) {
	s := newTestService(t, rtFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("fetched an undeclared host")
		return nil, nil
	}))
	for _, raw := range []string{"https://evil.example/x.jpg", "file:///etc/passwd", ""} {
		if _, err := s.Image(context.Background(), raw); !errors.Is(err, ErrNotProxied) {
			t.Errorf("%q: err %v, want ErrNotProxied", raw, err)
		}
	}
}

// FrostImage is the blurred rendition, computed once and cached.
func TestFrostImageIsCached(t *testing.T) {
	var hits int32
	s := newTestService(t, rtFunc(func(*http.Request) (*http.Response, error) {
		atomic.AddInt32(&hits, 1)
		return resp(200, "image/png", string(edgeImage(t))), nil
	}))
	const raw = "https://i.img.example/image/frost"
	a, err := s.FrostImage(context.Background(), raw)
	if err != nil || len(a) == 0 {
		t.Fatalf("FrostImage = %d bytes, %v", len(a), err)
	}
	b, err := s.FrostImage(context.Background(), raw)
	if err != nil || string(a) != string(b) {
		t.Fatalf("second FrostImage differs or failed: %v", err)
	}
	if n := atomic.LoadInt32(&hits); n != 1 {
		t.Errorf("upstream hit %d times, want 1", n)
	}
}

// An http URL with no host is refused like any other the proxy won't fetch
// (aria.fm-sh6: the web handler must not redirect to one; here it must not
// be fetched).
func TestImageRefusesAHostlessURL(t *testing.T) {
	s := newTestService(t, rtFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("fetched a URL with no host")
		return nil, nil
	}))
	if _, err := s.Image(context.Background(), "http:///just/a/path"); !errors.Is(err, ErrNotProxied) {
		t.Errorf("err %v, want ErrNotProxied", err)
	}
}

// A failed download is an error the caller sees, not ErrNotProxied, and
// leaves nothing in the cache: the next ask goes upstream again and can
// succeed. (The web handler turned this into a redirect to the CDN.)
func TestImageReportsAnUpstreamFailureAndCachesNothing(t *testing.T) {
	var hits int32
	status := 503
	s := newTestService(t, rtFunc(func(*http.Request) (*http.Response, error) {
		atomic.AddInt32(&hits, 1)
		return resp(status, "image/png", "BODY"), nil
	}))
	const raw = "https://i.img.example/image/broken"
	if b, err := s.Image(context.Background(), raw); err == nil || errors.Is(err, ErrNotProxied) {
		t.Fatalf("Image = %q, %v; want the upstream's failure", b, err)
	}
	status = 200
	b, err := s.Image(context.Background(), raw)
	if err != nil || string(b) != "BODY" {
		t.Fatalf("after the upstream recovered: %q, %v", b, err)
	}
	if n := atomic.LoadInt32(&hits); n != 2 {
		t.Errorf("upstream hit %d times, want 2 (the failure was not cached)", n)
	}
}
