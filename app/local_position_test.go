package app

import (
	"testing"
	"time"

	"aria.fm/pkg/types"
)

// aria.fm-bcl6: a frozen resume must prefer librespot's own position over
// lastState.ProgressMs, the cloud poll's older view.

func TestParsePlayerPositionReadsTheStringEncodedField(t *testing.T) {
	// The shape librespot-ffi actually emits: position_ms is a STRING.
	uri, ms, ok := parsePlayerPosition(`{"track":"spotify:track:4Iyx7bZAmSJdEhkem2YI1V","position_ms":"4623"}`)
	if !ok {
		t.Fatal("a well-formed paused payload did not parse")
	}
	if uri != "spotify:track:4Iyx7bZAmSJdEhkem2YI1V" {
		t.Errorf("uri = %q", uri)
	}
	if ms != 4623 {
		t.Errorf("ms = %d, want 4623", ms)
	}
}

func TestParsePlayerPositionRejectsWhatItCannotRead(t *testing.T) {
	for name, payload := range map[string]string{
		"no position (the player:stopped shape)": `{"track":"spotify:track:x"}`,
		"no track":                               `{"position_ms":"100"}`,
		"not json":                               `nonsense`,
		"non-numeric position":                   `{"track":"spotify:track:x","position_ms":"12.5"}`,
		"negative":                               `{"track":"spotify:track:x","position_ms":"-1"}`,
		"absurd":                                 `{"track":"spotify:track:x","position_ms":"999999999999"}`,
	} {
		if _, _, ok := parsePlayerPosition(payload); ok {
			t.Errorf("%s: parsed when it should not have", name)
		}
	}
}

func TestPausedPositionDoesNotDrift(t *testing.T) {
	p := localPosition{ms: 4623, at: time.Now().Add(-10 * time.Second), playing: false, valid: true}
	if got := p.resolve(time.Now()); got != 4623 {
		t.Errorf("a paused player moved: %d, want 4623", got)
	}
}

func TestPlayingPositionAdvancesWithTheClock(t *testing.T) {
	// player:playing reports the point playback resumed FROM and then says
	// nothing, so a reading two seconds old is two seconds stale.
	p := localPosition{ms: 1000, at: time.Now().Add(-2 * time.Second), playing: true, valid: true}
	got := p.resolve(time.Now())
	if got < 2900 || got > 3100 {
		t.Errorf("resolve = %d, want ~3000", got)
	}
}

func TestPinLocalPositionStopsTheAdvance(t *testing.T) {
	a := &App{}
	a.localPos = localPosition{uri: "spotify:track:x", ms: 1000, at: time.Now().Add(-2 * time.Second), playing: true, valid: true}

	a.pinLocalPosition()

	first, ok := a.localPositionForLocked("spotify:track:x", 0)
	if !ok {
		t.Fatal("no reading after pin")
	}
	if first < 2900 || first > 3100 {
		t.Fatalf("pinned at %d, want ~3000", first)
	}
	// The whole point: a long freeze must not keep the number climbing.
	a.localPos.at = time.Now().Add(-30 * time.Second)
	second, _ := a.localPositionForLocked("spotify:track:x", 0)
	if second != first {
		t.Errorf("position kept advancing through the freeze: %d then %d", first, second)
	}
}

func TestLocalPositionOnlyAnswersForItsOwnTrack(t *testing.T) {
	a := &App{}
	a.localPos = localPosition{uri: "spotify:track:x", ms: 4623, playing: false, valid: true}

	if _, ok := a.localPositionForLocked("spotify:track:OTHER", 0); ok {
		t.Error("answered for a track it has no reading for")
	}
	if _, ok := a.localPositionForLocked("", 0); ok {
		t.Error("answered for an empty uri")
	}
}

func TestLocalPositionIsClampedToTheTrackLength(t *testing.T) {
	a := &App{}
	a.localPos = localPosition{uri: "spotify:track:x", ms: 1000, at: time.Now().Add(-time.Hour), playing: true, valid: true}

	got, ok := a.localPositionForLocked("spotify:track:x", 195_173)
	if !ok {
		t.Fatal("no reading")
	}
	if got != 195_173 {
		t.Errorf("got %d, want the track length 195173", got)
	}
}

// The aria.fm-bcl6 regression, with numbers from a real capture.
func TestFrozenResumePrefersLibrespotOverTheStaleSnapshot(t *testing.T) {
	a := &App{}
	a.playbackFrozen = true
	a.playerStopped = true
	a.stoppedURI = "spotify:track:4Iyx7bZAmSJdEhkem2YI1V"
	a.lastState = &types.PlaybackState{
		ProgressMs: 3931, // what the cloud poll had
		Item:       &types.Track{URI: "spotify:track:4Iyx7bZAmSJdEhkem2YI1V", DurationMs: 195_173},
		Context:    &types.PlaybackContext{Type: "album", URI: "spotify:album:7jjlMjo4AjtUfPEN6oku4J"},
	}
	// what librespot last reported, paused so it is exact
	a.localPos = localPosition{uri: "spotify:track:4Iyx7bZAmSJdEhkem2YI1V", ms: 4623, at: time.Now(), playing: false, valid: true}

	opts := a.frozenResumeOptions()
	if opts == nil {
		t.Fatal("a frozen snapshot produced no resume")
	}
	if opts.PositionMs == 3931 {
		t.Fatal("resumed from the stale cloud snapshot — this is aria.fm-bcl6")
	}
	if opts.PositionMs != 4623 {
		t.Errorf("PositionMs = %d, want 4623", opts.PositionMs)
	}
	if opts.ContextURI != "spotify:album:7jjlMjo4AjtUfPEN6oku4J" {
		t.Errorf("lost the album context: %q", opts.ContextURI)
	}
}

func TestFrozenResumeFallsBackToTheSnapshotWithNoLocalReading(t *testing.T) {
	a := &App{}
	a.playbackFrozen = true
	a.playerStopped = true
	a.stoppedURI = "spotify:track:x"
	a.lastState = &types.PlaybackState{
		ProgressMs: 3931,
		Item:       &types.Track{URI: "spotify:track:x", DurationMs: 195_173},
	}
	// localPos left zero: nothing has been reported this session.

	opts := a.frozenResumeOptions()
	if opts == nil {
		t.Fatal("a frozen snapshot produced no resume")
	}
	if opts.PositionMs != 3931 {
		t.Errorf("PositionMs = %d, want the snapshot's 3931", opts.PositionMs)
	}
}

func TestNothingFrozenMeansNoRestart(t *testing.T) {
	a := &App{}
	a.lastState = &types.PlaybackState{
		ProgressMs: 1000,
		Item:       &types.Track{URI: "spotify:track:x"},
	}
	if opts := a.frozenResumeOptions(); opts != nil {
		t.Errorf("restarted a snapshot that was never frozen: %+v", opts)
	}
}

func TestNoteLocalPositionIgnoresAPayloadItCannotRead(t *testing.T) {
	a := &App{}
	a.noteLocalPosition(`{"track":"spotify:track:x","position_ms":"4623"}`, false)
	a.noteLocalPosition(`{"track":"spotify:track:x"}`, true) // the stopped shape

	got, ok := a.localPositionForLocked("spotify:track:x", 0)
	if !ok {
		t.Fatal("lost the good reading")
	}
	if got != 4623 {
		t.Errorf("a payload with no position overwrote a good reading: %d", got)
	}
}

// A similar song the service added after an album still names that album as
// its context, which does not hold it: asked for there, the album starts
// over from its first song.
func TestAResumedSongIsAskedForInAnAlbumThatHoldsIt(t *testing.T) {
	const own, ranOut = "x:album:own", "x:album:ranout"
	for _, tc := range []struct{ name, songs, context, want string }{
		{"added after the album", own, ranOut, own},
		{"on the album", ranOut, ranOut, ranOut},
		{"album not known", "", ranOut, ranOut},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := &types.Track{URI: "x:track:x", DurationMs: 195_173}
			item.Album.URI = tc.songs
			state := &types.PlaybackState{
				IsPlaying: true, ProgressMs: 75_198, Item: item,
				Context: &types.PlaybackContext{Type: "album", URI: tc.context},
			}
			a := &App{playbackFrozen: true, playerStopped: true, stoppedURI: item.URI, lastState: state}
			opts := a.frozenResumeOptions()
			if opts == nil || opts.Offset == nil {
				t.Fatalf("no resume in a context: %+v", opts)
			}
			if opts.ContextURI != tc.want || opts.Offset.URI != item.URI || opts.PositionMs != 75_198 {
				t.Errorf("asked for %s in %s at %d, want it in %s at 75198", opts.Offset.URI, opts.ContextURI, opts.PositionMs, tc.want)
			}

			b := &App{lastState: state}
			if !b.captureResumeLocked() || b.resumeOnReconnect.context.URI != tc.want {
				t.Errorf("a reconnect would ask in %+v, want %s", b.resumeOnReconnect.context, tc.want)
			}
		})
	}
}
