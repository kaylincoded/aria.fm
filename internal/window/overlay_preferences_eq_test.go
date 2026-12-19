package window

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/audio/eq"
	"aria.fm/internal/settings"
)

// aria.fm-0hrx.19: the equalizer's curves saved by name.

// curveCalls drains the fixture's calls down to the curves' own.
func curveCalls(calls chan string) []string {
	var out []string
	for len(calls) > 0 {
		if c := <-calls; strings.Contains(c, "-eq-curve:") {
			out = append(out, c)
		}
	}
	return out
}

// nudgeFader moves the first band up a step from the keyboard, which makes
// the curve nobody's, and lets its save land.
func nudgeFader(t *testing.T, s *Shell, tt *ui.Tester) {
	t.Helper()
	name := bandLabel(bandAt(s.b.GetEQBands(), 0)) + " Hz gain"
	focusAt(t, tt, found(t, tt, name), name)
	tt.Key(0, ui.KeyUp)
	settle(tt)
	tt.Advance(time.Second)
	settle(tt)
}

// The row says how many presets there are, in a word; the word is held to
// the table.
func TestTheEqualizerRowCountsItsPresets(t *testing.T) {
	words := []string{"No", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve"}
	if n := len(eq.Presets()); n >= len(words) || words[n] != eqPresetCount {
		t.Errorf("the row says %q presets and there are %d", eqPresetCount, n)
	}
	_, tt, _ := openPlayback(t)
	if want := "Nine presets, or your own curve saved by name."; !tt.HasText(want) {
		t.Errorf("no %q: %q", want, tt.Texts())
	}
}

func TestACurveIsSavedByNameFromThePresetRow(t *testing.T) {
	s, tt, calls := eqOnPlayback(t)
	p := s.prefs()
	// On a preset there is nothing to keep: the preset already has a name.
	if tt.HasText("Save as…") || tt.HasText("Delete") {
		t.Fatalf("on Flat the row offers: %q", tt.Texts())
	}
	nudgeFader(t, s, tt)
	if p.settings.Audio.EQ.Preset != "custom" || !tt.HasText("Save as…") {
		t.Fatalf("after a fader move: preset %q, %q", p.settings.Audio.EQ.Preset, tt.Texts())
	}
	shot(t, tt, "eq-custom-save-as")
	tap(t, tt, "Save as…")
	if !tt.Focused("Curve name") || tt.HasText("Save as…") {
		t.Fatalf("Save as… did not ask for a name: %q", tt.Texts())
	}
	// With nothing typed there is nothing to save under.
	if save, ok := tt.AccessByRole(ui.RoleButton, "Save"); !ok || !save.Disabled {
		t.Errorf("Save with no name: found %v, disabled %v", ok, save.Disabled)
	}
	tt.Type("  Night  drive ")
	settle(tt)
	shot(t, tt, "eq-curve-naming")
	curveCalls(calls)
	tap(t, tt, "Save")
	if got := curveCalls(calls); len(got) != 1 || got[0] != "save-eq-curve:Night drive" {
		t.Fatalf("Save called %q", got)
	}
	stored := s.b.(*fixture).settings.Audio
	if len(stored.EQCurves) != 1 || !slices.Equal(stored.EQCurves[0].Gains, p.gains) || stored.EQ.Preset != "Night drive" {
		t.Errorf("stored %+v, want the faders (%v) under the name, chosen", stored, p.gains)
	}
	// The list reads the name as typed, the field is gone, and the place
	// Save as… stood offers Delete.
	if !tt.HasText("Night drive") || tt.HasText("Name this curve") || !tt.HasText("Delete") || tt.HasText("Save as…") {
		t.Errorf("after saving: %q", tt.Texts())
	}
	shot(t, tt, "eq-curve-saved")

	// It is in the list after the presets, and choosing a preset and then
	// it again brings its gains back.
	mine := slices.Clone(p.gains)
	pickRock(t, tt, calls)
	tt.Advance(300 * time.Millisecond)
	settle(tt)
	if slices.Equal(p.gains, mine) || tt.HasText("Delete") {
		t.Fatalf("Rock did not replace the curve: %v, %q", p.gains, tt.Texts())
	}
	tap(t, tt, "EQ preset")
	shot(t, tt, "eq-curve-in-list")
	tap(t, tt, "Night drive")
	tt.Advance(300 * time.Millisecond)
	settle(tt)
	if !slices.Equal(p.gains, mine) || p.settings.Audio.EQ.Preset != "Night drive" {
		t.Errorf("choosing the curve gave %v under %q, want %v", p.gains, p.settings.Audio.EQ.Preset, mine)
	}
	if got := eqCalls(calls); len(got) != 2 || got[1] != "set-eq:Night drive" {
		t.Errorf("choosing Rock and then the curve called %q", got)
	}

	// Deleting it keeps the sound and calls it Custom again.
	tap(t, tt, "Delete")
	if got := curveCalls(calls); len(got) != 1 || got[0] != "delete-eq-curve:Night drive" {
		t.Errorf("Delete called %q", got)
	}
	if len(p.settings.Audio.EQCurves) != 0 || p.settings.Audio.EQ.Preset != "custom" || !slices.Equal(p.gains, mine) || !tt.HasText("Save as…") {
		t.Errorf("after Delete: %+v, faders %v, %q", p.settings.Audio, p.gains, tt.Texts())
	}
}

// Enter saves, Cancel does not, and a name of only spaces is no name.
func TestNamingACurveFromTheKeyboardAndCancelling(t *testing.T) {
	s, tt, calls := eqOnPlayback(t)
	nudgeFader(t, s, tt)
	tap(t, tt, "Save as…")
	tt.Type("Scratch")
	settle(tt)
	tap(t, tt, "Cancel")
	if got := curveCalls(calls); len(got) != 0 || tt.HasText("Name this curve") || !tt.HasText("Save as…") {
		t.Fatalf("Cancel called %q: %q", got, tt.Texts())
	}
	tap(t, tt, "Save as…")
	if s.prefs().curveName != "" {
		t.Errorf("the field came back holding %q", s.prefs().curveName)
	}
	tt.Type("   ")
	tt.Key(0, ui.KeyEnter)
	arrive(tt)
	if got := curveCalls(calls); len(got) != 0 {
		t.Fatalf("Enter on a name of spaces called %q", got)
	}
	tt.Type("Warm")
	tt.Key(0, ui.KeyEnter)
	arrive(tt)
	if got := curveCalls(calls); len(got) != 1 || got[0] != "save-eq-curve:Warm" {
		t.Errorf("Enter called %q", got)
	}
}

// A fader move still inside its debounce is not written after the curve:
// the curve's own save carries the gains and the choice.
func TestSavingACurveLeavesNoStaleFaderWrite(t *testing.T) {
	s, tt, calls := eqOnPlayback(t)
	p := s.prefs()
	name := bandLabel(bandAt(s.b.GetEQBands(), 0)) + " Hz gain"
	focusAt(t, tt, found(t, tt, name), name)
	tt.Advance(time.Second)
	settle(tt)
	eqCalls(calls)
	tt.Key(0, ui.KeyUp)
	settle(tt)
	if p.eqDue.IsZero() {
		t.Fatal("setup: the fader move is not waiting on its debounce")
	}
	handled(s, tt, func() { s.saveCurve(p, "Quick") })
	tt.Advance(time.Second)
	arrive(tt)
	var got []string
	for len(calls) > 0 {
		got = append(got, <-calls)
	}
	if len(got) != 1 || got[0] != "save-eq-curve:Quick" {
		t.Errorf("the calls were %q, want the curve's save alone", got)
	}
	if stored := s.b.(*fixture).settings.Audio.EQ; stored.Preset != "Quick" || !slices.Equal(stored.Gains, p.gains) {
		t.Errorf("stored %+v, faders %v", stored, p.gains)
	}
}

// A save or a delete that fails puts the list and the choice back, and
// says why.
func TestAFailedCurveSaveOrDeletePutsItBack(t *testing.T) {
	s, tt, _ := eqOnPlayback(t)
	p := s.prefs()
	nudgeFader(t, s, tt)
	s.b.(*fixture).failSet = true
	handled(s, tt, func() { s.saveCurve(p, "Warm") })
	arrive(tt)
	if len(p.settings.Audio.EQCurves) != 0 || p.settings.Audio.EQ.Preset != "custom" || !tt.HasText("Couldn't save curve: nope") {
		t.Errorf("after a failed save: %+v, %q", p.settings.Audio, tt.Texts())
	}
	s.b.(*fixture).failSet = false
	handled(s, tt, func() { s.saveCurve(p, "Warm") })
	arrive(tt)
	s.b.(*fixture).failSet = true
	tap(t, tt, "Delete")
	if len(p.settings.Audio.EQCurves) != 1 || p.settings.Audio.EQ.Preset != "Warm" || !tt.HasText("Couldn't delete curve: nope") {
		t.Errorf("after a failed delete: %+v, %q", p.settings.Audio, tt.Texts())
	}
}

// Kept curves can outgrow the dialog: the list holds to ten rows and
// stays in the window.
func TestThePresetListStaysInTheWindowWithManyCurves(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	f := s.b.(*fixture)
	f.GetSettings()
	f.settings.Audio.EQ.Enabled = true
	for i := range 20 {
		f.settings.Audio.EQCurves = append(f.settings.Audio.EQCurves,
			settings.EQCurve{Name: "Curve " + itoa(i+1), Gains: make([]float64, eq.BandCount)})
	}
	handled(s, tt, func() {
		s.forget("settings")
		s.preferencesOpen = true
		s.prefs().tab = "playback"
	})
	arrive(tt)
	tap(t, tt, "EQ preset")
	shot(t, tt, "eq-many-curves")
	// "Flat" is also what the trigger reads, so the list is found by its
	// second row: a 28px row and 6 of padding above it.
	rock := found(t, tt, "Rock")
	trigger := found(t, tt, "EQ preset")
	top := rock.Y - 28 - 6
	// The list opens over the trigger here, where the room is, and is no
	// taller than its ten rows.
	if top < 0 || trigger.Y-top > presetListMax+8 {
		t.Errorf("the list runs from y=%v to the trigger at %v, taller than %v or off the window", top, trigger.Y, presetListMax)
	}
	// The rows past the tenth are there to scroll to, and none of those
	// drawn leaves the list's box. What shows of a row is its accessible
	// bounds, cut by the scroller as paint cuts it: MyGo 1.0's Find gives
	// the whole box of a row the scroller hides, where v0.11 found none
	// (aria.fm-gt8g).
	inBox := func() (shown, hidden int) {
		for _, name := range eqChoicesNames(s)[1:] {
			a, ok := tt.AccessNamed(name)
			r := a.Bounds
			switch {
			case !ok || r.H == 0:
				hidden++
			case r.Y < top || r.Y+r.H > trigger.Y:
				t.Errorf("%q is drawn at %v, outside the list (%v..%v)", name, r, top, trigger.Y)
			default:
				shown++
			}
		}
		return shown, hidden
	}
	if shown, hidden := inBox(); shown < 9 || shown > 11 || hidden < 17 {
		t.Errorf("%d rows drawn and %d to scroll to, of 28 after the first", shown, hidden)
	}
	// The wheel brings the rest.
	tt.Scroll(ui.Point{X: rock.X + 20, Y: rock.Y + 60}, 0, 2000)
	arrive(tt)
	if a, ok := tt.AccessNamed("Curve 20"); !ok || a.Bounds.H != 28 || a.Bounds.Y+a.Bounds.H > trigger.Y {
		t.Errorf("scrolled to the end, Curve 20 is at %v", a.Bounds)
	}
	inBox()
}

func eqChoicesNames(s *Shell) []string {
	a := s.prefs().settings.Audio
	names, _ := eqChoices(a.EQ.Preset, eq.Presets(), a.EQCurves)
	for i, n := range names {
		names[i] = eqChoiceLabel(a.EQCurves, n)
	}
	return names
}

func TestTheListOffersCustomOnlyForACurveNobodyKept(t *testing.T) {
	presets := eq.Presets()
	curves := []settings.EQCurve{{Name: "Night drive"}, {Name: "my-mix"}}
	for value, wantCustom := range map[string]bool{
		"flat": false, "rock": false, "Night drive": false, "night DRIVE": false,
		"custom": true, "": true, "gone curve": true,
	} {
		options, _ := eqChoices(value, presets, curves)
		if got := slices.Contains(options, "custom"); got != wantCustom {
			t.Errorf("with %q chosen, Custom offered = %v", value, got)
		}
		if n := len(options); n != len(presets)+len(curves)+map[bool]int{true: 1}[wantCustom] {
			t.Errorf("with %q chosen the list has %d rows", value, n)
		}
	}
	// A kept curve reads as it was named; a preset is title-cased.
	if got := eqChoiceLabel(curves, "my-mix"); got != "my-mix" {
		t.Errorf("a kept curve reads %q", got)
	}
	if got := eqChoiceLabel(curves, "hip-hop"); got != "Hip Hop" {
		t.Errorf("a preset reads %q", got)
	}
}
