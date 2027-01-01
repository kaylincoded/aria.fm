package window

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/soloist"
	"aria.fm/internal/webapi"
)

// soloistRig is the window of an account given no audio, with Soloist to
// offer it.
type soloistRig struct {
	s     *Shell
	tt    *ui.Tester
	e     *emitter
	calls chan string
}

func newSoloistRig(t *testing.T, ev app.AccountRefused) *soloistRig {
	t.Helper()
	s, tt, calls := newTestShell(t, 1280, 800, false)
	r := &soloistRig{s: s, tt: tt, e: &emitter{update: s.update, s: s}, calls: calls}
	r.at(app.SoloistOff, nil)
	r.e.Emit(ev)
	settle(tt)
	return r
}

// at moves Soloist to stage.
func (r *soloistRig) at(stage app.SoloistStage, more func(*app.SoloistState)) {
	st := app.SoloistState{Stage: stage, Supported: true, Refused: true, Device: "aria.fm (nova)"}
	if more != nil {
		more(&st)
	}
	r.s.b.(*fixture).solo = st
	r.e.Emit(app.SoloistChanged{SoloistState: st})
	settle(r.tt)
}

func (r *soloistRig) wants(t *testing.T, texts ...string) {
	t.Helper()
	for _, w := range texts {
		if !r.tt.HasText(w) {
			t.Errorf("no %q: %q", w, r.tt.Texts())
		}
	}
}

func (r *soloistRig) told(call string) func() bool {
	return func() bool { return slices.Contains(called(r.calls), call) }
}

func eventually(t *testing.T, tt *ui.Tester, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); !ok(); settle(tt) {
		if time.Now().After(deadline) {
			t.Fatalf("never: %s", what)
		}
	}
}

func TestARefusedAccountIsTakenThroughSettingUpSoloist(t *testing.T) {
	r := newSoloistRig(t, app.AccountRefused{Soloist: true})
	r.wants(t, "Play music with Soloist", "developer.spotify.com/dashboard/soloist")
	if len(r.s.toasts.items) != 0 {
		t.Errorf("and a toast with it: %+v", r.s.toasts.items)
	}
	shot(t, r.tt, "soloist-1-key")

	typeInto(t, r.tt, "Soloist key", "not a key")
	tap(t, r.tt, "Set up")
	eventually(t, r.tt, "the key is refused", func() bool {
		return r.tt.HasText("That doesn't look like a Soloist key. Copy it again from Spotify's page.")
	})
	shot(t, r.tt, "soloist-1-wrong")
	handled(r.s, r.tt, func() { soloistSetup(r.s).key = "" })
	typeInto(t, r.tt, "Soloist key", "abc123")
	if slices.Contains(r.tt.Texts(), "abc123") {
		t.Error("the key is shown as it is typed")
	}
	tap(t, r.tt, "Set up")
	eventually(t, r.tt, "the key is handed over", r.told("set-up-soloist:abc123"))
	if soloistSetup(r.s).key != "" {
		t.Error("the window kept the key")
	}

	r.at(app.SoloistGetting, func(st *app.SoloistState) { st.Done, st.Total = 7_500_000, 21_300_000 })
	r.wants(t, "Downloading Soloist", "7.5 of 21.3 MB")
	shot(t, r.tt, "soloist-2-download")
	r.at(app.SoloistStarting, nil)
	r.wants(t, "Starting Soloist")
	r.at(app.SoloistPairing, nil)
	r.wants(t, "Choose Soloist in Spotify, once", "aria.fm (nova)",
		"Is everything in the list Unavailable? Turn off your VPN if you use one, then quit that app completely and open it again.")
	shot(t, r.tt, "soloist-3-pair")
	r.at(app.SoloistReady, nil)
	r.wants(t, "Soloist is ready")
	shot(t, r.tt, "soloist-4-ready")
	tap(t, r.tt, "Done")
	settle(r.tt)
	if soloistSetup(r.s).open || slices.Contains(called(r.calls), "skip-soloist") {
		t.Error("Done did not just close it")
	}
}

func TestSoloistIsOfferedOnce(t *testing.T) {
	r := newSoloistRig(t, app.AccountRefused{Soloist: true})
	tap(t, r.tt, "Not now")
	eventually(t, r.tt, "the answer is kept", r.told("skip-soloist"))

	// The next time it is a toast that can open it.
	r.e.Emit(app.AccountRefused{Soloist: true, Asked: true})
	settle(r.tt)
	if soloistSetup(r.s).open || !r.tt.HasText(refusedMessage) {
		t.Fatalf("want the toast alone: %q", r.tt.Texts())
	}
	tap(t, r.tt, "Set up Soloist")
	settle(r.tt)
	r.wants(t, "Play music with Soloist")
}

func TestASoloistThatDidNotStartSaysWhyAndTriesAgain(t *testing.T) {
	r := newSoloistRig(t, app.AccountRefused{Soloist: true})
	r.at(app.SoloistFailed, func(st *app.SoloistState) { st.Err = app.ErrSoloistDownload })
	r.wants(t, "Soloist didn't start", soloistProblem(app.ErrSoloistDownload))
	shot(t, r.tt, "soloist-failed")
	tap(t, r.tt, "Try again")
	eventually(t, r.tt, "it is tried again", r.told("retry-soloist"))
	tap(t, r.tt, "Use a different key")
	settle(r.tt)
	r.wants(t, "Paste it here.")
	if soloistProblem(soloist.ErrExpired) == soloistProblem(soloist.ErrInUse) {
		t.Error("two problems, one explanation")
	}
}

func TestPreferencesHasSoloistForWhomItIsFor(t *testing.T) {
	s, tt, calls := openPrefs(t, 1280, 800)
	handled(s, tt, func() { s.prefs().tab = "playback" })
	settle(tt)
	if tt.HasText("Soloist") {
		t.Fatal("offered to an account that plays here")
	}
	r := &soloistRig{s: s, tt: tt, e: &emitter{update: s.update, s: s}, calls: calls}
	r.at(app.SoloistReady, nil)
	r.wants(t, "Soloist", "Remove")
	shot(t, tt, "soloist-prefs-ready")
	tap(t, tt, "Remove")
	settle(tt)
	tap(t, tt, "Remove Soloist")
	eventually(t, tt, "it is removed", r.told("remove-soloist"))
	r.at(app.SoloistPairing, nil)
	tap(t, tt, "Continue")
	settle(tt)
	r.wants(t, "Choose Soloist in Spotify, once")
}

// Signing out clears the setup, and the next account's still shows.
func TestSoloistsSetupIsTheAccounts(t *testing.T) {
	r := newSoloistRig(t, app.AccountRefused{Soloist: true})
	typeInto(t, r.tt, "Soloist key", "abc123")
	r.s.update(func() { r.s.acct.signedIn = false })
	settle(r.tt)
	if f := soloistSetup(r.s); f.open || f.key != "" {
		t.Fatalf("the setup outlives the session: open %v", f.open)
	}
	r.s.update(func() { r.s.acct.signedIn = true })
	settle(r.tt)
	r.e.Emit(app.AccountRefused{Soloist: true})
	settle(r.tt)
	r.wants(t, "Play music with Soloist")
}

// A bad key is found out when Soloist is picked in the service's app. The
// setup asks for another there and then, closed or not.
func TestARefusedSoloistKeyIsAskedForAgain(t *testing.T) {
	const says = "Soloist couldn't sign in with that key. Make sure you copied all of it, then try again."
	refused := func(st *app.SoloistState) { st.Err = soloist.ErrKeyRefused }
	r := newSoloistRig(t, app.AccountRefused{Soloist: true})
	if r.tt.HasText(says) {
		t.Error("refused before one was given")
	}
	r.at(app.SoloistPairing, nil)
	r.at(app.SoloistFailed, refused)
	r.wants(t, "Paste it here.", says)
	shot(t, r.tt, "soloist-key-refused")

	r.at(app.SoloistPairing, nil)
	tap(t, r.tt, "Continue in the background")
	if r.tt.HasText("Waiting for you to choose it…") {
		t.Fatal("the setup is still open")
	}
	r.at(app.SoloistFailed, refused)
	r.wants(t, says)
	tap(t, r.tt, "Not now")
	r.at(app.SoloistFailed, refused)
	if r.tt.HasText(says) {
		t.Error("asked again after Not now")
	}
}

// soloistInUse is an account that set Soloist up before aria.fm was opened.
func soloistInUse(t *testing.T) *soloistRig {
	t.Helper()
	was := soloistSignsIn
	soloistSignsIn = 30 * time.Millisecond
	t.Cleanup(func() { soloistSignsIn = was })
	s, tt, calls := newTestShell(t, 1280, 800, false)
	return &soloistRig{s: s, tt: tt, e: &emitter{update: s.update, s: s}, calls: calls}
}

// Left waiting to be picked, the setup comes back when aria.fm is opened
// again. One that signs in by itself shows nothing.
func TestAnUnfinishedSoloistSetupComesBack(t *testing.T) {
	r := soloistInUse(t)
	r.at(app.SoloistStarting, nil)
	r.at(app.SoloistPairing, nil)
	eventually(t, r.tt, "the setup is open", func() bool { return r.tt.HasText("Waiting for you to choose it…") })
	tap(t, r.tt, "Continue in the background")
	r.at(app.SoloistStarting, nil)
	r.at(app.SoloistPairing, nil)
	alive(r.tt, 100*time.Millisecond)
	if soloistSetup(r.s).open {
		t.Error("it is back after it was closed")
	}
}

func TestASoloistThatSignsInByItselfShowsNothing(t *testing.T) {
	r := soloistInUse(t)
	soloistSignsIn = 200 * time.Millisecond
	st := app.SoloistState{Supported: true, Refused: true}
	for _, st.Stage = range []app.SoloistStage{app.SoloistStarting, app.SoloistPairing, app.SoloistReady} {
		r.e.Emit(app.SoloistChanged{SoloistState: st})
	}
	alive(r.tt, 350*time.Millisecond)
	if soloistSetup(r.s).open {
		t.Errorf("the setup is open: %q", r.tt.Texts())
	}
}

// Play with nothing to play on goes to the step that is left; with Soloist
// ready, or not in use, it is the device that is slow to show up.
func TestAPlayWithSoloistNotFinishedShowsWhatIsLeft(t *testing.T) {
	slow := formatError(webapi.ErrNoActiveDevice, "")
	for stage, wants := range map[app.SoloistStage]string{
		app.SoloistPairing: "Waiting for you to choose it…",
		app.SoloistFailed:  "Soloist didn't start",
		app.SoloistReady:   slow,
		app.SoloistOff:     slow,
	} {
		r := soloistInUse(t)
		soloistSignsIn = time.Hour
		r.s.b.(*fixture).solo = app.SoloistState{Stage: stage, Supported: true, Refused: true}
		soloistSetup(r.s).st = r.s.b.(*fixture).solo
		r.s.update(func() { r.s.quietFailure("play", webapi.ErrNoActiveDevice) })
		settle(r.tt)
		r.wants(t, wants)
		if wants != slow && r.tt.HasText(slow) {
			t.Errorf("%s: and told to wait", stage)
		}
	}
}

func TestPreferencesSaysWhereSoloistsAudioCannotBeShaped(t *testing.T) {
	const note = "Mono audio and the equalizer don't work with Soloist on this computer."
	s, tt, calls := openPrefs(t, 1280, 800)
	r := &soloistRig{s: s, tt: tt, e: &emitter{update: s.update, s: s}, calls: calls}
	handled(s, tt, func() { s.prefs().tab = "playback" })
	for _, c := range []struct {
		stage  app.SoloistStage
		shaped bool
		want   bool
	}{{app.SoloistOff, false, false}, {app.SoloistReady, true, false}, {app.SoloistReady, false, true}} {
		r.at(c.stage, func(st *app.SoloistState) { st.Shaped = c.shaped })
		if got := tt.HasText(note); got != c.want {
			t.Errorf("%s, shaped %v: says so %v, want %v", c.stage, c.shaped, got, c.want)
		}
	}
	shot(t, tt, "soloist-unshaped")
}

// It went at one press, with the music, the key and the sign-in
// (aria.fm-hlxw.10).
func TestRemovingSoloistAsksFirst(t *testing.T) {
	s, tt, calls := openPrefs(t, 1280, 800)
	handled(s, tt, func() { s.prefs().tab = "playback" })
	r := &soloistRig{s: s, tt: tt, e: &emitter{update: s.update, s: s}, calls: calls}
	for _, refused := range []bool{true, false} {
		r.at(app.SoloistReady, func(st *app.SoloistState) { st.Refused = refused })
		says := "Your account may not be able to play music on this computer without it."
		if refused {
			says = "Your account can't play music on this computer without it."
		}
		for name, back := range map[string]func(){
			"Cancel":            func() { tap(t, tt, "Cancel") },
			"Escape":            func() { tt.Key(0, ui.KeyEscape) },
			"a press beside it": func() { tt.ClickAt(ui.Point{X: 300, Y: 150}) },
		} {
			tap(t, tt, "Remove")
			settle(tt)
			r.wants(t, "Remove Soloist?")
			if !strings.Contains(strings.Join(tt.Texts(), " "), says) {
				t.Errorf("refused %v: no %q in %q", refused, says, tt.Texts())
			}
			shot(t, tt, "soloist-remove-confirm")
			back()
			settle(tt)
			if tt.HasText("Remove Soloist?") || !s.preferencesOpen {
				t.Errorf("after %s: asking %v, Preferences open %v", name, tt.HasText("Remove Soloist?"), s.preferencesOpen)
			}
		}
	}
	time.Sleep(50 * time.Millisecond)
	if got := called(calls); slices.Contains(got, "remove-soloist") {
		t.Errorf("removed without a yes: %q", got)
	}
}

// Not now was said to an offer as aria.fm started. A song that can't play
// without it brings the setup, and not over one that is open already.
func TestAPlayOnARefusedAccountOpensTheSetup(t *testing.T) {
	r := newSoloistRig(t, app.AccountRefused{Soloist: true, Asked: true})
	if soloistSetup(r.s).open {
		t.Fatal("opened though it was answered before, with nothing played")
	}
	r.e.Emit(app.AccountRefused{Soloist: true, Asked: true, Played: true})
	settle(r.tt)
	r.wants(t, "Play music with Soloist")
	typeInto(t, r.tt, "Soloist key", "half")
	r.e.Emit(app.AccountRefused{Soloist: true, Asked: true, Played: true})
	settle(r.tt)
	if got := soloistSetup(r.s).key; got != "half" {
		t.Errorf("another play left %q of the key being typed", got)
	}
}

func TestSigningOutSaysTheSoloistKeyGoesOnlyWhereThereIsOne(t *testing.T) {
	const says = "Your Soloist key is removed too, so you'd have to set Soloist up again."
	r := newSoloistRig(t, app.AccountRefused{Soloist: true, Asked: true})
	for stage, want := range map[app.SoloistStage]bool{
		"": false, app.SoloistOff: false, app.SoloistPairing: true, app.SoloistReady: true, app.SoloistFailed: true,
	} {
		r.at(stage, nil)
		handled(r.s, r.tt, func() { soloistSetup(r.s).open = false; r.s.confirmSignOut = true })
		settle(r.tt)
		r.wants(t, "Sign out of aria.fm?")
		if got := r.tt.HasText(says); got != want {
			t.Errorf("%q: says the key goes %v, want %v", stage, got, want)
		}
		if want {
			shot(t, r.tt, "sign-out-soloist")
		}
		handled(r.s, r.tt, func() { r.s.confirmSignOut = false })
		settle(r.tt)
	}
}

func TestPreferencesSaysWhenTheSystemKeepsSoloistsAudio(t *testing.T) {
	s, tt, calls := openPrefs(t, 1280, 800)
	r := &soloistRig{s: s, tt: tt, e: &emitter{update: s.update, s: s}, calls: calls}
	var opened []string
	old := openLink
	openLink = func(u string) { opened = append(opened, u) }
	t.Cleanup(func() { openLink = old })
	const says = "macOS isn't letting aria.fm shape Soloist's sound, so mono audio and the equalizer do nothing. To allow it, turn on aria.fm under System Audio Recording Only."
	r.at(app.SoloistReady, func(st *app.SoloistState) { st.Shaped = true })
	handled(s, tt, func() { s.prefs().tab = "playback" })
	if r.tt.HasText(says) {
		t.Error("says so with nothing kept from it")
	}
	r.at(app.SoloistReady, func(st *app.SoloistState) { st.Shaped, st.Blocked = true, true })
	settle(r.tt)
	if !r.tt.HasText(says) {
		t.Fatalf("does not say why nothing changes: %q", r.tt.Texts())
	}
	shot(t, r.tt, "soloist-blocked")
	tap(t, r.tt, "Open System Settings")
	if len(opened) != 1 || opened[0] != audioCaptureSettings {
		t.Errorf("opened %q", opened)
	}
}
