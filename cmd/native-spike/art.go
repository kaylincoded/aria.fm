package main

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/egoist/mygo/ui"
)

// artwork holds covers by URL, decoded once each. Its map belongs to the main
// thread; downloads run beside it, a few at a time.
type artwork struct {
	update func(func())
	client *http.Client
	slots  chan struct{}
	m      map[string]*ui.Bitmap // nil while loading or after a failure
	// images is imgproxy's disk cache, lib/imageCache's /img route; nil
	// (the fixture) loads every URL directly.
	images imageSource
}

// imageSource is *imgproxy.Service.
type imageSource interface {
	Image(ctx context.Context, raw string) ([]byte, error)
	FrostImage(ctx context.Context, raw string) ([]byte, error)
}

func newArtwork(update func(func())) *artwork {
	return &artwork{
		update: update,
		client: &http.Client{Timeout: 15 * time.Second},
		slots:  make(chan struct{}, 6),
		m:      map[string]*ui.Bitmap{},
	}
}

// put holds a bitmap under url, as the fixture's covers are.
func (a *artwork) put(url string, bmp *ui.Bitmap) { a.m[url] = bmp }

// get returns the cover at url, or nil while it downloads or when it can't.
func (a *artwork) get(url string) *ui.Bitmap {
	if url == "" {
		return nil
	}
	if bmp, ok := a.m[url]; ok {
		return bmp
	}
	a.m[url] = nil
	go func() {
		a.slots <- struct{}{}
		bmp := a.fetch(url)
		<-a.slots
		if bmp != nil {
			a.update(func() { a.m[url] = bmp })
		}
	}()
	return nil
}

// fetch loads the cover at url through the image cache. Anything the cache
// won't or can't serve loads directly, as the proxy's 302 sends the browser
// to the CDN, so the cache never makes a cover fail that would have loaded.
func (a *artwork) fetch(url string) *ui.Bitmap {
	if a.images != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		data, err := a.images.Image(ctx, url)
		cancel()
		if err == nil {
			if bmp, err := ui.DecodeBitmap(data); err == nil {
				return bmp
			}
		}
	}
	return a.fetchDirect(url)
}

func (a *artwork) fetchDirect(url string) *ui.Bitmap {
	resp, err := a.client.Get(url)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil
	}
	bmp, err := ui.DecodeBitmap(data)
	if err != nil {
		return nil
	}
	return bmp
}
