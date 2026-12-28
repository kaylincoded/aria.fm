package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/internal/settings"
	"aria.fm/internal/soloist"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// fakeSolo keeps what it was told.
type fakeSolo struct {
	mu   sync.Mutex
	told []string
}

func (f *fakeSolo) say(s string, a ...any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.told = append(f.told, fmt.Sprintf(s, a...))
	return nil
}
func (f *fakeSolo) Play() error           { return f.say("play") }
func (f *fakeSolo) Pause() error          { return f.say("pause") }
func (f *fakeSolo) Next() error           { return f.say("next") }
func (f *fakeSolo) Prev() error           { return f.say("prev") }
func (f *fakeSolo) Seek(ms int) error     { return f.say("seek %d", ms) }
func (f *fakeSolo) SetVolume(v int) error { return f.say("volume %d", v) }
func (f *fakeSolo) Activate() error       { return f.say("activate") }

func (f *fakeSolo) Device() string { return "solo-device" }

func (f *fakeSolo) take() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.told
	f.told = nil
	return t
}

type soloRig struct {
	*explicitRig
	solo *fakeSolo
}

func newSoloRig(t *testing.T) *soloRig {
	r := &soloRig{explicitRig: newExplicitRig(t, true), solo: &fakeSolo{}}
	r.a.librespot = &engine{player: r.player}
	r.a.pendingVolume, r.a.volumeSet = 40, true
	return r
}

// signedIn is Soloist signed in and playing track, its own device known.
func (r *soloRig) signedIn(track string) soloist.Status {
	s := soloist.Status{SignedIn: true, Active: true, Volume: 40, State: soloist.Playing, Track: trackURI(track), Name: track}
	r.a.onSoloist(r.solo, s)
	r.a.mu.Lock()
	r.a.ariaDeviceID = "solo-device"
	r.a.mu.Unlock()
	r.solo.take()
	return s
}

func (r *soloRig) names(prefix string) []string {
	r.em.mu.Lock()
	defer r.em.mu.Unlock()
	var out []string
	for _, e := range r.em.events {
		if len(e.name) >= len(prefix) && e.name[:len(prefix)] == prefix {
			out = append(out, e.name)
		}
	}
	return out
}

func soon(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("never: %s", what)
		}
	}
}

func TestTheTransportGoesToSoloistWhileItStandsIn(t *testing.T) {
	r := newSoloRig(t)
	r.signedIn("a")
	ps := &types.PlaybackState{IsPlaying: true, Item: historyTrack("a")}
	ps.Device.ID = "solo-device"
	r.a.mu.Lock()
	r.a.lastState = ps
	r.a.mu.Unlock()
	for _, do := range []func() error{r.a.Pause, r.a.Next, r.a.Previous, func() error { return r.a.Seek(5000) }} {
		if err := do(); err != nil {
			t.Error(err)
		}
	}
	if got := r.solo.take(); !slices.Equal(got, []string{"pause", "next", "prev", "seek 5000"}) {
		t.Errorf("told Soloist %q", got)
	}
	if next, pause := r.player.moves(); next+pause != 0 {
		t.Errorf("the engine was told too: %d, %d", next, pause)
	}

	r.a.setStandIn(nil)
	if err := r.a.librespot.Pause(); err != nil {
		t.Fatal(err)
	}
	if _, pause := r.player.moves(); pause != 1 || len(r.solo.take()) != 0 {
		t.Error("the transport did not go back to the engine")
	}
}

// It begins at full volume unless it is made active and told first.
func TestAPlayReachesSoloistAtTheListenersVolume(t *testing.T) {
	r := newSoloRig(t)
	r.a.onSoloist(r.solo, soloist.Status{SignedIn: true, Volume: 100})
	r.a.mu.Lock()
	r.a.ariaDeviceID = "solo-device"
	r.a.mu.Unlock()
	if err := r.a.playWithRetry(webapi.PlayOptions{URIs: []string{trackURI("a"), trackURI("b")}, DeviceID: "solo-device"}); err != nil {
		t.Fatal(err)
	}
	if got := r.solo.take(); !slices.Equal(got, []string{"activate", "volume 40"}) {
		t.Errorf("before the play, told Soloist %q", got)
	}
}

func TestAVolumeSoloistTookFromItsStreamIsPutBackAndAPhonesIsKept(t *testing.T) {
	r := newSoloRig(t)
	s := r.signedIn("a")
	s.Volume = 100 // just after it began to play
	r.a.onSoloist(r.solo, s)
	soon(t, "the volume is put back", func() bool { return slices.Contains(r.solo.take(), "volume 40") })
	if v := r.a.GetLocalVolume(); v != 40 {
		t.Fatalf("the listener's volume became %d", v)
	}

	s.Volume = 40
	r.a.onSoloist(r.solo, s)
	r.clock.Add((soloFreshStream + time.Second).Milliseconds())
	s.Volume = 65
	r.a.onSoloist(r.solo, s)
	if v := r.a.GetLocalVolume(); v != 65 {
		t.Errorf("a phone set 65, the slider is at %d", v)
	}
	time.Sleep(30 * time.Millisecond)
	if got := r.solo.take(); len(got) != 0 {
		t.Errorf("and it was told %q", got)
	}
}

func TestWhatSoloistSaysArrivesAsTheEnginesEvents(t *testing.T) {
	r := newSoloRig(t)
	say := func(state soloist.State, track string, ms int) {
		r.a.onSoloist(r.solo, soloist.Status{SignedIn: true, Active: true, Volume: 40, State: state, Track: trackURI(track), Name: track, PositionMs: ms})
	}
	say(soloist.Buffering, "a", 0)
	say(soloist.Playing, "a", 0)
	say(soloist.Playing, "a", 0) // nothing new
	say(soloist.Playing, "a", 30000)
	r.a.mu.RLock()
	ms, ok := r.a.localPositionForLocked(trackURI("a"), 200000)
	r.a.mu.RUnlock()
	if !ok || ms < 30000 || ms > 31000 {
		t.Errorf("position %d %v, want about 30000", ms, ok)
	}
	say(soloist.Paused, "a", 31000)
	say(soloist.Playing, "b", 0)
	say(soloist.Idle, "b", 0)
	want := []string{
		"player:track-changed", "player:other", "player:playing", "player:playing", "player:paused",
		"player:end-of-track", "player:track-changed", "player:playing", "player:end-of-track", "player:stopped",
	}
	if got := r.names("player:"); !slices.Equal(got, want) {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

// The service's position wavers from poll to poll, and the lyrics with it.
func TestThePositionIsSoloistsOwn(t *testing.T) {
	r := newSoloRig(t)
	s := r.signedIn("a")
	s.PositionMs, s.AtMs, s.Speed = 30000, r.a.now().UnixMilli(), 1
	r.a.onSoloist(r.solo, s)
	poll := func(track, device string, progressMs int) int {
		r.clock.Add(2000)
		ps := &types.PlaybackState{IsPlaying: true, ProgressMs: progressMs, Item: historyTrack(track)}
		ps.Item.URI = trackURI(track)
		ps.Device.ID = device
		r.api.set(ps)
		r.a.pollPlayback()
		r.a.mu.RLock()
		defer r.a.mu.RUnlock()
		return r.a.lastState.ProgressMs
	}
	if got := poll("a", "solo-device", 31820); got != 32000 {
		t.Errorf("at %d, want Soloist's 32000", got)
	}
	if got := poll("a", "solo-device", 33990); got != 34000 {
		t.Errorf("at %d, want Soloist's 34000", got)
	}
	// A song Soloist has not said it is on: the service's word.
	if got := poll("b", "solo-device", 700); got != 700 {
		t.Errorf("another song at %d, want 700", got)
	}
}

func TestARefusedAccountWithSoloistIsNotToldAgain(t *testing.T) {
	r := newSoloRig(t)
	if err := r.a.settings.Update(func(s *settings.Settings) { s.Playback.Soloist = true }); err != nil {
		t.Fatal(err)
	}
	r.player.checkRefused = true
	r.a.checkPlayback()
	r.a.handleLibrespotEvent(librespot.EventAccountRefused, `{"track":"x"}`)
	if n := r.refusals(); n != 0 || r.player.checkCalls != 0 {
		t.Errorf("told %d times, asked %d", n, r.player.checkCalls)
	}
}

// The key and sign-in are one account's.
func TestSigningOutForgetsSoloist(t *testing.T) {
	r := newSoloRig(t)
	if err := r.a.settings.Update(func(s *settings.Settings) { s.Playback.Soloist = true }); err != nil {
		t.Fatal(err)
	}
	h, ok := r.a.soloistHome()
	if !ok {
		t.Skip("no Soloist for this computer")
	}
	key := filepath.Join(h.Root, "data", "credentials", "api_key")
	if err := os.MkdirAll(filepath.Dir(key), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte("k"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.a.forgetSoloist()
	if _, err := os.Stat(key); err == nil {
		t.Error("the key is still there")
	}
	if r.a.soloistWanted() {
		t.Error("Soloist is still on")
	}
}

func TestSoloistsStagesReachTheWindow(t *testing.T) {
	r := newSoloRig(t)
	if st := r.a.Soloist(); st.Stage != SoloistOff {
		t.Fatalf("stage %q before anything", st.Stage)
	}
	r.a.onSoloist(r.solo, soloist.Status{})
	r.a.onSoloist(r.solo, soloist.Status{}) // nothing new
	r.a.onSoloist(r.solo, soloist.Status{SignedIn: true})
	if got := r.names("soloist:"); len(got) != 2 {
		t.Errorf("told %d times, want 2", len(got))
	}
	if st := r.a.Soloist(); st.Stage != SoloistReady || st.Device != connectDeviceName() {
		t.Errorf("state %+v", st)
	}
	if err := r.a.SetUpSoloist(" two words "); err != soloist.ErrKey {
		t.Errorf("took what is no key: %v", err)
	}
}

// Asked once per account: not again after Not now or Remove, and again for
// whoever signs in next.
func TestSoloistIsOfferedOncePerAccount(t *testing.T) {
	r := newSoloRig(t)
	if _, ok := r.a.soloistHome(); !ok {
		t.Skip("no Soloist for this computer")
	}
	r.player.checkRefused = true // Remove asks again (aria.fm-hlxw.13)
	asked := func() bool {
		r.a.noteRefused(false)
		r.em.mu.Lock()
		defer r.em.mu.Unlock()
		for _, e := range slices.Backward(r.em.events) {
			if ev, ok := e.data.(AccountRefused); ok && ev.Soloist {
				return ev.Asked
			}
		}
		t.Fatalf("not told: %+v", r.em.events)
		return false
	}
	if asked() {
		t.Error("asked before it was")
	}
	r.a.RemoveSoloist()
	if !asked() || !r.a.Soloist().Refused {
		t.Error("offered again to who removed it")
	}
	r.a.forgetSoloist() // as signing out does
	if r.a.Soloist().Refused || asked() {
		t.Error("the next account is not offered it")
	}
}

// One name in the service's lists, whichever player is behind it.
func TestSoloistAndTheEngineShareOneName(t *testing.T) {
	r := newSoloRig(t)
	list := []types.Device{
		{ID: "engine", Name: connectDeviceName()}, {ID: "solo-device", Name: connectDeviceName()}, {ID: "phone", Name: "Phone"},
	}
	r.a.api = newFakeAPI().returns("GetDevices", list)
	find := func() string {
		return r.a.pollAriaDevice(t.Context(), r.a.api, 1, time.Millisecond, nil)
	}
	if id := find(); id != "engine" {
		t.Errorf("without Soloist this computer is %q", id)
	}
	r.signedIn("a")
	if id := find(); id != "solo-device" {
		t.Errorf("with Soloist this computer is %q", id)
	}
	d, err := r.a.Devices()
	if err != nil {
		t.Fatal(err)
	}
	if len(d.List) != 2 || d.List[0].ID != "solo-device" || d.List[1].ID != "phone" {
		t.Errorf("the list to choose from is %+v, want Soloist's and the phone's", d.List)
	}
}

func TestTheEngineIsHiddenWhileSoloistIsToPlay(t *testing.T) {
	r := newSoloRig(t)
	for _, tc := range []struct {
		stage  SoloistStage
		hidden bool
	}{
		{SoloistGetting, true}, {SoloistPairing, true}, {SoloistReady, true},
		{SoloistFailed, false}, {SoloistStarting, true}, {SoloistOff, false},
	} {
		r.a.setSoloist(tc.stage, nil)
		if got := r.player.hidden.Load(); got != tc.hidden {
			t.Errorf("%v: hidden %v", tc.stage, got)
		}
	}
}

// Removed while a song plays: the bar stops with the sound, and the next play
// is told as the account's, though this run began with Soloist and had never
// asked (aria.fm-hlxw.13).
func TestRemovingSoloistStopsTheBarAndTheNextPlaySaysWhy(t *testing.T) {
	r := newSoloRig(t)
	if _, ok := r.a.soloistHome(); !ok {
		t.Skip("no Soloist for this computer")
	}
	if err := r.a.settings.Update(func(s *settings.Settings) { s.Playback.Soloist = true }); err != nil {
		t.Fatal(err)
	}
	r.player.checkRefused = true
	r.signedIn("a")
	r.poll(0, soloTrack("a"), 30_000)
	r.a.RemoveSoloist()
	if n := len(r.names("player:stopped")); n != 1 {
		t.Errorf("the window heard it stop %d times, want 1", n)
	}
	r.a.mu.RLock()
	frozen := r.a.playbackFrozen && !r.a.lastState.IsPlaying
	r.a.mu.RUnlock()
	if !frozen {
		t.Error("the song still counts as playing")
	}
	soon(t, "the account is known to be refused", r.a.knownRefused)
	if n := r.refusals(); n != 0 {
		t.Errorf("told %d times with nothing played", n)
	}
	r.unavailable("a")
	if r.byPlay() != 1 || len(r.names("player:unavailable")) != 0 {
		t.Errorf("refusals by a play %d, songs called unavailable %d, want 1 and 0", r.byPlay(), len(r.names("player:unavailable")))
	}
}

// An account that plays: removing leaves its songs' own failures theirs.
func TestAnAccountThatPlaysKeepsItsUnavailableSongs(t *testing.T) {
	r := newSoloRig(t)
	r.a.recheckPlayback()
	r.unavailable("a")
	if r.refusals() != 0 || len(r.names("player:unavailable")) != 1 {
		t.Errorf("refusals %d, unavailable %d, want 0 and 1", r.refusals(), len(r.names("player:unavailable")))
	}
}

// Taken over by another device it goes idle too, and an autoplayed song then
// took the music back (aria.fm-hlxw.14).
func TestOnlyASongAtItsEndEndsTheList(t *testing.T) {
	for _, c := range []struct {
		name  string
		state soloist.State
		ms    int
		ended bool
	}{
		{"paused at its end", soloist.Paused, 179_000, false},
		{"playing, and moved away", soloist.Playing, 60_000, false},
		{"playing to its end", soloist.Playing, 179_000, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newSoloRig(t)
			st := r.signedIn("a")
			r.poll(0, soloTrack("a"), c.ms)
			r.a.mu.Lock()
			r.a.lastState.Item.DurationMs = 180_000
			r.a.mu.Unlock()
			st.State, st.PositionMs = c.state, c.ms
			r.a.onSoloist(r.solo, st)
			st.State, st.Track, st.PositionMs = soloist.Idle, "", 0
			r.a.onSoloist(r.solo, st)
			if got := len(r.names("player:end-of-track")) > 0; got != c.ended || r.a.listRanOut() != c.ended {
				t.Errorf("the list ended: %v, want %v", got, c.ended)
			}
			if len(r.names("player:stopped")) != 1 {
				t.Error("the window was not told it stopped")
			}
		})
	}
}

func TestAnotherDevicesSongIsNotSoloistsOwn(t *testing.T) {
	r := newSoloRig(t)
	st := r.signedIn("a")
	r.poll(0, soloTrack("a"), 60_000)
	r.a.mu.Lock()
	r.a.lastState.Item.DurationMs = 200_000
	r.a.mu.Unlock()
	st.Active = false // picked on another device
	r.a.onSoloist(r.solo, st)
	if got := r.names("player:"); len(got) == 0 || got[len(got)-1] != "player:stopped" {
		t.Fatalf("the window was not told it stopped here: %q", got)
	}
	before := len(r.names("player:"))
	for _, c := range []struct {
		state soloist.State
		track string
		ms    int
	}{
		{soloist.Playing, "a", 1000},
		{soloist.Buffering, "b", 0},
		{soloist.Playing, "b", 0},
		{soloist.Paused, "b", 5000},
		{soloist.Playing, "b", 199_000},
		{soloist.Idle, "", 0},
	} {
		st.State, st.Track, st.PositionMs = c.state, "", c.ms
		if c.track != "" {
			st.Track = trackURI(c.track)
		}
		r.a.onSoloist(r.solo, st)
	}
	if got := r.names("player:")[before:]; len(got) != 0 || r.a.listRanOut() {
		t.Errorf("another device's songs came as %q, the list here ended: %v", got, r.a.listRanOut())
	}

	st.Active, st.State, st.Track, st.PositionMs = true, soloist.Playing, trackURI("b"), 9000
	r.a.onSoloist(r.solo, st)
	if got, want := r.names("player:")[before:], []string{"player:track-changed", "player:playing"}; !slices.Equal(got, want) {
		t.Errorf("back here: %q, want %q", got, want)
	}
}

// silentOutput resumes as our output does on Windows: not before sound comes.
type silentOutput struct{ sound chan struct{} }

func (o *silentOutput) Resume() { <-o.sound }
func (o *silentOutput) Drain()  {}

// Our own output has nothing to play while Soloist does. Resuming it waited
// for sound that never came, and Soloist was not heard again (aria.fm-qleh).
func TestSoloistIsHeardWhileOurOutputHasNoSound(t *testing.T) {
	r := newSoloRig(t)
	out := &silentOutput{sound: make(chan struct{})}
	defer close(out.sound)
	r.a.liveOutput = out

	heard := make(chan struct{})
	go func() {
		defer close(heard)
		s := r.signedIn("one")
		s.State = soloist.Paused
		r.a.onSoloist(r.solo, s)
		s.State = soloist.Playing
		r.a.onSoloist(r.solo, s)
	}()
	select {
	case <-heard:
	case <-time.After(5 * time.Second):
		t.Fatal("aria.fm waits on its own output and hears no more of Soloist")
	}
}

// The engine's sound still comes out of it.
func TestTheEnginesSoundStillResumes(t *testing.T) {
	r := newSoloRig(t)
	out := &silentOutput{sound: make(chan struct{}, 1)}
	r.a.liveOutput = out
	out.sound <- struct{}{}
	r.playing("one")
	if len(out.sound) != 0 {
		t.Error("the engine plays and our output was not resumed")
	}
}
