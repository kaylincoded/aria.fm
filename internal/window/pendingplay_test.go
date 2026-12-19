package window

import (
	"testing"
	"time"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

// App.tsx usePlaybackCommands (aria.fm-i24e.19.4): pendingPlayUri clears
// when the playing item changes at all ("Context plays report the first
// track's URI, never the context URI, so any item change also counts"),
// when the pending URI is the one playing, and a 3s timer evicts it if the
// play never lands.

// pbEmitter is the emitter the app's events arrive through, delivering to
// the test's goroutine.
func pbEmitter(s *Shell) *emitter {
	return &emitter{update: func(fn func()) { testUpdates <- fn }, s: s}
}

// pbQuiet collects the backend calls made until the UI has been quiet for a
// moment, running the work that comes back meanwhile.
func pbQuiet(calls chan string) []string {
	var got []string
	for {
		select {
		case c := <-calls:
			got = append(got, c)
		case fn := <-testUpdates:
			landUpdate(fn)
		case <-time.After(60 * time.Millisecond):
			return got
		}
	}
}

// A context play marks the context URI pending, which no track URI ever
// equals: the hero's Play has to stop spinning once the album's first track
// is the one playing.
func TestContextPlaySpinnerClears(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	edit(s, tt, func() { s.navAlbum("al-2") })
	settle(tt)
	drain(calls)
	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	pbQuiet(calls)
	if s.pendingPlayURI == "" {
		t.Fatal("clicking Play marked nothing pending")
	}
	shot(t, tt, "ctxplay-0-clicked")
	// The album starts: the backend reports its first track playing.
	first := fixtureSongs[2] // Without Me, on al-2
	pbEmitter(s).Emit(app.WireEvent("playback:state", &types.PlaybackState{Item: &first, IsPlaying: true}))
	settle(tt)
	if s.st.track == nil || s.st.track.ID != first.ID {
		t.Fatalf("the bar didn't take the new track")
	}
	shot(t, tt, "ctxplay-1-playing")
	if s.pendingPlayURI != "" {
		t.Errorf("the album is playing and the Play button still spins: pending %q (TSX clears on any item change)", s.pendingPlayURI)
	}
}

// The same from an artist page's album card, whose Play stays pinned
// visible while it is pending.
func TestArtistAlbumCardSpinnerClears(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	drain(calls)
	a, err := s.b.GetAlbum("al-2")
	if err != nil {
		t.Fatal(err)
	}
	album := a.URI
	edit(s, tt, func() { s.playInContext(album, "") })
	settle(tt)
	if s.pendingPlayURI != album {
		t.Fatalf("pending %q, want the album's URI", s.pendingPlayURI)
	}
	first := fixtureSongs[2]
	pbEmitter(s).Emit(app.WireEvent("playback:state", &types.PlaybackState{Item: &first, IsPlaying: true}))
	settle(tt)
	if s.pendingPlayURI != "" {
		t.Errorf("pending %q after the album's first track started", s.pendingPlayURI)
	}
}

// The 3s eviction alone: a play that succeeds but never changes what is
// playing (an unavailable track, a device that didn't take it).
func TestPendingPlayEvictsAfterThreeSeconds(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	drain(calls)
	uri := fixtureSongs[0].URI
	edit(s, tt, func() { s.playURI(uri, func() error { return nil }) })
	played := ttNow(tt) // the frame the play was handled in
	settle(tt)
	advanceTo(tt, played.Add(2900*time.Millisecond))
	if s.pendingPlayURI != uri {
		t.Errorf("2.9s in, pending is %q: evicted before the TSX's 3s", s.pendingPlayURI)
	}
	tt.Advance(200 * time.Millisecond)
	settle(tt)
	if s.pendingPlayURI != "" {
		t.Errorf("3.1s after a play that never landed the row still spins: pending %q (TSX: 3s timer)", s.pendingPlayURI)
	}
}

// Paused, the window asks for no frames of its own, so the eviction has to
// ask for the one it needs.
func TestPendingPlayEvictsWhilePaused(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	edit(s, tt, func() { s.st.playerEvent(false, ttNow(tt)) })
	settleMotion(tt)
	drain(calls)
	uri := fixtureSongs[0].URI
	edit(s, tt, func() { s.playURI(uri, func() error { return nil }) })
	settle(tt)
	tt.Advance(4 * time.Second)
	if s.pendingPlayURI != "" {
		t.Errorf("paused, 4s after a play that never landed: pending %q", s.pendingPlayURI)
	}
}

// What the TSX's effect leaves pending: the same item still playing (no
// transition), and a row that is the playing item but paused (not matched),
// both until the timer; and what it clears at once: a play of the item
// already playing.
func TestPendingPlayRules(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	drain(calls)
	cur := *s.st.track
	other := fixtureSongs[0]
	if other.URI == cur.URI {
		other = fixtureSongs[1]
	}
	e := pbEmitter(s)

	// Another poll of the same item is no transition.
	edit(s, tt, func() { s.playURI(other.URI, func() error { return nil }) })
	settle(tt)
	e.Emit(app.WireEvent("playback:state", &types.PlaybackState{Item: &cur, IsPlaying: true, ProgressMs: 5000}))
	settle(tt)
	if s.pendingPlayURI != other.URI {
		t.Errorf("a poll of the item that was already playing cleared the spinner: pending %q", s.pendingPlayURI)
	}
	// The asked-for track arrives.
	e.Emit(app.WireEvent("playback:state", &types.PlaybackState{Item: &other, IsPlaying: true}))
	settle(tt)
	if s.pendingPlayURI != "" {
		t.Errorf("the track that was asked for is playing: pending %q", s.pendingPlayURI)
	}

	// The playing row clicked again: it matches at once.
	edit(s, tt, func() { s.playURI(other.URI, func() error { return nil }) })
	settle(tt)
	if s.pendingPlayURI != "" {
		t.Errorf("a play of the playing item stays pending: %q", s.pendingPlayURI)
	}

	// Paused on it, the same click waits for the player (or the timer).
	e.Emit(app.WireEvent("playback:state", &types.PlaybackState{Item: &other, IsPlaying: false}))
	settle(tt)
	tt.Advance(6 * time.Second) // out of the player's authority window
	edit(s, tt, func() { s.playURI(other.URI, func() error { return nil }) })
	settle(tt)
	if s.pendingPlayURI != other.URI {
		t.Errorf("paused on the item, a play of it isn't pending: %q", s.pendingPlayURI)
	}
	e.Emit(app.WireEvent("playback:state", &types.PlaybackState{Item: &other, IsPlaying: true}))
	settle(tt)
	if s.pendingPlayURI != "" {
		t.Errorf("it started playing: pending %q", s.pendingPlayURI)
	}
}
