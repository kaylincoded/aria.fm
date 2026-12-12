package app

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"aria.fm/internal/settings"
	"aria.fm/pkg/types"
)

// aria.fm-0hrx.14. These drive pollPlayback and the player's track-change
// word themselves: the skipping is in the wiring.

// explicitRig is a historyRig with a settings file, and the fake player and
// the emitter the skipping is seen through. A skip starts a burst of polls
// in the background that outlives the test, so the clock they read is one
// they can read while the test moves it.
type explicitRig struct {
	*historyRig
	queue *queueAhead
	clock atomic.Int64
}

func newExplicitRig(t *testing.T, allow bool) *explicitRig {
	t.Helper()
	r := &explicitRig{historyRig: newHistoryRig(t)}
	// Installed before the first poll: the background reads share it.
	r.queue = &queueAhead{scriptedPlayback: r.api}
	r.a.api = r.queue
	r.clock.Store(r.now.UnixMilli())
	r.a.nowFn = func() time.Time { return time.UnixMilli(r.clock.Load()) }
	r.a.settings = settings.Open(t.TempDir())
	if err := r.a.settings.Update(func(s *settings.Settings) { s.Playback.ExplicitOff = !allow }); err != nil {
		t.Fatal(err)
	}
	return r
}

// poll moves the clock on by step and polls with tr playing at progressMs.
func (r *explicitRig) poll(step time.Duration, tr *types.Track, progressMs int) {
	r.state(step, tr, progressMs, true)
}

// state is poll for a song that is playing or paused.
func (r *explicitRig) state(step time.Duration, tr *types.Track, progressMs int, playing bool) {
	r.clock.Add(step.Milliseconds())
	ps := &types.PlaybackState{
		IsPlaying: playing, ProgressMs: progressMs, Item: tr,
		Context: &types.PlaybackContext{Type: "playlist", URI: "playlist:p"},
	}
	ps.Device.ID = "aria-device"
	r.api.set(ps)
	r.a.pollPlayback()
}

// queueAhead is a scripted account whose queue is these songs, a new
// snapshot for each asker as the service gives.
type queueAhead struct {
	*scriptedPlayback
	qmu  sync.Mutex
	next []types.Track
}

func (q *queueAhead) GetQueue(context.Context) (*types.Queue, error) {
	q.qmu.Lock()
	defer q.qmu.Unlock()
	return &types.Queue{Queue: append([]types.Track(nil), q.next...)}, nil
}

func (q *queueAhead) set(next ...types.Track) {
	q.qmu.Lock()
	q.next = next
	q.qmu.Unlock()
}

// marked is historyTrack with the service's explicit mark.
func marked(id string) *types.Track {
	tr := historyTrack(id)
	tr.Explicit = true
	return tr
}

// skips is the songs the window was told were skipped, by name.
func (r *explicitRig) skips() []string {
	r.em.mu.Lock()
	defer r.em.mu.Unlock()
	var out []string
	for _, e := range r.em.events {
		if e.name == "playback:explicit-skipped" {
			out = append(out, e.data.(types.Track).Name)
		}
	}
	return out
}

// shown is the song of the last snapshot the window was given.
func (r *explicitRig) shown() string {
	data, ok := r.em.last("playback:state")
	if ps, _ := data.(*types.PlaybackState); ok && ps != nil && ps.Item != nil {
		return ps.Item.Name
	}
	return ""
}

func TestExplicitSongsPlayUnlessSwitchedOff(t *testing.T) {
	r := newExplicitRig(t, true)
	r.poll(2*time.Second, historyTrack("a"), 0)
	r.poll(2*time.Second, marked("b"), 0)
	if next, pause := r.player.moves(); next != 0 || pause != 0 || len(r.skips()) != 0 || r.shown() != "Track b" {
		t.Errorf("with explicit content allowed: %d skips, %d pauses, told %v, the bar on %q", next, pause, r.skips(), r.shown())
	}
	// A file from before the switch has no word on it, and plays them.
	if (settings.Settings{}).Playback.ExplicitOff || settings.Defaults().Playback.ExplicitOff {
		t.Error("explicit content is off for a listener who never asked")
	}
}

func TestAnExplicitSongIsSkippedOnceAndSaidSo(t *testing.T) {
	r := newExplicitRig(t, false)
	r.poll(2*time.Second, historyTrack("a"), 0)
	r.poll(2*time.Second, marked("b"), 0)
	if next, pause := r.player.moves(); next != 1 || pause != 0 {
		t.Fatalf("an explicit song arrived: %d skips, %d pauses, want one skip", next, pause)
	}
	if got := r.skips(); len(got) != 1 || got[0] != "Track b" {
		t.Errorf("the window was told %v, want Track b once", got)
	}
	// The bar never names it, and it is no play.
	if got := r.shown(); got != "Track a" {
		t.Errorf("the bar is on %q, want it left on Track a", got)
	}
	// The account still reports it for a moment: the skip is on its way.
	r.poll(500*time.Millisecond, marked("b"), 500)
	r.poll(500*time.Millisecond, marked("b"), 1000)
	if next, pause := r.player.moves(); next != 1 || pause != 0 || len(r.skips()) != 1 {
		t.Errorf("while the skip lands: %d skips, %d pauses, told %v", next, pause, r.skips())
	}
	r.poll(2*time.Second, historyTrack("c"), 0)
	if got := r.shown(); got != "Track c" {
		t.Errorf("after the skip the bar is on %q", got)
	}
	// The same song come round again is skipped again.
	r.poll(2*time.Second, marked("b"), 0)
	if next, _ := r.player.moves(); next != 2 || len(r.skips()) != 2 {
		t.Errorf("the song came round again: %d skips, told %v", next, r.skips())
	}
	for _, p := range r.plays(t) {
		if p.TrackName == "Track b" {
			t.Errorf("the skipped song is in the play log: %+v", p)
		}
	}
}

// Skipping the only song of a list on repeat lands on it again: playback
// stops on it, as often as it is started.
func TestAnExplicitSongThatWillNotSkipIsPaused(t *testing.T) {
	r := newExplicitRig(t, false)
	r.poll(2*time.Second, historyTrack("a"), 0)
	r.poll(2*time.Second, marked("b"), 0)
	r.poll(explicitGrace, marked("b"), 4000)
	if next, pause := r.player.moves(); next != 1 || pause != 1 {
		t.Fatalf("still on it after the grace: %d skips, %d pauses, want one of each", next, pause)
	}
	// Paused on it, nothing sounds and nothing more is done.
	r.state(10*time.Second, marked("b"), 4000, false)
	if next, pause := r.player.moves(); next != 1 || pause != 1 {
		t.Errorf("paused on it: %d skips, %d pauses", next, pause)
	}
	// Started again by hand, it is paused again and said so again.
	r.poll(2*time.Second, marked("b"), 4000)
	if next, pause := r.player.moves(); next != 1 || pause != 2 || len(r.skips()) != 3 {
		t.Errorf("started again: %d skips, %d pauses, told %v", next, pause, r.skips())
	}
}

// The player says it moved to a song before the account does. One the
// queue marked explicit is skipped on that word, and the account's
// snapshot of it a moment later is not a second skip.
func TestAnExplicitSongTheQueueNamedIsSkippedOnThePlayersWord(t *testing.T) {
	r := newExplicitRig(t, false)
	r.poll(2*time.Second, historyTrack("a"), 0)
	r.queue.set(*marked("b"), *historyTrack("c"))
	if _, err := r.a.GetQueue(); err != nil {
		t.Fatal(err)
	}
	r.a.explicitChanged(`{"track":"provider:track:c","name":"Track c"}`)
	r.a.explicitChanged(`{"track":"","name":""}`)
	r.a.explicitChanged(`not json`)
	if next, _ := r.player.moves(); next != 0 {
		t.Fatalf("a song with no mark was skipped on the player's word: %d", next)
	}
	r.a.explicitChanged(`{"track":"provider:track:b","name":"Track b"}`)
	if next, _ := r.player.moves(); next != 1 || len(r.skips()) != 1 || r.skips()[0] != "Track b" {
		t.Fatalf("on the player's word: %d skips, told %v", next, r.skips())
	}
	r.poll(300*time.Millisecond, marked("b"), 0)
	if next, pause := r.player.moves(); next != 1 || pause != 0 || len(r.skips()) != 1 {
		t.Errorf("the account's snapshot of the same song: %d skips, %d pauses, told %v", next, pause, r.skips())
	}
	// Allowed again, the player's word skips nothing.
	if err := r.a.SetAllowExplicit(true); err != nil || r.a.GetSettings().Playback.ExplicitOff {
		t.Fatalf("allowing explicit content: %v, stored off=%v", err, r.a.GetSettings().Playback.ExplicitOff)
	}
	r.poll(2*time.Second, historyTrack("c"), 0)
	r.a.explicitChanged(`{"track":"provider:track:b","name":"Track b"}`)
	r.poll(2*time.Second, marked("b"), 0)
	if next, _ := r.player.moves(); next != 1 || r.shown() != "Track b" {
		t.Errorf("allowed again: %d skips, the bar on %q", next, r.shown())
	}
}

func TestTrackIDIsTheEndOfAURI(t *testing.T) {
	for in, want := range map[string]string{"provider:track:abc": "abc", "abc": "abc", "": "", "a:": ""} {
		if got := trackID(in); got != want {
			t.Errorf("trackID(%q) = %q, want %q", in, got, want)
		}
	}
}

// Switching explicit content off stores it, and with no settings file
// there is nothing to store it in.
func TestSetAllowExplicitStoresTheSwitch(t *testing.T) {
	r := newExplicitRig(t, true)
	if err := r.a.SetAllowExplicit(false); err != nil || !r.a.GetSettings().Playback.ExplicitOff {
		t.Errorf("switching it off: %v, stored off=%v", err, r.a.GetSettings().Playback.ExplicitOff)
	}
	reopened := settings.Open(filepath.Dir(r.a.SettingsPath()))
	if !reopened.Get().Playback.ExplicitOff {
		t.Error("the switch did not reach the file")
	}
	bare, _, _, _ := lifecycleApp(t)
	if err := bare.SetAllowExplicit(false); err == nil {
		t.Error("with no settings store the switch reported no failure")
	}
	if bare.explicitOff() {
		t.Error("with no settings store explicit content reads as off")
	}
}
