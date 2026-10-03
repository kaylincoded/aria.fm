// Package upstream measures how long aria.fm spends waiting on the services
// behind it, so the perf gate can tell aria.fm's own time from theirs
// (aria.fm-lf48.17).
//
// Busy is the time at least one tracked request was in flight: a union of
// intervals, not a sum, so pages fetched concurrently count once. A request
// is in flight from the moment it is sent until its body is read to the end
// or closed.
package upstream

import (
	"io"
	"net/http"
	"sync"
	"time"
)

var (
	mu       sync.Mutex
	inflight int
	since    time.Time
	busy     time.Duration
	now      = time.Now
)

func begin() {
	mu.Lock()
	if inflight == 0 {
		since = now()
	}
	inflight++
	mu.Unlock()
}

func end() {
	mu.Lock()
	inflight--
	if inflight == 0 {
		busy += now().Sub(since)
	}
	mu.Unlock()
}

// Busy returns the total time any tracked request has been in flight since
// the process started, including an interval still open.
func Busy() time.Duration {
	mu.Lock()
	defer mu.Unlock()
	b := busy
	if inflight > 0 {
		b += now().Sub(since)
	}
	return b
}

// Transport wraps next so its requests count towards Busy. A nil next is
// http.DefaultTransport.
func Transport(next http.RoundTripper) http.RoundTripper {
	if next == nil {
		next = http.DefaultTransport
	}
	return transport{next}
}

type transport struct{ next http.RoundTripper }

func (t transport) RoundTrip(req *http.Request) (*http.Response, error) {
	begin()
	resp, err := t.next.RoundTrip(req)
	if err != nil {
		end()
		return nil, err
	}
	resp.Body = &body{ReadCloser: resp.Body}
	return resp, nil
}

// body ends the request's interval once, at EOF or Close, whichever comes
// first.
type body struct {
	io.ReadCloser
	once sync.Once
}

func (b *body) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF {
		b.once.Do(end)
	}
	return n, err
}

func (b *body) Close() error {
	b.once.Do(end)
	return b.ReadCloser.Close()
}
