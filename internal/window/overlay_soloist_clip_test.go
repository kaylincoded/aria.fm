package window

import (
	"testing"

	"aria.fm/app"
	"aria.fm/internal/soloist"
)

const (
	soloistKeyA = "spak_0123456789abcdefABCDEF0123456789"
	soloistKeyB = "spak_ffffffffffffffffffffffffffffffff"
	gotTheKey   = "Got it from your clipboard. Press Set up to go on."
)

// clipRig is the setup asking for the key, with text on the clipboard before
// it was opened.
func clipRig(t *testing.T, text string) (*soloistRig, *fakeClip) {
	t.Helper()
	s, tt, calls := newTestShell(t, 1280, 800, false)
	clip := &fakeClip{text: text}
	s.clip = clip
	r := &soloistRig{s: s, tt: tt, e: &emitter{update: s.update, s: s}, calls: calls}
	r.at(app.SoloistOff, nil)
	r.e.Emit(app.AccountRefused{Soloist: true})
	settle(tt)
	return r, clip
}

// A key copied from the service's page is in the field when the listener
// comes back, and they press Set up. Nothing else is taken, and nobody
// listens past this step (aria.fm-hlxw.18).
func TestACopiedSoloistKeyFillsItselfIn(t *testing.T) {
	r, clip := clipRig(t, "what was there before")
	f := soloistSetup(r.s)
	for _, other := range []string{testClientID, soloistKeyA[:36], soloistKeyA + "0", "my key is " + soloistKeyA, "spak_0123456789abcdef-ABCDEF012345678", ""} {
		if clip.copy(r.tt, other); f.key != "" {
			t.Errorf("took %q for a key", other)
		}
	}
	clip.copy(r.tt, " "+soloistKeyA+"\n")
	if f.key != soloistKeyA {
		t.Fatal("the copied key is not in the field")
	}
	r.wants(t, gotTheKey)
	for _, text := range r.tt.Texts() {
		if text == soloistKeyA {
			t.Error("the key can be read on the screen")
		}
	}
	shot(t, r.tt, "soloist-1-picked")
	if r.told("set-up-soloist:" + soloistKeyA)() {
		t.Error("handed over before Set up was pressed")
	}
	if clip.copy(r.tt, soloistKeyB); f.key != soloistKeyB {
		t.Error("a newer key did not replace the copied one")
	}
	tap(t, r.tt, "Set up")
	eventually(t, r.tt, "the key is handed over", r.told("set-up-soloist:"+soloistKeyB))
	r.at(app.SoloistGetting, nil)
	if len(clip.listeners) != 0 {
		t.Error("the clipboard is still watched past the key")
	}
	if f.key != "" || f.picked != "" {
		t.Error("the window kept the key")
	}
}

func TestWhatACopiedSoloistKeyReplaces(t *testing.T) {
	r, _ := clipRig(t, soloistKeyA)
	if soloistSetup(r.s).key != soloistKeyA {
		t.Error("one copied before the setup opened is not in the field")
	}

	r, clip := clipRig(t, "")
	typeInto(t, r.tt, "Soloist key", "typed")
	if clip.copy(r.tt, soloistKeyA); soloistSetup(r.s).key != "typed" {
		t.Error("it went over what was typed")
	}
	if r.tt.HasText(gotTheKey) {
		t.Error("what was typed is called the clipboard's")
	}

	r, clip = clipRig(t, "")
	typeInto(t, r.tt, "Soloist key", "not a key")
	tap(t, r.tt, "Set up")
	eventually(t, r.tt, "it is refused", func() bool { return soloistSetup(r.s).wrong })
	if clip.copy(r.tt, soloistKeyA); soloistSetup(r.s).key != soloistKeyA || soloistSetup(r.s).wrong {
		t.Error("it did not replace what cannot be a key")
	}

	r, clip = clipRig(t, soloistKeyA)
	tap(t, r.tt, "Not now")
	if soloistSetup(r.s).key != "" || len(clip.listeners) != 0 {
		t.Error("closing it kept the key or the watch")
	}
}

// The key that was refused is still on the clipboard when the setup asks for
// another.
func TestARefusedSoloistKeyIsNotPickedAgain(t *testing.T) {
	const refused = "Soloist couldn't sign in with that key. Make sure you copied all of it, then try again."
	r, clip := clipRig(t, soloistKeyA)
	tap(t, r.tt, "Set up")
	eventually(t, r.tt, "the key is handed over", r.told("set-up-soloist:"+soloistKeyA))
	r.at(app.SoloistPairing, nil)
	// Chosen in the service's app, where it turns out to be wrong: once with
	// the setup up, and once with it closed.
	for _, hide := range []bool{false, true} {
		if hide {
			r.at(app.SoloistPairing, nil)
			tap(t, r.tt, "Continue in the background")
		}
		r.at(app.SoloistFailed, func(st *app.SoloistState) { st.Err = soloist.ErrKeyRefused })
		if soloistSetup(r.s).key != "" {
			t.Errorf("closed %v: the refused key is back in the field", hide)
		}
		r.wants(t, refused)
	}
	clip.copy(r.tt, soloistKeyB)
	r.wants(t, gotTheKey)
	if soloistSetup(r.s).key != soloistKeyB || r.tt.HasText(refused) {
		t.Error("the next key copied is not taken, or is called refused")
	}
}

// Signing out drops the setup, and the watch ends with the next copy.
func TestSigningOutEndsTheWatchOnTheClipboard(t *testing.T) {
	r, clip := clipRig(t, "")
	handled(r.s, r.tt, func() { delete(r.s.pageStates, route{kind: "feature:soloist"}.slot()) })
	clip.copy(r.tt, soloistKeyA)
	if len(clip.listeners) != 0 || soloistSetup(r.s).key != "" {
		t.Error("the clipboard is still watched")
	}
}
