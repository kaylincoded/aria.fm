package app

import (
	"reflect"
	"strings"
	"testing"

	"aria.fm/internal/audio/eq"
	"aria.fm/internal/settings"
)

// aria.fm-0hrx.19: curves saved by name.

func curveApp(t *testing.T) (*App, *[][]float64) {
	t.Helper()
	a, _ := liveApp(t)
	live := &[][]float64{}
	a.liveEQ = func(gains []float64) { *live = append(*live, append([]float64(nil), gains...)) }
	return a, live
}

func curveNames(curves []settings.EQCurve) string {
	var out []string
	for _, c := range curves {
		out = append(out, c.Name)
	}
	return strings.Join(out, ",")
}

func TestACurveIsSavedByNameAndBecomesTheOnePlaying(t *testing.T) {
	a, live := curveApp(t)
	mine := []float64{6, 4, 2, 0, 0, 0, 0, 2, 4, 6}
	if err := a.SetEQ(true, "custom", mine); err != nil {
		t.Fatal(err)
	}
	if err := a.SaveEQCurve("  Night   drive ", mine); err != nil {
		t.Fatal(err)
	}
	got := a.settings.Get().Audio
	if curveNames(got.EQCurves) != "Night drive" || !reflect.DeepEqual(got.EQCurves[0].Gains, mine) {
		t.Fatalf("kept %+v, want the curve under its tidied name", got.EQCurves)
	}
	if got.EQ.Preset != "Night drive" || !got.EQ.Enabled || !reflect.DeepEqual(got.EQ.Gains, mine) {
		t.Errorf("the EQ is %+v, want the saved curve chosen and still on", got.EQ)
	}
	if n := len(*live); n != 2 || !reflect.DeepEqual((*live)[1], mine) {
		t.Errorf("the output was handed %v", *live)
	}
	// A fader moved after is SetEQ's "custom", which replaces EQ whole:
	// the kept curves are not EQ's to lose.
	if err := a.SetEQ(true, "custom", []float64{1}); err != nil {
		t.Fatal(err)
	}
	if got := a.settings.Get().Audio.EQCurves; curveNames(got) != "Night drive" || !reflect.DeepEqual(got[0].Gains, mine) {
		t.Errorf("a fader move left the curves as %+v", got)
	}
	// It survives the file.
	if again := settings.Open(dirOf(a.SettingsPath())).Get().Audio.EQCurves; curveNames(again) != "Night drive" {
		t.Errorf("read back from the file: %+v", again)
	}
}

func dirOf(path string) string { return path[:strings.LastIndexByte(path, '/')] }

func TestSavingUnderAKeptNameReplacesIt(t *testing.T) {
	a, _ := curveApp(t)
	for _, c := range []struct {
		name string
		g    float64
	}{{"Warm", 1}, {"Bright", 2}, {"warm", 3}} {
		if err := a.SaveEQCurve(c.name, []float64{c.g}); err != nil {
			t.Fatal(err)
		}
	}
	got := a.settings.Get().Audio.EQCurves
	if curveNames(got) != "warm,Bright" || got[0].Gains[0] != 3 {
		t.Errorf("kept %+v, want two curves, the first replaced in its place under the name last typed", got)
	}
	// Gains are held to the bands there are and to what a fader reaches.
	if err := a.SaveEQCurve("Wild", []float64{99, -99, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}); err != nil {
		t.Fatal(err)
	}
	wild := a.settings.Get().Audio.EQCurves[2].Gains
	if len(wild) != eq.BandCount || wild[0] != eq.MaxGainDB || wild[1] != -eq.MaxGainDB {
		t.Errorf("kept gains %v", wild)
	}
}

func TestACurveNeedsANameOfItsOwn(t *testing.T) {
	a, live := curveApp(t)
	for _, bad := range []string{"", "   ", "custom", "Custom", "rock", "Rock", "Hip Hop", "hip-hop", "BASS BOOST", strings.Repeat("x", eqCurveNameMax+1)} {
		if err := a.SaveEQCurve(bad, []float64{1}); err == nil {
			t.Errorf("a curve was saved as %q", bad)
		}
	}
	if got := a.settings.Get().Audio; len(got.EQCurves) != 0 || len(*live) != 0 {
		t.Errorf("refused names left %+v and reached the output %d times", got.EQCurves, len(*live))
	}
	if err := a.SaveEQCurve(strings.Repeat("é", eqCurveNameMax), nil); err != nil {
		t.Errorf("a name of exactly %d characters was refused: %v", eqCurveNameMax, err)
	}
}

func TestOnlySoManyCurvesAreKept(t *testing.T) {
	a, _ := curveApp(t)
	for i := range eqCurvesMax {
		if err := a.SaveEQCurve("curve "+string(rune('a'+i)), []float64{float64(i % 12)}); err != nil {
			t.Fatalf("curve %d: %v", i, err)
		}
	}
	before := a.settings.Get().Audio
	if err := a.SaveEQCurve("one too many", []float64{5}); err == nil {
		t.Fatal("a curve past the limit was saved")
	}
	if got := a.settings.Get().Audio; len(got.EQCurves) != eqCurvesMax || got.EQ.Preset != before.EQ.Preset {
		t.Errorf("the refused curve left %d kept and %q chosen", len(got.EQCurves), got.EQ.Preset)
	}
	// One already kept can still be saved over.
	if err := a.SaveEQCurve("curve a", []float64{7}); err != nil {
		t.Errorf("replacing a kept curve at the limit: %v", err)
	}
}

func TestDeletingACurve(t *testing.T) {
	a, live := curveApp(t)
	for _, n := range []string{"Warm", "Bright"} {
		if err := a.SaveEQCurve(n, []float64{4}); err != nil {
			t.Fatal(err)
		}
	}
	heard := len(*live)
	// Not the one playing: only the list changes.
	if err := a.DeleteEQCurve("warm"); err != nil {
		t.Fatal(err)
	}
	if got := a.settings.Get().Audio; curveNames(got.EQCurves) != "Bright" || got.EQ.Preset != "Bright" {
		t.Errorf("after deleting the other: kept %q, chosen %q", curveNames(got.EQCurves), got.EQ.Preset)
	}
	// The one playing: its sound stays, and is called custom.
	if err := a.DeleteEQCurve("Bright"); err != nil {
		t.Fatal(err)
	}
	got := a.settings.Get().Audio
	if got.EQCurves != nil || got.EQ.Preset != "custom" || got.EQ.Gains[0] != 4 || len(*live) != heard {
		t.Errorf("after deleting the one playing: %+v, output handed %d more", got, len(*live)-heard)
	}
	if err := a.DeleteEQCurve("never kept"); err != nil {
		t.Errorf("deleting a name nothing is kept under: %v", err)
	}
}

// A save that fails keeps the sound, the choice and the list as they were.
func TestAFailedCurveSaveChangesNothing(t *testing.T) {
	a, _, block, _ := savingApp(t)
	var live [][]float64
	a.liveEQ = func(gains []float64) { live = append(live, gains) }
	block()
	if err := a.SaveEQCurve("Warm", []float64{4}); err == nil {
		t.Fatal("a save that failed reported success")
	}
	if got := a.settings.Get().Audio; len(got.EQCurves) != 0 || got.EQ.Preset == "Warm" || len(live) != 0 {
		t.Errorf("a failed save left %+v and reached the output %d times", got, len(live))
	}
	if err := a.DeleteEQCurve("Warm"); err == nil {
		t.Error("a delete that could not be saved reported success")
	}
}
