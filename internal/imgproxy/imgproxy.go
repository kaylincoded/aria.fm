// Package imgproxy is a Wails v3 ServeHTTP service that serves provider cover
// art from a same-origin route, backed by an on-disk cache. The frontend
// points <img src> at "/img?u=<cdn-url>" instead of fetching the bytes into
// a blob + IndexedDB on the JS side — the WebView's native image pipeline
// and HTTP cache do the work, and the Go disk cache backs cold starts.
//
// Safety net: any URL the proxy won't or can't serve (disallowed host, fetch
// failure) is answered with a 302 redirect to the original CDN URL, so the
// WebView loads it directly. Worst case the proxy is a no-op — it never makes
// an image fail that would otherwise have loaded.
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

// The proxy fetches only from the hosts the registered providers declare
// (their manifests' network domains), the same rule the SDK applies to every
// artwork URL a provider returns (host.SanitizeResponse). An open proxy would
// be an SSRF hole; anything else is redirected to load directly in the
// WebView instead. A domain with a leading "." covers itself and every
// subdomain (host.DomainAllowed).

// CSPSources renders the allowlist as Content-Security-Policy img-src source
// expressions, so the policy is derived from this list rather than repeating
// it. They have to agree: the proxy 302s anything it cannot serve to the
// original URL, and CSP matches img-src against the target of that redirect —
// so a host the proxy will fetch but the policy does not name has a fallback
// that is blocked exactly when it fires (aria.fm-9mnj).
//
// ".cdn.example" is both "https://cdn.example" and "https://*.cdn.example":
// a CSP wildcard covers subdomains only, and the domain rule covers the bare
// name too.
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

// Service is the image proxy. Construct with New and register via
// application.NewServiceWithOptions(svc, application.ServiceOptions{Route: imgproxy.Route}).
type Service struct {
	dir     string // disk cache dir; "" disables disk caching (still proxies)
	domains []string
	http    *http.Client
	sf      singleflight.Group
}

// New creates the service rooted at cacheRoot. Images are cached under
// cacheRoot/images. An empty cacheRoot disables the disk cache; the proxy
// still works (every request fetches). domains are the hosts it may fetch
// from: the registered providers' declared network domains.
//
// Fetches go through host.NewSafeTransport (aria.fm-hl3n.4): https only, the
// declared domains only, every resolved address public, and the connection
// made to the address that was checked, never via a proxy.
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

// ServiceName is used by Wails for logging/debugging.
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
		// Not a declared provider host — don't proxy it; let the WebView
		// load it directly. (Covers e.g. profile avatars hosted elsewhere.)
		http.Redirect(w, r, raw, http.StatusFound)
		return
	}

	data, ctype, err := s.fetch(r.Context(), raw)
	if err != nil {
		// Proxy/cache miss couldn't be served — fall back to a direct load
		// so the image still appears. Never worse than not having a proxy.
		log.Printf("imgproxy: %s: %v — redirecting to direct load", raw, err)
		http.Redirect(w, r, raw, http.StatusFound)
		return
	}
	if r.URL.Query().Get("frost") != "" {
		// Blurred rendition (see frost.go). Purely decorative, so a failure
		// here is a 404 rather than a redirect — the panel just shows no
		// frost; the CDN has nothing blurred to fall back to.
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
	// Cover art is immutable per URL, so let the WebView cache it for a long
	// time — a repeat render then never re-hits this handler. The disk cache
	// backs the case where the WebView cache misses or ignores this header.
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
			// One read, not two. The content type used to live in a .ct
			// sidecar beside every image; it is derivable from the bytes,
			// so the second ReadFile on the hot render path bought nothing.
			// It was not free either: 10,097 sidecars holding ~10 bytes each
			// occupied 40 MB of block overhead (aria.fm-92k).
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
// no sidecar to describe it.
//
// http.DetectContentType knows JPEG, PNG, GIF and WebP, which is everything
// Spotify serves as cover art. Anything it cannot place comes back as
// application/octet-stream, which a browser will refuse to render — so an
// unrecognised body falls back to the same image/jpeg default the handler
// has always applied to a missing content type. The proxy's contract is that
// it never makes an image fail that would otherwise have loaded.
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
