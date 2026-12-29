package webapi

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// A listener's own app has a quota of requests, counted for all the apps of
// their developer account, in groups of endpoints the service does not name
// and with numbers it does not publish. Over it, every request is answered
// 429 with this reason and a Retry-After of hours, and the service asks for
// nothing more to be sent until then (aria.fm-bgo2).
const reasonQuota = "QUOTA_EXCEEDED"

// QuotaUntil is when the quota err reports as used up is back, and whether it
// reports one.
func QuotaUntil(err error) (time.Time, bool) {
	var api *APIError
	if !errors.As(err, &api) || api.Status != http.StatusTooManyRequests || api.Reason != reasonQuota {
		return time.Time{}, false
	}
	return api.RetryAt, true
}

// quotaWaitUnknown is the wait when the answer names none.
const quotaWaitUnknown = 10 * time.Minute

// quotaGate remembers the endpoints whose quota is used up, so that nothing
// is sent to them before it is back.
type quotaGate struct {
	mu    sync.Mutex
	until map[string]time.Time
}

// endpoint is method and path without the query and the ids in it, which
// share a quota.
func endpoint(method, path string) string {
	if u, err := url.Parse(path); err == nil {
		path = u.Path
	}
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if len(p) >= 20 {
			parts[i] = "id"
		}
	}
	return method + " " + strings.Join(parts, "/")
}

// check is the answer a request would get, nil when it may be sent.
func (g *quotaGate) check(ep string, now time.Time) *APIError {
	g.mu.Lock()
	defer g.mu.Unlock()
	at, ok := g.until[ep]
	if !ok {
		return nil
	}
	if !now.Before(at) {
		delete(g.until, ep)
		return nil
	}
	return &APIError{Status: http.StatusTooManyRequests, Message: "Too many requests", Reason: reasonQuota, RetryAt: at}
}

func (g *quotaGate) close(ep string, at time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.until == nil {
		g.until = map[string]time.Time{}
	}
	g.until[ep] = at
}

// ForgetQuota lets every request through again: the next account has its own.
func (c *Client) ForgetQuota() {
	c.quota.mu.Lock()
	defer c.quota.mu.Unlock()
	c.quota.until = nil
}
