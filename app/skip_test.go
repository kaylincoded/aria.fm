package app

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/pkg/types"
)

// aria.fm-dpa4.1. Presses on Next and Previous with this computer playing:
// shown at once, sent as two runs a burst, held against the Web API's
// lagging answers. Driven through pollPlayback and the player's events.

// skipRig is an explicitRig whose queue names the song playing, and whose
// later runs of a burst wait for the test to send them.
type skipRig struct {
	*explicitRig
	q       *anchoredQueue
	tt      *testing.T
	fmu     sync.Mutex
	flushes []func()
}

func newSkipRig(t *testing.T, allowExplicit bool) *skipRig {
	t.Helper()
	r := &skipRig{explicitRig: newExplicitRig(t, allowExplicit)}
	r.q = &anchoredQueue{queueAhead: r.queue}
	r.a.api = r.q
	r.a.skipAfter = func(_ time.Duration, f func()) {
		r.fmu.Lock()
		r.flushes = append(r.flushes, f)
		r.fmu.Unlock()
	}
	return r
}

// anchoredQueue is a queueAhead that names the song playing too, as the
// service does.
type anchoredQueue struct {
	*queueAhead
	cur *types.Track
}

func (q *anchoredQueue) GetQueue(ctx context.Context) (*types.Queue, error) {
	out, err := q.queueAhead.GetQueue(ctx)
	if out != nil {
		q.qmu.Lock()
		out.CurrentlyPlaying = q.cur
		q.qmu.Unlock()
	}
	return out, err
}

// playing polls with cur playing at progressMs and reads the queue, whose
// songs after it are next.
func (r *skipRig) playing(cur *types.Track, progressMs int, next ...types.Track) {
	r.poll(time.Second, cur, progressMs)
	r.q.qmu.Lock()
	r.q.cur = cur
	r.q.qmu.Unlock()
	r.queue.set(next...)
	if _, err := r.a.GetQueue(); err != nil {
		r.t().Fatal(err)
	}
}

func (r *skipRig) t() *testing.T { return r.tt }

// press presses Next (1) or Previous (-1) a moment after the last press.
func (r *skipRig) press(dir int) {
	r.clock.Add(150)
	var err error
	if dir > 0 {
		err = r.a.Next()
	} else {
		err = r.a.Previous()
	}
	if err != nil {
		r.t().Fatalf("press %d: %v", dir, err)
	}
}

// flush sends the rest of the bursts, as their timers would.
func (r *skipRig) flush() {
	r.clock.Add(skipFlushAfter.Milliseconds())
	r.fmu.Lock()
	fs := r.flushes
	r.flushes = nil
	r.fmu.Unlock()
	for _, f := range fs {
		f()
	}
}

// shown is the song the bar was last told is playing.
func (r *skipRig) shown() string {
	d, ok := r.em.last("playback:state")
	if !ok {
		return ""
	}
	ps, _ := d.(*types.PlaybackState)
	if ps == nil || ps.Item == nil {
		return ""
	}
	return ps.Item.Name
}

// sent is how many times the player was told Next and Previous.
func (r *skipRig) sent() (next, prev int) {
	r.player.mu.Lock()
	defer r.player.mu.Unlock()
	return r.player.nextCalls, r.player.prevCalls
}

// changed is the player's word that it moved to tr.
func (r *skipRig) changed(tr *types.Track) {
	b, _ := json.Marshal(map[string]string{"track": tr.URI, "name": tr.Name})
	r.a.handleLibrespotEvent(librespot.EventPlayerTrackChanged, string(b))
}

func tracks(ids ...string) []types.Track {
	out := make([]types.Track, len(ids))
	for i, id := range ids {
		out[i] = *historyTrack(id)
	}
	return out
}

// A burst of four presses on Next: each shows its song at once, the first
// goes to the player at once and the other three together once the presses
// stop.
func TestABurstOfNextsShowsEachSongAndGoesOutAsTwoRuns(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	r.playing(historyTrack("a"), 30_000, tracks("b", "c", "d", "e", "f")...)

	r.press(1)
	if got := r.shown(); got != "Track b" {
		t.Fatalf("after one press the bar shows %q, want Track b", got)
	}
	if n, _ := r.sent(); n != 1 {
		t.Fatalf("the first press of a burst sent %d skips, want 1 at once", n)
	}
	if d, ok := r.em.last("playback:skip-shown"); !ok || d != "track:b" {
		t.Errorf("the bar was not told the press is loading Track b: %v", d)
	}
	for _, want := range []string{"Track c", "Track d", "Track e"} {
		r.press(1)
		if got := r.shown(); got != want {
			t.Fatalf("the bar shows %q, want %q", got, want)
		}
	}
	if n, _ := r.sent(); n != 1 {
		t.Fatalf("mid-burst the player was told %d skips, want still 1", n)
	}
	r.flush()
	if n, _ := r.sent(); n != 4 {
		t.Errorf("after the burst the player was told %d skips, want 4", n)
	}
}

// The Web API names the songs a burst went past for a while after it: the
// bar keeps the song the presses went to until an answer names it.
func TestALaggingAnswerDoesNotWalkTheBarBack(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	r.playing(historyTrack("a"), 30_000, tracks("b", "c", "d")...)
	r.press(1)
	r.press(1)
	r.press(1)
	r.flush()
	for _, lag := range []string{"a", "b", "c"} {
		r.poll(200*time.Millisecond, historyTrack(lag), 0)
		if got := r.shown(); got != "Track d" {
			t.Fatalf("an answer naming Track %s took the bar to %q, want Track d", lag, got)
		}
	}
	r.poll(200*time.Millisecond, historyTrack("d"), 100)
	if r.a.skipKnown() {
		t.Errorf("an answer naming the song the presses went to did not end the intent")
	}
	r.poll(time.Second, historyTrack("c"), 0) // the service changes its mind
	if got := r.shown(); got != "Track c" {
		t.Errorf("with the intent over, the bar shows %q, want the service's Track c", got)
	}
}

// Previous within three seconds of a song's start steps back through the
// songs played; past that it starts the song again, the player's own rule.
func TestPreviousStartsTheSongAgainAndThenStepsBack(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	r.playing(historyTrack("a"), 30_000, tracks("b", "c")...)
	r.playing(historyTrack("b"), 1_000, tracks("c")...)
	r.a.handleLibrespotEvent(librespot.EventPlayerPlaying, `{"track":"track:b","position_ms":"40000"}`)

	r.press(-1)
	if got := r.shown(); got != "Track b" {
		t.Fatalf("Previous 40 s in shows %q, want Track b started again", got)
	}
	d, _ := r.em.last("playback:state")
	if ps := d.(*types.PlaybackState); ps.ProgressMs != 0 {
		t.Errorf("Previous 40 s in shows the song at %d ms, want 0", ps.ProgressMs)
	}
	if _, p := r.sent(); p != 1 {
		t.Fatalf("Previous 40 s in sent %d, want 1 at once", p)
	}
	r.press(-1)
	if got := r.shown(); got != "Track a" {
		t.Fatalf("a second Previous shows %q, want Track a", got)
	}
	r.flush()
	if _, p := r.sent(); p != 2 {
		t.Errorf("after the burst the player was told Previous %d times, want 2", p)
	}
}

// Previous that starts the song again is a seek, not a load: the player
// says nothing more than "seeked", so a bar told the song was loading kept
// its spinner and its clock until the load timed out (aria.fm-dpa4.1).
func TestPreviousThatStartsTheSongAgainShowsNoLoad(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	r.playing(historyTrack("a"), 30_000, tracks("b", "c")...)
	r.playing(historyTrack("b"), 1_000, tracks("c")...)
	r.a.handleLibrespotEvent(librespot.EventPlayerPlaying, `{"track":"track:b","position_ms":"75000"}`)

	r.press(-1)
	if n := len(r.playerEvents("playback:skip-shown")); n != 0 {
		t.Errorf("Previous 75 s in told the bar a song was loading %d times, want 0", n)
	}
	d, _ := r.em.last("playback:state")
	if ps := d.(*types.PlaybackState); !ps.IsPlaying || ps.ProgressMs != 0 {
		t.Errorf("Previous 75 s in shows playing=%v at %d ms, want playing at 0", ps.IsPlaying, ps.ProgressMs)
	}
	r.press(-1)
	if n := len(r.playerEvents("playback:skip-shown")); n != 1 {
		t.Errorf("the Previous that steps back told the bar of a load %d times, want 1", n)
	}
}

// A press that goes back and forth sends only where it ends up.
func TestPressesThatCancelSendNothingMore(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	r.playing(historyTrack("a"), 1_000, tracks("b", "c")...)
	r.press(1)
	r.press(1)
	r.press(-1)
	if got := r.shown(); got != "Track b" {
		t.Fatalf("Next, Next, Previous shows %q, want Track b", got)
	}
	r.flush()
	if n, p := r.sent(); n != 1 || p != 0 {
		t.Errorf("Next, Next, Previous sent %d Next and %d Previous, want 1 and 0", n, p)
	}
}

// With explicit content off, a song marked explicit is never shown, and
// the skip past it goes with the press, not after the song has started.
func TestNextPassesASongMarkedExplicit(t *testing.T) {
	r := newSkipRig(t, false)
	r.tt = t
	r.playing(historyTrack("a"), 30_000, append([]types.Track{*marked("b")}, tracks("c")...)...)
	r.press(1)
	if got := r.shown(); got != "Track c" {
		t.Fatalf("Next before a song marked explicit shows %q, want Track c", got)
	}
	if n, _ := r.sent(); n != 2 {
		t.Fatalf("Next past a song marked explicit sent %d skips, want 2 together", n)
	}
	r.changed(marked("b")) // on the way past it
	time.Sleep(50 * time.Millisecond)
	if n, _ := r.sent(); n != 2 {
		t.Errorf("the explicit skip moved off a song the presses were already past: %d skips", n)
	}
}

// A queue that is not the song playing's says nothing about what comes
// next: the press goes out, the bar waits for the player.
func TestAStaleQueueShowsNothingAhead(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	r.playing(historyTrack("a"), 30_000, tracks("b", "c")...)
	r.q.qmu.Lock()
	r.q.cur = historyTrack("z")
	r.q.qmu.Unlock()
	if _, err := r.a.GetQueue(); err != nil {
		t.Fatal(err)
	}
	r.press(1)
	if got := r.shown(); got != "Track a" {
		t.Fatalf("with a stale queue the press showed %q, want the bar left on Track a", got)
	}
	if n, _ := r.sent(); n != 1 {
		t.Fatalf("with a stale queue the press sent %d skips, want 1", n)
	}
	r.poll(200*time.Millisecond, historyTrack("y"), 0)
	if got := r.shown(); got != "Track a" {
		t.Fatalf("before the player said where it went the bar took the service's %q", got)
	}
	r.changed(historyTrack("x"))
	r.poll(200*time.Millisecond, historyTrack("x"), 0)
	if got := r.shown(); got != "Track x" {
		t.Errorf("once the player said where it went the bar shows %q, want Track x", got)
	}
}

// The player going to a song the presses did not ask for knows better.
func TestThePlayerGoingElsewhereEndsTheIntent(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	r.playing(historyTrack("a"), 30_000, tracks("b", "c")...)
	r.press(1)
	r.changed(historyTrack("q"))
	if r.a.skipKnown() {
		t.Fatal("a song neither shown nor passed did not end the intent")
	}
	r.poll(200*time.Millisecond, historyTrack("q"), 0)
	if got := r.shown(); got != "Track q" {
		t.Errorf("the bar shows %q, want the player's Track q", got)
	}
}

// Nothing heard and no load under way for skipHoldIdle: the bar is the
// polls' again.
func TestAnIntentNothingAnswersEnds(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	r.playing(historyTrack("a"), 30_000, tracks("b")...)
	r.press(1)
	r.clock.Add((skipHoldIdle + time.Second).Milliseconds())
	r.a.skipExpire()
	if r.a.skipKnown() {
		t.Fatal("an intent nothing answered outlived skipHoldIdle")
	}
}

// A load under way holds the intent however long it takes: the player is
// asking the service again for the song (aria.fm-dpa4.2).
func TestALoadHoldsTheIntent(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	r.playing(historyTrack("a"), 30_000, tracks("b")...)
	r.press(1)
	r.a.handleLibrespotEvent(librespot.EventPlayerOther, `{"kind":"loading","track":"track:b","position_ms":"0"}`)
	r.clock.Add((skipHoldIdle * 4).Milliseconds())
	r.a.skipExpire()
	r.poll(time.Second, historyTrack("a"), 32_000)
	if got := r.shown(); got != "Track b" {
		t.Errorf("30 s into a load the bar shows %q, want Track b", got)
	}
}

// Playback moving to another device ends the intent.
func TestAnotherDeviceEndsTheIntent(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	r.playing(historyTrack("a"), 30_000, tracks("b")...)
	r.press(1)
	r.clock.Add(1000)
	ps := &types.PlaybackState{IsPlaying: true, Item: historyTrack("p")}
	ps.Device.ID = "phone"
	r.api.set(ps)
	r.a.pollPlayback()
	if r.a.skipKnown() {
		t.Errorf("playback on another device did not end the intent")
	}
}

// The song a burst's first skip loads can start before the rest go out:
// its playing is kept from the bar, whose clock would run on the song
// shown with another one sounding. The song shown playing is passed on.
func TestASongPassedOnTheWayIsKeptFromTheBar(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	r.playing(historyTrack("a"), 30_000, tracks("b", "c", "d")...)
	r.press(1)
	r.press(1)
	before := len(r.playerEvents("player:playing"))
	r.changed(historyTrack("b"))
	r.a.handleLibrespotEvent(librespot.EventPlayerPlaying, `{"track":"track:b","position_ms":"0"}`)
	if got := len(r.playerEvents("player:playing")); got != before {
		t.Fatalf("the playing of Track b, passed on the way to Track c, reached the bar")
	}
	r.flush()
	r.changed(historyTrack("c"))
	r.a.handleLibrespotEvent(librespot.EventPlayerPlaying, `{"track":"track:c","position_ms":"0"}`)
	if got := len(r.playerEvents("player:playing")); got != before+1 {
		t.Errorf("the playing of Track c, the song shown, did not reach the bar")
	}
}

// playerEvents is the player events of this name the window was given.
func (r *skipRig) playerEvents(name string) []string {
	r.em.mu.Lock()
	defer r.em.mu.Unlock()
	var out []string
	for _, e := range r.em.events {
		if e.name == name {
			out = append(out, e.name)
		}
	}
	return out
}

// After a burst lands, Previous steps back through every song it went
// past, as the player does, not to where the burst began.
func TestPreviousAfterABurstStepsBackThroughTheSongsPassed(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	r.playing(historyTrack("a"), 30_000, tracks("b", "c", "d")...)
	r.press(1)
	r.press(1)
	r.press(1)
	r.flush()
	r.changed(historyTrack("d"))
	r.poll(300*time.Millisecond, historyTrack("d"), 0) // lands
	if r.a.skipKnown() {
		t.Fatal("setup: the burst did not land")
	}
	r.clock.Add(5000)
	r.press(-1)
	if got := r.shown(); got != "Track c" {
		t.Errorf("Previous just after a burst from Track a to Track d shows %q, want Track c", got)
	}
}

// A press soon after a burst lands, before the queue is read again, still
// sees ahead: the old snapshot has the songs after the new one.
func TestAPressAfterABurstSeesAheadInTheOldQueue(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	r.playing(historyTrack("a"), 30_000, tracks("b", "c", "d", "e")...)
	r.press(1)
	r.press(1)
	r.flush()
	r.changed(historyTrack("c"))
	r.poll(300*time.Millisecond, historyTrack("c"), 0)
	r.clock.Add(2000)
	r.press(1)
	if got := r.shown(); got != "Track d" {
		t.Errorf("a press after landing on Track c shows %q, want Track d from the old queue", got)
	}
}

// Every press the intent takes says so, past the queue known too: the bar
// times a load's wait from the last press (aria.fm-dpa4.8).
func TestEveryPressSaysSoPastTheQueueKnown(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	r.playing(historyTrack("a"), 30_000, tracks("b")...)
	for i := 0; i < 4; i++ {
		r.press(1)
	}
	if n := len(r.playerEvents("playback:skip-pressed")); n != 4 {
		t.Errorf("4 presses, two past the queue known, said so %d times, want 4", n)
	}
}
