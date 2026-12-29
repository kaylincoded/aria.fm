package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// A write that fails used to leave the edit in the store: Update reported
// the failure, the control that made it went back, and Get kept answering
// with the value that "didn't save" until the next successful write put it
// in the file after all (aria.fm-i24e.21). After a failed write the store
// holds what the file holds.

// blockSaves makes every save of s fail, whoever runs the test: the name
// save writes its temp file under is taken by a directory. The returned func
// lets saves through again.
func blockSaves(t *testing.T, s *Store) func() {
	t.Helper()
	tmp := s.Path() + ".tmp"
	if err := os.Mkdir(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if err := os.Remove(tmp); err != nil {
			t.Fatal(err)
		}
	}
}

func fileOf(t *testing.T, s *Store) string {
	t.Helper()
	b, err := os.ReadFile(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestFailedUpdateLeavesTheStoreAsTheFile(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Update(func(s *Settings) {
		s.Audio.VolumePercent = 40
		s.Audio.EQ = EQSettings{Enabled: true, Preset: "custom", Gains: []float64{1, 2, 3, 0, 0, 0, 0, 0, 0, 0}}
	}); err != nil {
		t.Fatal(err)
	}
	before, onDisk := s.Get(), fileOf(t, s)
	before.Audio.EQ.Gains = append([]float64(nil), before.Audio.EQ.Gains...)

	unblock := blockSaves(t, s)
	if err := s.Update(func(s *Settings) {
		s.UI.Theme = "builtin:nord"
		s.Audio.VolumePercent = 10
		// In place, as an edit of one band would be: the slice is shared
		// with every copy Get handed out.
		s.Audio.EQ.Gains[0] = 9
	}); err == nil {
		t.Fatal("Update reported success for a write that failed")
	}
	if got := s.Get(); !reflect.DeepEqual(got, before) {
		t.Errorf("after a failed write the store holds\n %+v\nwant what it held before, which is what the file holds:\n %+v", got, before)
	}
	if got := fileOf(t, s); got != onDisk {
		t.Errorf("the failed write changed settings.json:\n%s", got)
	}

	// The next write that works must carry its own edit and nothing of the
	// one that was reported as failed.
	unblock()
	if err := s.Update(func(s *Settings) { s.UI.HotkeyHints = "always" }); err != nil {
		t.Fatal(err)
	}
	re, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := re.Get()
	if got.UI.Theme != before.UI.Theme || got.Audio.VolumePercent != 40 || got.Audio.EQ.Gains[0] != 1 {
		t.Errorf("a later save wrote the edit that had failed: theme %q, volume %d, first band %v",
			got.UI.Theme, got.Audio.VolumePercent, got.Audio.EQ.Gains[0])
	}
	if got.UI.HotkeyHints != "always" {
		t.Errorf("the later edit itself was lost: hotkey hints %q", got.UI.HotkeyHints)
	}
	if !reflect.DeepEqual(got, s.Get()) {
		t.Errorf("store and file disagree:\n store %+v\n file  %+v", s.Get(), got)
	}
}

func TestFailedSetProviderLeavesTheStoreAsTheFile(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetProvider("alpha", json.RawMessage(`{"quality":"high"}`)); err != nil {
		t.Fatal(err)
	}
	unblock := blockSaves(t, s)
	if err := s.SetProvider("alpha", json.RawMessage(`{"quality":"low"}`)); err == nil {
		t.Fatal("replacing reported success for a write that failed")
	}
	if got := string(s.Provider("alpha")); got != `{"quality":"high"}` {
		t.Errorf("after a failed replace the store holds %s", got)
	}
	if err := s.SetProvider("alpha", nil); err == nil {
		t.Fatal("removing reported success for a write that failed")
	}
	if got := string(s.Provider("alpha")); got != `{"quality":"high"}` {
		t.Errorf("after a failed remove the store holds %q", got)
	}
	if err := s.SetProvider("beta", json.RawMessage(`{"a":1}`)); err == nil {
		t.Fatal("adding reported success for a write that failed")
	}
	if got := s.Provider("beta"); got != nil {
		t.Errorf("after a failed add the store holds %s", got)
	}

	unblock()
	if err := s.Update(func(s *Settings) { s.UI.HotkeyHints = "never" }); err != nil {
		t.Fatal(err)
	}
	re, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(re.Provider("alpha")); got != `{"quality":"high"}` {
		t.Errorf("a later save wrote the provider edit that had failed: %s", got)
	}
	if got := re.Provider("beta"); got != nil {
		t.Errorf("a later save wrote the provider that had failed to be added: %s", got)
	}
}

// A store with nowhere to write (Recovery.Unsaved) says it holds the
// defaults in memory: it does, whatever was tried.
func TestUnsavedStoreKeepsTheDefaults(t *testing.T) {
	notADir := filepath.Join(t.TempDir(), "aria.fm")
	if err := os.WriteFile(notADir, []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := Open(notADir)
	if rec := s.Recovery(); rec == nil || !rec.Unsaved {
		t.Fatalf("Recovery = %+v, want unsaved", rec)
	}
	if err := s.Update(func(s *Settings) { s.UI.Theme = "omarchy"; s.Audio.EQ.Gains[3] = 4 }); err == nil {
		t.Fatal("Update reported success with nowhere to write")
	}
	if got := s.Get(); !reflect.DeepEqual(got, Defaults()) {
		t.Errorf("the store holds %+v, want the defaults", got)
	}
	if err := s.SetProvider("alpha", json.RawMessage(`{"a":1}`)); err == nil {
		t.Fatal("SetProvider reported success with nowhere to write")
	}
	if got := s.Provider("alpha"); got != nil {
		t.Errorf("the store holds provider settings it could not write: %s", got)
	}
}

// Update hands fn a copy, Get hands its caller one, and detached clones what
// a copy shares with the store. A slice, map or pointer added to Settings
// needs the same there, or an edit in place would reach the store before its
// write succeeds, or with no write at all.
func TestSettingsCopyIsDeep(t *testing.T) {
	var refs []string
	var walk func(reflect.Type, string)
	walk = func(ty reflect.Type, at string) {
		switch ty.Kind() {
		case reflect.Struct:
			for i := 0; i < ty.NumField(); i++ {
				walk(ty.Field(i).Type, at+"."+ty.Field(i).Name)
			}
		case reflect.Slice, reflect.Map, reflect.Pointer, reflect.Interface, reflect.Chan, reflect.Func:
			refs = append(refs, at)
		}
	}
	walk(reflect.TypeOf(Settings{}), "Settings")
	if want := []string{"Settings.Audio.EQ.Gains", "Settings.Audio.EQCurves", "Settings.UI.HiddenLibraryTabs"}; !reflect.DeepEqual(refs, want) {
		t.Errorf("Settings shares %v between copies; detached clones %v", refs, want)
	}
}

// The curves kept by name are a slice of slices: a copy shares neither the
// list nor any curve's gains with the store (aria.fm-0hrx.19).
func TestKeptCurvesAreDetached(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Update(func(v *Settings) {
		v.Audio.EQCurves = []EQCurve{{Name: "Warm", Gains: []float64{1, 2, 3}}}
	}); err != nil {
		t.Fatal(err)
	}
	got := s.Get()
	got.Audio.EQCurves[0].Gains[0] = 9
	got.Audio.EQCurves[0].Name = "Changed"
	if kept := s.Get().Audio.EQCurves[0]; kept.Name != "Warm" || kept.Gains[0] != 1 {
		t.Errorf("writing into a copy reached the store: %+v", kept)
	}
	// A file from before the curves has none, and writes none.
	if Defaults().Audio.EQCurves != nil {
		t.Error("the defaults keep curves")
	}
}
