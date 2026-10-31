package imgproxy

import (
	"context"
	"errors"
	"net/url"
)

// ErrNotProxied is Image's answer for a URL the proxy won't serve: not
// http(s), or a host no provider declares. It is ServeHTTP's 302, for a
// caller in-process: load the URL directly instead.
var ErrNotProxied = errors.New("imgproxy: not a declared provider host")

// Image returns the image at raw for a caller in the same process (the
// native app, which has no <img src> to point at Route): from the disk
// cache if present, otherwise downloaded and written through, with
// concurrent asks collapsed into one download, exactly as ServeHTTP.
func (s *Service) Image(ctx context.Context, raw string) ([]byte, error) {
	if !s.proxies(raw) {
		return nil, ErrNotProxied
	}
	data, _, err := s.fetch(ctx, raw)
	return data, err
}

// FrostImage is Image's blurred rendition, ServeHTTP's ?frost=1, cached
// beside the original.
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
