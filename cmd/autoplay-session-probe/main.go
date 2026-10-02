// Command autoplay-session-probe isolates lrs_get_autoplay_context: it brings up a
// throwaway librespot session (no playback, no cache) and asks for the
// seed's autoplay station, printing the raw FFI outcome. Used to tell a
// station-side failure apart from a dead-session failure when the app
// reports "ffi: internal error".
//
//	go run ./cmd/autoplay-session-probe spotify:track:56Tl3UgyZTqfZtvFNS31wm
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/internal/radio"
	"aria.fm/internal/secretstore"
	"aria.fm/provider/spotify"
	"aria.fm/provider/spotify/auth"
)

const deviceName = "Aria-autoplay-session-probe"

func main() {
	// -n walks the station's continuation pages and reports how deep it
	// actually goes, which is the only way to tell Spotify's real limit
	// apart from whatever batch size the app happens to ask for.
	depth := flag.Int("n", 0, "walk the station this many tracks deep instead of dumping the raw context")
	flag.Parse()
	seed := flag.Arg(0)
	if seed == "" || !strings.HasPrefix(seed, "spotify:") {
		log.Fatal("usage: autoplay-session-probe [-n N] <spotify:track|artist|album|playlist:ID>")
	}

	ctx := context.Background()
	// The librespot grant, not the Web API one — spclient 403s the latter.
	authMgr, err := auth.New(auth.Config{
		ClientID:    auth.SessionClientID,
		RedirectURI: auth.SessionRedirectURI,
		Scopes:      auth.SessionScopes,
		SecretKey:   auth.SessionTokenKey,
		Secrets:     secretstore.ForProvider(spotify.ID, spotify.LegacySecrets()),
	})
	if err != nil {
		log.Fatalf("auth.New: %v", err)
	}
	if !authMgr.IsSignedIn() {
		log.Fatal("not signed in")
	}
	token, err := authMgr.GetAccessToken(ctx)
	if err != nil {
		log.Fatalf("GetAccessToken: %v", err)
	}
	log.Printf("access token: %d chars", len(token))

	s, err := librespot.Open()
	if err != nil {
		log.Fatalf("Open: %v", err)
	}
	log.Printf("cdylib: %s (v%s)", s.Path(), s.Version())

	connected := make(chan struct{}, 1)
	s.RegisterEventHandler(func(t int, payload string) {
		log.Printf("event %d: %s", t, payload)
		if t == librespot.EventSessionConnected {
			select {
			case connected <- struct{}{}:
			default:
			}
		}
	})
	if err := s.Init(); err != nil {
		log.Fatalf("Init: %v", err)
	}
	if err := s.StartWithToken(deviceName, token, "", 0, librespot.Normalisation{}); err != nil {
		log.Fatalf("StartWithToken: %v", err)
	}
	select {
	case <-connected:
		log.Print("== session connected ==")
	case <-time.After(25 * time.Second):
		log.Fatal("timeout waiting for SESSION_CONNECTED")
	}
	defer func() { _ = s.Stop() }()
	time.Sleep(2 * time.Second)

	if *depth > 0 {
		walk(s, seed, *depth)
		return
	}

	raw, err := s.GetAutoplayContext(seed)
	if err != nil {
		log.Fatalf("GetAutoplayContext(%s): %v", seed, err)
	}
	fmt.Printf("== %d bytes ==\n%s\n", len(raw), truncate(string(raw), 1200))
}

// walk pulls up to n tracks through the same radio.Station the app uses,
// reporting where the station actually runs out (if it does) and whether
// the continuation ever repeats itself.
func walk(s *librespot.Session, seed string, n int) {
	st, err := radio.Open(probeBackend{s}, seed)
	if err != nil {
		log.Fatalf("radio.Open(%s): %v", seed, err)
	}
	seen := map[string]bool{}
	total, dupes := 0, 0
	for total < n {
		want := min(50, n-total)
		got, err := st.Take(want)
		for _, u := range got {
			if seen[u] {
				dupes++
				continue
			}
			seen[u] = true
		}
		total += len(got)
		if len(got) > 0 {
			fmt.Printf("  +%-3d  running total %d (unique %d)\n", len(got), total, len(seen))
		}
		if err != nil {
			fmt.Printf("stopped after %d: %v\n", total, err)
			break
		}
		if len(got) < want {
			fmt.Printf("station ran dry at %d (asked %d, got %d)\n", total, want, len(got))
			break
		}
	}
	fmt.Printf("\n== %d tracks, %d unique, %d repeats, exhausted=%v ==\n",
		total, len(seen), dupes, st.Exhausted())
}

// probeBackend adapts the raw session to radio.Backend. PrimaryArtistURI
// is stubbed: it only matters for a track seed with no station of its own,
// which isn't the case worth measuring here.
type probeBackend struct{ s *librespot.Session }

func (b probeBackend) GetAutoplayContext(seed string) ([]byte, error) {
	raw, err := b.s.GetAutoplayContext(seed)
	if errors.Is(err, librespot.ErrNoStation) {
		return nil, radio.ErrNoStation
	}
	return raw, err
}

func (b probeBackend) AuthedGet(url string) ([]byte, error) { return b.s.AuthedGet(url) }

func (b probeBackend) PrimaryArtistURI(string) (string, error) { return "", radio.ErrNoStation }

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
