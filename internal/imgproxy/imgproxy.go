// Package imgproxy fetches provider cover art for the app, backed by an
// on-disk cache: Image and FrostImage (direct.go) return an image from the
// cache if it is there, and otherwise download it once and write it through.
//
// It began as an http.Handler the web frontend pointed <img src> at, which is
// where the name comes from; the handler went with the frontend
// (aria.fm-i24e.19.52). What it refused then it refuses now: a URL that is
// not http(s) on a host a provider declares is ErrNotProxied, and the caller
// loads it directly.
package imgproxy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"aria.fm/sdk/host"
)

// maxImageBytes caps a single fetched image. Cover art is tens of KB; this
// is a generous ceiling that also bounds the damage from a misbehaving host.
const maxImageBytes = 8 << 20 // 8 MiB

// The proxy fetches only from the hosts the registered providers declare, the
// same rule host.SanitizeResponse applies to artwork URLs; an open proxy would
// be an SSRF hole. A leading "." covers the domain and every subdomain
// (host.DomainAllowed).

// Service is the image proxy. Construct with New.
type Service struct {
	dir     string // disk cache dir; "" disables disk caching (still proxies)
	domains []string
	http    *http.Client
	sf      singleflight.Group
}

// New creates the service rooted at cacheRoot; images are cached under
// cacheRoot/images, and an empty cacheRoot disables the disk cache. domains
// are the registered providers' declared network domains.
//
// Fetches go through host.NewSafeTransport (aria.fm-hl3n.4): https only, the
// declared domains only, and only to public addresses.
func New(cacheRoot string, domains []string) *Service {
	dir := ""
	if cacheRoot != "" {
		dir = filepath.Join(cacheRoot, "images")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Printf("imgproxy: mkdir %q: %v — running without disk cache", dir, err)
			dir = ""
		}
	}
	return &Service{
		dir:     dir,
		domains: slices.Clone(domains),
		http:    &http.Client{Transport: host.NewSafeTransport(domains), Timeout: 15 * time.Second},
	}
}

func (s *Service) hostAllowed(hostport string) bool {
	h := hostport
	if hn, _, err := net.SplitHostPort(hostport); err == nil {
		h = hn // strip any port
	}
	return host.DomainAllowed(h, s.domains)
}

type fetched struct {
	data  []byte
	ctype string
}

// fetch returns the image bytes for raw — from the disk cache if present,
// otherwise from the CDN (writing through to disk). Concurrent requests for
// the same url are collapsed into one download via singleflight.
func (s *Service) fetch(ctx context.Context, raw string) ([]byte, string, error) {
	name := hashName(raw)
	var dataPath string
	if s.dir != "" {
		dataPath = filepath.Join(s.dir, name)
		if b, err := os.ReadFile(dataPath); err == nil {
			// The content type is sniffed rather than stored in a sidecar,
			// which cost a second read and block overhead (aria.fm-92k).
			return b, sniffType(b), nil
		}
	}

	v, err, _ := s.sf.Do(raw, func() (any, error) {
		return s.download(ctx, raw, dataPath)
	})
	if err != nil {
		return nil, "", err
	}
	res := v.(*fetched)
	return res.data, res.ctype, nil
}

func (s *Service) download(ctx context.Context, raw, dataPath string) (*fetched, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes))
	if err != nil {
		return nil, err
	}
	ctype := resp.Header.Get("Content-Type")

	// Best-effort write-through; a failed cache write doesn't fail the
	// request (the bytes are already in hand).
	if dataPath != "" {
		if err := os.WriteFile(dataPath, data, 0o644); err != nil {
			log.Printf("imgproxy: cache write %q: %v", dataPath, err)
		}
	}
	return &fetched{data: data, ctype: ctype}, nil
}

// frost returns the blurred rendition of the image at raw (whose original
// bytes are data): from disk if it's been made before, else computed and
// written through. Concurrent requests collapse into one computation.
func (s *Service) frost(raw string, data []byte) ([]byte, error) {
	var path string
	if s.dir != "" {
		path = filepath.Join(s.dir, hashName(raw)+".frost")
		if b, err := os.ReadFile(path); err == nil {
			return b, nil
		}
	}
	v, err, _ := s.sf.Do(raw+"#frost", func() (any, error) {
		out, err := FrostRendition(data)
		if err != nil {
			return nil, err
		}
		if path != "" {
			if err := os.WriteFile(path, out, 0o644); err != nil {
				log.Printf("imgproxy: frost cache write %q: %v", path, err)
			}
		}
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	return v.([]byte), nil
}

// sniffType names the image type from its own bytes, so a cached image needs
// no sidecar to describe it. An unrecognized body becomes image/jpeg.
func sniffType(data []byte) string {
	ct := http.DetectContentType(data)
	if !strings.HasPrefix(ct, "image/") {
		return "image/jpeg"
	}
	return ct
}

func hashName(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
