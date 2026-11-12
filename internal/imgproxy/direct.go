package imgproxy

import (
	"context"
	"errors"
	"net/url"
)

// ErrNotProxied is Image's answer for a URL the proxy won't serve: not
// http(s), with no host, or on a host no provider declares. The caller
// loads the URL directly instead (the web handler answered these with a 302
// to the URL, or a 400 for one with no host, aria.fm-sh6).
var ErrNotProxied = errors.New("imgproxy: not a declared provider host")

// Image returns the image at raw: from the disk cache if present, otherwise
// downloaded and written through, with concurrent asks collapsed into one
// download. A failed download is an error and caches nothing.
func (s *Service) Image(ctx context.Context, raw string) ([]byte, error) {
	if !s.proxies(raw) {
		return nil, ErrNotProxied
	}
	data, _, err := s.fetch(ctx, raw)
	return data, err
}

// FrostImage is Image's blurred rendition (frost.go), a JPEG cached beside
// the original.
func (s *Service) FrostImage(ctx context.Context, raw string) ([]byte, error) {
	data, err := s.Image(ctx, raw)
	if err != nil {
		return nil, err
	}
	return s.frost(raw, data)
}

// proxies reports whether raw is a URL the proxy fetches: a real http(s)
// host that a provider declares.
func (s *Service) proxies(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	return s.hostAllowed(u.Host)
}
