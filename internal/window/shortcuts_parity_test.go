package window

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// lib/shortcuts.test.ts, case for case (aria.fm-cb0f.8). The web asks a
// KeyboardEvent; here pressed asks a chordSource, which this fake answers
// as MyGo's Context.Shortcut does: the key with exactly these modifiers.
// ⌘ is ui.Super. A ui.Key has no letter case, so the 0.8.x app's "k"/"K" pair is
// one key here.

// chordSource is what a chord is asked of: a press, as the tests make one.
type chordSource interface {
	Shortcut(mods ui.Modifiers, key ui.Key) bool
}

// pressed reports whether src is one of the presses id fires on.
func pressed(src chordSource, id shortcutID) bool {
	for _, p := range chordPresses(id) {
		if src.Shortcut(p.mods, p.key) {
			return true
		}
	}
	return false
}

type shortcutsPress struct {
	mods ui.Modifiers
	key  ui.Key
}

func (p shortcutsPress) Shortcut(mods ui.Modifiers, key ui.Key) bool {
	return mods == p.mods && key == p.key
}

// matchesShortcut: matches a mod chord on Ctrl or ⌘, in either letter case
func TestShortcutsMatchAModChordOnCtrlOrCmd(t *testing.T) {
	if !pressed(shortcutsPress{ui.Ctrl, ui.KeyK}, scPalette) {
		t.Error("Ctrl+K didn't fire palette")
	}
	if !pressed(shortcutsPress{ui.Super, ui.KeyK}, scPalette) {
		t.Error("⌘+K didn't fire palette")
	}
	if !pressed(shortcutsPress{ui.Ctrl, ui.KeyPeriod}, scQueue) {
		t.Error("Ctrl+. didn't fire queue")
	}
}

// matchesShortcut: does not fire a mod chord on its bare key
func TestShortcutsDoNotFireAModChordOnItsBareKey(t *testing.T) {
	if pressed(shortcutsPress{0, ui.KeyL}, scLibrary) {
		t.Error("a bare L fired library")
	}
}

// matchesShortcut: matches the bare filter key only with no modifier held
func TestShortcutsMatchTheBareFilterKeyOnlyWithNoModifier(t *testing.T) {
	if !pressed(shortcutsPress{0, ui.KeySlash}, scFilter) {
		t.Error("a bare / didn't fire filter")
	}
	for _, m := range []ui.Modifiers{ui.Ctrl, ui.Super, ui.Alt} {
		if pressed(shortcutsPress{m, ui.KeySlash}, scFilter) {
			t.Errorf("/ with modifier %v fired filter", m)
		}
	}
}

// shortcutKeys: %s: pressing the keys its hint shows fires it
//
// shortcutsCapKey is the keyboard: the key a cap names.
var shortcutsCapKey = map[string]ui.Key{
	"K": ui.KeyK, "L": ui.KeyL, ".": ui.KeyPeriod, "S": ui.KeyS, ",": ui.KeyComma, "/": ui.KeySlash,
}

func TestShortcutsPressingTheKeysAHintShowsFiresIt(t *testing.T) {
	ids := []string{}
	for id := range shortcuts {
		ids = append(ids, string(id))
	}
	slices.Sort(ids)
	if want := []string{"filter", "library", "likeCurrent", "palette", "preferences", "queue"}; !slices.Equal(ids, want) {
		t.Errorf("shortcut ids %q, want SHORTCUTS' %q", ids, want)
	}
	for _, id := range ids {
		t.Run(id+": pressing the keys its hint shows fires it", func(t *testing.T) {
			ch := shortcuts[shortcutID(id)]
			key, ok := shortcutsCapKey[ch.cap]
			if !ok {
				t.Fatalf("no key for cap %q", ch.cap)
			}
			mods := []ui.Modifiers{0}
			if ch.mod {
				mods = []ui.Modifiers{ui.Ctrl, ui.Super}
			}
			for _, m := range mods {
				if !pressed(shortcutsPress{m, key}, shortcutID(id)) {
					t.Errorf("cap %q with modifier %v didn't fire it", ch.cap, m)
				}
			}
		})
	}
}
