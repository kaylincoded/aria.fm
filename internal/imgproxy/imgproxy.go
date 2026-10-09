// Package imgproxy is an http.Handler that serves provider cover art from a
// same-origin route, backed by an on-disk cache. The frontend points
// <img src> at "/img?u=<cdn-url>", so the browser's image pipeline and HTTP
// cache do the work and the Go disk cache backs cold starts.
//
// Any URL the proxy won't or can't serve (disallowed host, fetch failure) gets
// a 302 to the original CDN URL, so the proxy never makes an image fail that
// would otherwise have loaded.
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
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"aria.fm/sdk/host"
)

// Route is the asset-server path this service mounts at. The frontend builds
// "<Route>?u=<encoded cdn url>"; keep it in sync with the ROUTE constant in
// frontend/src/lib/imageCache.ts.
const Route = "/img"

// maxImageBytes caps a single fetched image. Cover art is tens of KB; this
// is a generous ceiling that also bounds the damage from a misbehaving host.
const maxImageBytes = 8 << 20 // 8 MiB

// The proxy fetches only from the hosts the registered providers declare, the
// same rule host.SanitizeResponse applies to artwork URLs; an open proxy would
// be an SSRF hole. Anything else is redirected to load directly. A leading "."
// covers the domain and every subdomain (host.DomainAllowed).

// CSPSources renders the allowlist as Content-Security-Policy img-src source
// expressions. They have to agree: CSP matches img-src against the target of
// the proxy's 302 fallback, so an unnamed host's fallback is blocked exactly
// when it fires (aria.fm-9mnj).
//
// ".cdn.example" becomes both "https://cdn.example" and "https://*.cdn.example":
// a CSP wildcard covers subdomains only.
func (s *Service) CSPSources() []string {
	srcs := make([]string, 0, 2*len(s.domains))
	for _, d := range s.domains {
		if base, ok := strings.CutPrefix(d, "."); ok {
			srcs = append(srcs, "https://"+base, "https://*."+base)
			continue
		}
		srcs = append(srcs, "https://"+d)
	}
	return srcs
}

// Service is the image proxy. Construct with New and mount at Route.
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

// ServiceName returns the service's name for logging.
func (s *Service) ServiceName() string { return "imgproxy" }

func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("u")
	if raw == "" {
		http.Error(w, "missing u parameter", http.StatusBadRequest)
		return
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		// Require a real http(s) host: the non-allowlisted path below 302s to
		// raw, so a host-less or non-http(s) target must not reach it and turn
		// this into an open redirect (aria.fm-sh6).
		http.Error(w, "invalid url", http.StatusBadRequest)
		return
	}
	if !s.hostAllowed(u.Host) {
		// Not a declared provider host: let the browser load it directly.
		http.Redirect(w, r, raw, http.StatusFound)
		return
	}

	data, ctype, err := s.fetch(r.Context(), raw)
	if err != nil {
		// Fall back to a direct load so the image still appears.
		log.Printf("imgproxy: %s: %v — redirecting to direct load", raw, err)
		http.Redirect(w, r, raw, http.StatusFound)
		return
	}
	if r.URL.Query().Get("frost") != "" {
		// Blurred rendition (see frost.go). A failure is a 404, not a
		// redirect: the CDN has nothing blurred to fall back to.
		frost, err := s.frost(raw, data)
		if err != nil {
			log.Printf("imgproxy: frost %s: %v", raw, err)
			http.Error(w, "frost unavailable", http.StatusNotFound)
			return
		}
		data, ctype = frost, "image/jpeg"
	}
	if ctype == "" {
		ctype = "image/jpeg"
	}
	w.Header().Set("Content-Type", ctype)
	// Cover art is immutable per URL; the disk cache backs the case where the
	// browser cache misses or ignores this header.
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
	_, _ = w.Write(data)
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
	defer resp.Body.Close()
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
// no sidecar to describe it. An unrecognized body becomes image/jpeg, the
// handler's default, since a browser refuses to render octet-stream.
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
