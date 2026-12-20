// Command play-shape sends every shape of play request aria.fm sends, through
// the app itself, to the real player on the signed-in account, and records
// what the player did (aria.fm-9soz). It is the driver half of the
// play-shape rig; `live-proof playshape DIR` decides what it recorded, and
// scripts/live-proof-run.sh playshape runs the two under the live lock.
//
// The app is opened as the window opens it (internal/boot), minus the
// window, and every shape goes through the App method the window calls for
// it, so the request the player gets is the one a click sends. Nothing here
// builds a request of its own.
//
// It needs no one at the keyboard, but it plays music on the account for
// two or three minutes and takes this computer's device to do it. The
// material comes from the account's own library, so no catalog id is
// written here: the first saved album, the first playlist the account owns,
// the first followed artist, the first liked songs. A flag names another.
// Plays are not recorded in the listening history (ARIA_HISTORY=off).
//
//	play-shape -out DIR [-within 15s] [-album URI] [-playlist URI] [-artist URI]
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"aria.fm/app"
	"aria.fm/internal/boot"
	"aria.fm/internal/liveproof"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "play-shape: %v\n", err)
		os.Exit(2)
	}
}

// recorder is the app's emitter: each event the shapes are judged on, as a
// shapes.jsonl line, and the player's own playing, for pacing.
type recorder struct {
	sink *liveproof.ShapeSink

	mu       sync.Mutex
	last     string // the track the player last started
	paused   string // the track the player last paused on
	playing  chan string
	pausedCh chan string
	events   chan string
}

func (r *recorder) Emit(ev app.Event) {
	switch e := ev.(type) {
	case app.PlaybackChanged:
		if e.State == nil || e.State.Item == nil {
			return
		}
		var artists []string
		for _, a := range e.State.Item.Artists {
			artists = append(artists, a.URI)
		}
		r.sink.Write(liveproof.ShapeLine{K: liveproof.ShapeKindState, Playing: e.State.IsPlaying, Track: e.State.Item.URI, Artists: artists})
	case app.PlayerReported:
		switch {
		case strings.HasPrefix(e.Name, "player:"):
			var p struct {
				Track string `json:"track"`
			}
			_ = json.Unmarshal([]byte(e.Data), &p)
			r.sink.Write(liveproof.ShapeLine{K: liveproof.ShapeKindPlayer, Event: e.Name, Track: p.Track})
			r.mu.Lock()
			defer r.mu.Unlock()
			switch e.Name {
			case "player:playing":
				r.last = p.Track
				nonBlocking(r.playing, p.Track)
			case "player:paused":
				r.paused = p.Track
				nonBlocking(r.pausedCh, p.Track)
			}
		case e.Name == "connect:error":
			r.sink.Write(liveproof.ShapeLine{K: liveproof.ShapeKindEvent, Event: e.Name, Text: e.Data})
		}
	case app.RadioStarted, app.AutoplayStarted, app.PlaybackHeld, app.ExplicitSkipped:
		r.sink.Write(liveproof.ShapeLine{K: liveproof.ShapeKindEvent, Event: ev.EventName()})
		nonBlocking(r.events, ev.EventName())
	}
}

func nonBlocking(c chan string, v string) {
	select {
	case c <- v:
	default:
	}
}

// drain empties a channel, so a wait sees only what comes after it.
func drain(c chan string) {
	for {
		select {
		case <-c:
		default:
			return
		}
	}
}

// awaitOn waits for a value on c until within passes, or for one equal to
// want when want is set.
func awaitOn(c chan string, want string, within time.Duration) (string, bool) {
	deadline := time.After(within)
	for {
		select {
		case got := <-c:
			if want == "" || got == want {
				return got, true
			}
		case <-deadline:
			return "", false
		}
	}
}

type shapes struct {
	a      *app.App
	rec    *recorder
	within time.Duration
}

// send makes one shape's call, records it, and waits for the player to
// start what the shape expects, or for the window to pass, before the next
// shape: a later call must not land on top of an earlier one's start.
func (s *shapes) send(name, call string, required bool, within time.Duration, e liveproof.Expect, f func() error) {
	if within == 0 {
		within = s.within
	}
	drain(s.rec.playing)
	drain(s.rec.events)
	start := time.Now()
	l := liveproof.ShapeLine{T: start.UnixMilli(), K: liveproof.ShapeKindShape, Shape: name, Call: call,
		Required: required, WithinMs: within.Milliseconds(), Expect: &e}
	err := f()
	l.Ms = time.Since(start).Milliseconds()
	if err != nil {
		l.Err = err.Error()
		var api *webapi.APIError
		if errors.As(err, &api) {
			l.Status = api.Status
		}
	}
	s.rec.sink.Write(l)
	mark := "sent"
	if err != nil {
		mark = "call failed: " + l.Err
	}
	fmt.Printf("  %-18s %s %s\n", name, call, mark)
	got, ok := s.awaitExpected(e, within-time.Since(start))
	switch {
	case ok:
		fmt.Printf("  %-18s the player started %s\n", "", got)
	default:
		fmt.Printf("  %-18s nothing expected started within %s\n", "", within)
	}
	time.Sleep(2 * time.Second)
}

// awaitExpected paces the run: it waits until the player has done what the
// shape expects, as far as the driver can tell, or the window passes. It
// decides nothing (live-proof does, from the log), but moving on early
// cuts a shape short: an autoplay shape left two seconds instead of the
// six its track has to run was paused before it could run out.
func (s *shapes) awaitExpected(e liveproof.Expect, within time.Duration) (string, bool) {
	if e.Event == "" {
		return awaitOn(s.rec.playing, e.Track, within)
	}
	deadline := time.After(within)
	var played string
	evented := false
	for {
		if evented && played != "" {
			return played, true
		}
		select {
		case name := <-s.rec.events:
			evented = evented || name == e.Event
		case got := <-s.rec.playing:
			if e.Not == "" || got != e.Not {
				played = got
			}
		case <-deadline:
			return played, false
		}
	}
}

func (s *shapes) skip(name string, required bool, why string) {
	s.rec.sink.Write(liveproof.ShapeLine{K: liveproof.ShapeKindSkip, Shape: name, Required: required, Why: why})
	fmt.Printf("  %-18s NOT SENT: %s\n", name, why)
}

func run() error {
	out := flag.String("out", "", "the run directory to write shapes.jsonl into")
	within := flag.Duration("within", liveproof.DefaultShapeWithin, "how long each shape has for the player to start its track")
	albumURI := flag.String("album", "", "the album to play (default: the first saved album)")
	playlistURI := flag.String("playlist", "", "the playlist to play (default: the first one the account owns)")
	artistURI := flag.String("artist", "", "the artist to play (default: the first followed artist)")
	flag.Parse()
	if *out == "" {
		return errors.New("-out DIR is required")
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	// The rig plays tracks nobody chose to listen to; they do not belong
	// in the listener's own history (internal/boot's connectHistory).
	if os.Getenv("ARIA_HISTORY") == "" {
		_ = os.Setenv("ARIA_HISTORY", "off")
	}
	sink, err := liveproof.OpenShapes(filepath.Join(*out, liveproof.ShapeFile))
	if err != nil {
		return err
	}
	defer func() { _ = sink.Close() }()
	rec := &recorder{sink: sink, playing: make(chan string, 64), pausedCh: make(chan string, 8), events: make(chan string, 16)}

	a, _, err := boot.Open()
	if err != nil {
		return err
	}
	a.SetEmitter(rec)
	go a.Startup()
	defer a.Shutdown()
	if err := waitReady(a); err != nil {
		return err
	}
	fmt.Println("play-shape: signed in, the session is connected")

	m, err := gather(a, *albumURI, *playlistURI, *artistURI)
	if err != nil {
		return err
	}
	// Shuffle would make an album's first track any of them: the album
	// shape asks for the first.
	if err := a.SetShuffle(false); err != nil {
		fmt.Printf("play-shape: could not turn shuffle off (%v); the album shape may start elsewhere\n", err)
	}

	s := &shapes{a: a, rec: rec, within: *within}

	if m.album == nil || len(m.albumTracks) == 0 {
		s.skip("album", true, m.why("album"))
		s.skip("album+offset", true, m.why("album"))
	} else {
		first := m.albumTracks[0]
		s.send("album", "Play", true, 0, liveproof.Expect{Track: first},
			func() error { return a.Play(types.PlayRequest{ContextURI: m.album.URI}) })
		at := m.albumTracks[min(2, len(m.albumTracks)-1)]
		s.send("album+offset", "Play", true, 0, liveproof.Expect{Track: at},
			func() error { return a.Play(types.PlayRequest{ContextURI: m.album.URI, OffsetURI: at}) })
	}

	if m.playlist == nil || len(m.playlistTracks) == 0 {
		s.skip("playlist+offset", true, m.why("playlist"))
	} else {
		at := m.playlistTracks[min(1, len(m.playlistTracks)-1)]
		s.send("playlist+offset", "Play", true, 0, liveproof.Expect{Track: at},
			func() error { return a.Play(types.PlayRequest{ContextURI: m.playlist.URI, OffsetURI: at}) })
	}

	if m.artist == nil || len(m.top) < 3 {
		for _, n := range []string{"artist", "artist+offset", "list", "list+offset"} {
			s.skip(n, n != "artist+offset", m.why("artist"))
		}
	} else {
		s.send("artist", "Play", true, 0, liveproof.Expect{Artist: m.artist.URI},
			func() error { return a.Play(types.PlayRequest{ContextURI: m.artist.URI}) })
		// The app sends no artist context with an offset (a Popular row is
		// a list), so this shape decides nothing: it answers whether the
		// service would take one (aria.fm-4n0l's follow-up).
		s.send("artist+offset", "Play", false, 0, liveproof.Expect{Track: m.top[1]},
			func() error { return a.Play(types.PlayRequest{ContextURI: m.artist.URI, OffsetURI: m.top[1]}) })
		s.send("list", "Play", true, 0, liveproof.Expect{Track: m.top[0]},
			func() error { return a.Play(types.PlayRequest{URIs: m.top}) })
		s.send("list+offset", "Play", true, 0, liveproof.Expect{Track: m.top[2]},
			func() error { return a.Play(types.PlayRequest{URIs: m.top, OffsetURI: m.top[2]}) })
	}

	if len(m.liked) < 2 {
		for _, n := range []string{"lone", "library+offset", "station", "radio", "autoplay", "resume"} {
			s.skip(n, true, m.why("liked"))
		}
		return nil
	}
	lone := m.liked[0]
	s.send("lone", "Play", true, 0, liveproof.Expect{Track: lone.URI},
		func() error { return a.Play(types.PlayRequest{URIs: []string{lone.URI}}) })
	s.send("library+offset", "PlayFromLibrary", true, 0, liveproof.Expect{Track: m.liked[1].URI},
		func() error { return a.PlayFromLibrary(m.liked[1].URI) })

	if st, err := a.GetStation(lone.URI); err != nil || st == nil || len(st.Tracks) < 2 {
		s.skip("station", true, fmt.Sprintf("no station for %s to play from (%v)", lone.URI, err))
	} else {
		uris := make([]string, 0, len(st.Tracks))
		for _, t := range st.Tracks {
			uris = append(uris, t.URI)
		}
		// As the station page plays a row: the list from that row on.
		s.send("station", "PlayStation", true, 0, liveproof.Expect{Track: uris[1]},
			func() error { return a.PlayStation(lone.URI, uris[1:]) })
	}
	s.send("radio", "StartRadio", true, 0, liveproof.Expect{Event: "radio:started"},
		func() error { return a.StartRadio(lone.URI) })

	// Autoplay: a lone track started near its end, so the list runs out
	// and the app's picks have to follow it.
	if a.GetSettings().Playback.Autoplay == "off" {
		s.skip("autoplay", false, "autoplay is off in Preferences ▸ Playback")
	} else if lone.DurationMs < 20_000 {
		s.skip("autoplay", true, "the first liked song is too short to start near its end")
	} else {
		s.send("autoplay", "Play", true, *within+15*time.Second, liveproof.Expect{Event: "autoplay:started", Not: lone.URI},
			func() error {
				return a.Play(types.PlayRequest{URIs: []string{lone.URI}, PositionMs: lone.DurationMs - 6_000})
			})
	}

	// Resume: pause what is playing, wait for the player to say it paused,
	// and resume it.
	rec.mu.Lock()
	current := rec.last
	rec.mu.Unlock()
	if current == "" {
		s.skip("resume", true, "nothing was playing to pause and resume")
		return nil
	}
	drain(rec.pausedCh)
	if err := a.Pause(); err != nil {
		s.skip("resume", true, "the pause before it failed: "+err.Error())
		return nil
	}
	if _, ok := awaitOn(rec.pausedCh, "", 10*time.Second); !ok {
		s.skip("resume", true, "the player never said it paused")
		return nil
	}
	time.Sleep(2 * time.Second)
	s.send("resume", "Resume", true, 0, liveproof.Expect{Track: current}, a.Resume)
	_ = a.Pause()
	time.Sleep(time.Second)
	return nil
}

// waitReady waits until the app is signed in and its session connected.
func waitReady(a *app.App) error {
	if !a.IsSignedIn() {
		return errors.New("aria.fm isn't signed in; sign in once in the app, then rerun")
	}
	deadline := time.Now().Add(90 * time.Second)
	for a.GetSessionState().State != app.SessionConnected {
		if time.Now().After(deadline) {
			return fmt.Errorf("the playback session is still %q after 90s", a.GetSessionState().State)
		}
		time.Sleep(250 * time.Millisecond)
	}
	return nil
}

// material is what the shapes play, from the account's own library.
type material struct {
	album          *types.Album
	albumTracks    []string
	playlist       *types.Playlist
	playlistTracks []string
	artist         *types.Artist
	top            []string
	liked          []types.Track
	whyNot         map[string]string
}

func (m *material) why(k string) string {
	if w := m.whyNot[k]; w != "" {
		return w
	}
	return "no " + k + " to play"
}

// isTrack is a playable track's URI, not an episode's or a local file's.
func isTrack(uri string) bool { return strings.Contains(uri, ":track:") }

func gather(a *app.App, albumURI, playlistURI, artistURI string) (*material, error) {
	m := &material{whyNot: map[string]string{}}
	idOf := func(uri string) string { return uri[strings.LastIndex(uri, ":")+1:] }

	if albumURI == "" {
		if all, err := a.GetSavedAlbumsAll(); err != nil {
			m.whyNot["album"] = "could not read the saved albums: " + err.Error()
		} else if len(all) == 0 {
			m.whyNot["album"] = "the account has no saved album; name one with -album"
		} else {
			albumURI = all[0].URI
		}
	}
	if albumURI != "" {
		if al, err := a.GetAlbum(idOf(albumURI)); err != nil {
			m.whyNot["album"] = "could not read " + albumURI + ": " + err.Error()
		} else if tracks, err := a.GetAlbumTracksAll(idOf(albumURI), 0); err != nil {
			m.whyNot["album"] = "could not read the tracks of " + albumURI + ": " + err.Error()
		} else {
			m.album = al
			for _, t := range tracks {
				if isTrack(t.URI) {
					m.albumTracks = append(m.albumTracks, t.URI)
				}
			}
		}
	}

	if playlistURI == "" {
		if all, err := a.GetMyPlaylistsAll(); err != nil {
			m.whyNot["playlist"] = "could not read the playlists: " + err.Error()
		} else {
			uid, _ := a.GetCurrentUserID()
			for _, p := range all {
				if p.Owner.ID == uid && p.Tracks != nil && p.Tracks.Total >= 2 {
					playlistURI = p.URI
					break
				}
			}
			if playlistURI == "" {
				m.whyNot["playlist"] = "the account owns no playlist of two or more tracks; name one with -playlist"
			}
		}
	}
	if playlistURI != "" {
		if p, err := a.GetPlaylist(idOf(playlistURI)); err != nil {
			m.whyNot["playlist"] = "could not read " + playlistURI + ": " + err.Error()
		} else {
			total := 50
			if p.Tracks != nil && p.Tracks.Total < total {
				total = p.Tracks.Total
			}
			if items, err := a.GetPlaylistTracksAll(idOf(playlistURI), 0, total); err != nil {
				m.whyNot["playlist"] = "could not read the tracks of " + playlistURI + ": " + err.Error()
			} else {
				m.playlist = p
				for _, it := range items {
					if it.Track != nil && isTrack(it.Track.URI) {
						m.playlistTracks = append(m.playlistTracks, it.Track.URI)
					}
				}
			}
		}
	}

	if artistURI == "" {
		if all, err := a.GetFollowedArtistsAll(); err != nil {
			m.whyNot["artist"] = "could not read the followed artists: " + err.Error()
		} else if len(all) == 0 {
			m.whyNot["artist"] = "the account follows no artist; name one with -artist"
		} else {
			artistURI = all[0].URI
		}
	}
	if artistURI != "" {
		if ar, err := a.GetArtist(idOf(artistURI)); err != nil {
			m.whyNot["artist"] = "could not read " + artistURI + ": " + err.Error()
		} else if top, err := a.GetArtistTopTracks(idOf(artistURI)); err != nil {
			m.whyNot["artist"] = "could not read the top tracks of " + artistURI + ": " + err.Error()
		} else {
			m.artist = ar
			for _, t := range top {
				if isTrack(t.URI) {
					m.top = append(m.top, t.URI)
				}
			}
			if len(m.top) < 3 {
				m.whyNot["artist"] = fmt.Sprintf("%s has %d top track(s); the list shapes need three", artistURI, len(m.top))
			}
		}
	}

	if page, err := a.GetSavedTracks(10, 0); err != nil {
		m.whyNot["liked"] = "could not read the liked songs: " + err.Error()
	} else {
		for _, it := range page.Items {
			if isTrack(it.Track.URI) {
				m.liked = append(m.liked, it.Track)
			}
		}
		if len(m.liked) < 2 {
			m.whyNot["liked"] = "the account has fewer than two liked songs"
		}
	}
	return m, nil
}
