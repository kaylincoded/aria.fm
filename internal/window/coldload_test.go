package window

import (
	"testing"

	"aria.fm/pkg/types"
)

// e2e/cold-load.spec.ts. playback:state is emitted only on a change, so a
// window that opens mid-track seeds the bar from CurrentPlaybackSnapshot
// (aria.fm-31dr); a live event that came first wins over the seed.
func TestColdLoadSeedsTheBar(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, true) // idle: nothing playing yet
	ps := &types.PlaybackState{IsPlaying: true, ProgressMs: 42_000, Item: &types.Track{
		URI: "spotify:track:abc", Name: "A Track That Is Playing", DurationMs: 210_000,
		Artists: []types.Artist{{URI: "spotify:artist:a", Name: "An Artist"}},
	}}
	onShell(s, tt, func() { s.seedPlayback(ps, testNow(tt)) })
	settle(tt)
	for _, want := range []string{"A Track That Is Playing", "An Artist"} {
		if !tt.HasText(want) {
			t.Errorf("the seeded bar lacks %q", want)
		}
	}
	if _, ok := tt.Find("Next"); !ok {
		t.Error("no Next with the metadata present")
	}

	// The fresher event first, then a stale seed: the event stays.
	fresh := *ps
	item := *ps.Item
	item.Name = "The Fresher Event Track"
	fresh.Item = &item
	onShell(s, tt, func() { s.st.apply(&fresh, testNow(tt)) })
	onShell(s, tt, func() { s.seedPlayback(ps, testNow(tt)) })
	settle(tt)
	if !tt.HasText("The Fresher Event Track") {
		t.Errorf("the seed overwrote the event: %q", tt.Texts())
	}
}
