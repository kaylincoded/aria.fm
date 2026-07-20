// Package radio turns a Spotify seed (track/artist/album/playlist) into an
// endless radio station. It resolves the initial station through librespot's
// autoplay FFI, then extends it by walking radio-apollo's paginated
// continuation, de-duplicating across pages so the queue never repeats a
// track it already served.
//
// The station's tracks are generated on demand by Spotify's autoplay engine
// — a plain fetch of the seed_to_playlist station URI yields an empty shell,
// so the autoplay context (bead aria.fm-ocrt) is the only source. Playback
// itself is the caller's job: hand the returned track URIs to
// me/player/play (URIs[]) and top up as the queue drains.
//
// All network I/O goes through the injected Backend, so the paging/dedup
// state machine is exercised in tests with recorded fixtures and no live
// session.
package radio

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrNoStation means the seed has no autoplay station and no usable
// fallback (e.g. a bare track whose primary artist couldn't be resolved).
// Callers should surface "can't start radio here" rather than an error.
var ErrNoStation = errors.New("radio: no station for seed")

// ErrExhausted means the station has no further pages and no buffered
// tracks — the (rare) end of an endless station. Callers stop extending.
var ErrExhausted = errors.New("radio: station exhausted")

// spclientHost is the HTTP host the hermes (hm://) continuation URLs are
// rewritten onto. radio-apollo advertises its next page as an hm:// URI
// (routed over the AP channel), but the same path resolves over HTTPS via
// spclient — which is all AuthedGet can reach.
const spclientHost = "https://spclient.wg.spotify.com/"

// Backend is the I/O surface radio depends on. *librespot.Session (adapted)
// satisfies it in production; tests supply a fake.
type Backend interface {
	// GetAutoplayContext resolves a seed's station, returning the autoplay
	// Context JSON. Must return ErrNoStation (wrapped) when the seed has no
	// station so Open can fall back.
	GetAutoplayContext(seedURI string) ([]byte, error)
	// AuthedGet fetches a station continuation page over HTTPS.
	AuthedGet(pageURL string) ([]byte, error)
	// PrimaryArtistURI maps a track URI to its primary-artist context URI,
	// the fallback seed for track "Song Radio" (autoplay can't continue a
	// lone track). Returns ErrNoStation when no artist is resolvable.
	PrimaryArtistURI(trackURI string) (string, error)
}

// Station is a live, paginating radio station. Not safe for concurrent use;
// the caller serializes Take calls (the app drives it from one poll loop).
type Station struct {
	// Seed is the effective seed after any track→artist fallback — useful
	// for a "Playing from X radio" label.
	Seed string

	backend Backend
	next    string          // hermes URL of the next page; "" = no more pages
	buf     []string        // fetched-but-undelivered fresh track URIs
	seen    map[string]bool // every URI ever buffered, for cross-page dedup
}

// Open resolves the initial station for seedURI. A bare track seed that has
// no autoplay station falls back to the track's primary-artist radio. The
// returned Station is primed with the first page; call Take to draw tracks.
func Open(b Backend, seedURI string) (*Station, error) {
	seed := seedURI
	raw, err := b.GetAutoplayContext(seed)
	if errors.Is(err, ErrNoStation) && isTrackURI(seed) {
		// Song Radio: autoplay continues a context, not a lone track, so
		// seed the track's primary artist instead.
		artist, aerr := b.PrimaryArtistURI(seed)
		if aerr != nil {
			return nil, ErrNoStation
		}
		seed = artist
		raw, err = b.GetAutoplayContext(seed)
	}
	if err != nil {
		return nil, err
	}

	uris, next, perr := parseContext(raw)
	if perr != nil {
		return nil, perr
	}
	s := &Station{Seed: seed, backend: b, next: next, seen: map[string]bool{}}
	s.buffer(uris)
	if len(s.buf) == 0 && s.next == "" {
		return nil, ErrNoStation
	}
	return s, nil
}

// Take returns up to n fresh (never-before-served) track URIs, fetching
// continuation pages as needed. It returns fewer than n only when the
// station is exhausted, and ErrExhausted only when it can deliver none.
func (s *Station) Take(n int) ([]string, error) {
	if n <= 0 {
		return nil, nil
	}
	out := make([]string, 0, n)
	for len(out) < n {
		if len(s.buf) > 0 {
			take := min(n-len(out), len(s.buf))
			out = append(out, s.buf[:take]...)
			s.buf = s.buf[take:]
			continue
		}
		if s.next == "" {
			break // no buffer, no more pages
		}
		if err := s.fetchNext(); err != nil {
			if len(out) > 0 {
				// Deliver what we have; the caller retries next tick.
				return out, nil
			}
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, ErrExhausted
	}
	return out, nil
}

// Exhausted reports whether the station has no buffered tracks and no
// further pages.
func (s *Station) Exhausted() bool { return len(s.buf) == 0 && s.next == "" }

// Exclude marks the given track URIs as already served: they're dropped from
// the current buffer and never returned by Take (nor re-buffered from later
// pages). Used when the caller has already queued a snapshot of the station
// and wants continuation to pick up without repeating those tracks.
func (s *Station) Exclude(uris []string) {
	ex := make(map[string]bool, len(uris))
	for _, u := range uris {
		ex[u] = true
		s.seen[u] = true
	}
	kept := s.buf[:0]
	for _, u := range s.buf {
		if !ex[u] {
			kept = append(kept, u)
		}
	}
	s.buf = kept
}

// fetchNext pulls the next continuation page into the buffer and advances
// the cursor.
func (s *Station) fetchNext() error {
	url, err := hermesToHTTPS(s.next)
	if err != nil {
		s.next = ""
		return err
	}
	raw, err := s.backend.AuthedGet(url)
	if err != nil {
		return err
	}
	uris, next, perr := parseRadioPage(raw)
	if perr != nil {
		return perr
	}
	s.next = next
	s.buffer(uris)
	return nil
}

// buffer appends only previously-unseen, non-empty URIs, recording each in
// seen so no page (including the initial context) can re-serve it.
func (s *Station) buffer(uris []string) {
	for _, u := range uris {
		if u == "" || s.seen[u] {
			continue
		}
		s.seen[u] = true
		s.buf = append(s.buf, u)
	}
}

// --- pure parsing/rewriting helpers (the tested core) ---

// autoplay Context JSON: {"uri":…,"pages":[{"nextPageUrl":…,"tracks":[{"uri":…}]}]}
type contextEnvelope struct {
	Pages []struct {
		NextPageURL string `json:"nextPageUrl"`
		Tracks      []struct {
			URI string `json:"uri"`
		} `json:"tracks"`
	} `json:"pages"`
}

// parseContext extracts the track URIs and the first non-empty continuation
// URL from an autoplay Context payload.
func parseContext(raw []byte) (uris []string, next string, err error) {
	var env contextEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, "", fmt.Errorf("radio: decode autoplay context: %w", err)
	}
	for _, p := range env.Pages {
		for _, t := range p.Tracks {
			uris = append(uris, t.URI)
		}
		if next == "" && p.NextPageURL != "" {
			next = p.NextPageURL
		}
	}
	return uris, next, nil
}

// radio-apollo page JSON: {"tracks":[{"uri":…}],"next_page_url":…}
type radioPage struct {
	Tracks []struct {
		URI string `json:"uri"`
	} `json:"tracks"`
	NextPageURL string `json:"next_page_url"`
}

// parseRadioPage extracts the track URIs and the continuation URL from a
// radio-apollo continuation page.
func parseRadioPage(raw []byte) (uris []string, next string, err error) {
	var p radioPage
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, "", fmt.Errorf("radio: decode station page: %w", err)
	}
	for _, t := range p.Tracks {
		uris = append(uris, t.URI)
	}
	return uris, p.NextPageURL, nil
}

// hermesToHTTPS rewrites an hm:// continuation URL onto the spclient HTTPS
// host so AuthedGet (HTTP-only) can reach it. A URL that is already https
// passes through; anything else is rejected.
func hermesToHTTPS(u string) (string, error) {
	if strings.HasPrefix(u, "https://") {
		return u, nil
	}
	if rest, ok := strings.CutPrefix(u, "hm://"); ok {
		return spclientHost + rest, nil
	}
	return "", fmt.Errorf("radio: unroutable continuation URL %q", u)
}

func isTrackURI(uri string) bool { return strings.HasPrefix(uri, "spotify:track:") }
