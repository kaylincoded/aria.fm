package main

import (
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

func (a *artwork) fetch(url string) *ui.Bitmap {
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
