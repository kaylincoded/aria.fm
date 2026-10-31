package imgproxy

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
)

// Image is ServeHTTP's fetch for a caller in-process (the native app): the
// same disk cache, so the second ask never reaches the CDN.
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

// A host no provider declares is the proxy's 302: ErrNotProxied tells the
// caller to load it directly. So is a URL that isn't http(s).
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

// FrostImage is ?frost=1: the blurred rendition, computed once and cached.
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
