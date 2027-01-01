package window

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"aria.fm/internal/imgproxy"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// fakeImages is imgproxy.Service as artwork sees it.
type fakeImages struct {
	data         []byte
	proxied      bool
	image, frost atomic.Int32
}

func (f *fakeImages) Image(context.Context, string) ([]byte, error) {
	f.image.Add(1)
	if !f.proxied {
		return nil, imgproxy.ErrNotProxied
	}
	return f.data, nil
}

func (f *fakeImages) FrostImage(context.Context, string) ([]byte, error) {
	f.frost.Add(1)
	if !f.proxied {
		return nil, imgproxy.ErrNotProxied
	}
	return f.data, nil
}

// await runs the artwork's updates until cond holds.
func await(t *testing.T, updates chan func(), cond func() bool) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for !cond() {
		select {
		case fn := <-updates:
			fn()
		case <-deadline:
			t.Fatal("timed out")
		}
	}
}

// Covers come through imgproxy's disk cache (lib/imageCache's /img route),
// not a fresh download each launch.
func TestArtworkUsesTheImageCache(t *testing.T) {
	updates := make(chan func(), 8)
	a := newArtwork(func(fn func()) { updates <- fn })
	img := &fakeImages{data: pngBytes(t), proxied: true}
	a.images = img
	const url = "https://i.scdn.co/image/abc"
	a.get(url)
	await(t, updates, func() bool { return a.m[url] != nil })
	a.frost(url)
	await(t, updates, func() bool { return a.m["frost:"+url] != nil })
	if img.image.Load() != 1 || img.frost.Load() != 1 {
		t.Fatalf("image %d, frost %d calls", img.image.Load(), img.frost.Load())
	}
}

// A URL the proxy won't serve loads directly, as the proxy's 302 does; its
// frost has nothing to fall back to, as the 0.8.x app's 404.
func TestArtworkLoadsUnproxiedURLsDirectly(t *testing.T) {
	data := pngBytes(t)
	var direct atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		direct.Add(1)
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	updates := make(chan func(), 8)
	a := newArtwork(func(fn func()) { updates <- fn })
	a.images = &fakeImages{proxied: false}
	a.get(srv.URL)
	await(t, updates, func() bool { return a.m[srv.URL] != nil })
	if direct.Load() != 1 {
		t.Fatalf("%d direct loads", direct.Load())
	}
	if bmp, _, _ := a.renderFrost(srv.URL); bmp != nil {
		t.Error("frosted an unproxied URL")
	}
}
