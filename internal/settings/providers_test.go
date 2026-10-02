package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// A settings.json shaped like a real profile from before the providers
// namespace: every section, non-default values throughout.
const existingProfile = `{
  "cache": {"audio_limit_bytes": 0},
  "audio": {"volume_percent": 37, "eq": {"enabled": true, "preset": "custom", "gains": [1,2,3,4,5,6,7,8,9,10]}},
  "update": {"auto_check": false, "whats_new_auto_show": false, "last_seen_version": "0.8.0"},
  "ui": {"hotkey_hints": "always", "theme": "custom"},
  "playback": {"autoplay": "off"}
}`

func writeProfile(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// Every value in an existing profile survives the providers namespace being
// written beside it, and reading it back (aria.fm-lf48.2, plan D9).
func TestExistingSettingsSurviveTheProvidersNamespace(t *testing.T) {
	dir := writeProfile(t, existingProfile)
	before, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := before.Get()

	if err := before.SetProvider("alpha", json.RawMessage(`{"quality":"high"}`)); err != nil {
		t.Fatal(err)
	}
	after, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := after.Get(); !reflect.DeepEqual(got, want) {
		t.Errorf("settings changed:\n got %+v\nwant %+v", got, want)
	}
	if got := string(after.Provider("alpha")); got != `{"quality":"high"}` {
		t.Errorf("provider settings = %s", got)
	}
	// The explicit zero (unlimited) is still explicit, not reset to the
	// default: the raw key survived the rewrite.
	if after.Get().Cache.AudioLimitBytes != 0 {
		t.Error("cache.audio_limit_bytes = 0 was lost")
	}
}

// Ordinary updates keep the providers namespace.
func TestUpdateKeepsProviderSettings(t *testing.T) {
	dir := writeProfile(t, existingProfile)
	s, _ := NewStore(dir)
	if err := s.SetProvider("alpha", json.RawMessage(`{"a":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(func(st *Settings) { st.Audio.VolumePercent = 80 }); err != nil {
		t.Fatal(err)
	}
	re, _ := NewStore(dir)
	if string(re.Provider("alpha")) != `{"a":1}` {
		t.Errorf("an update dropped provider settings: %s", re.Provider("alpha"))
	}
	if re.Get().Audio.VolumePercent != 80 {
		t.Error("the update itself was lost")
	}
}

// Provider settings are the provider's: they never reach the frontend,
// which reads and writes Settings.
func TestProviderSettingsStayOutOfSettings(t *testing.T) {
	s, _ := NewStore(writeProfile(t, existingProfile))
	_ = s.SetProvider("alpha", json.RawMessage(`{"secretish":"x"}`))
	out, err := json.Marshal(s.Get())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "providers") || strings.Contains(string(out), "secretish") {
		t.Errorf("provider settings reached Settings: %s", out)
	}
}

func TestSetProviderRefusesNonObjects(t *testing.T) {
	s, _ := NewStore(writeProfile(t, existingProfile))
	for _, raw := range []string{`[]`, `"x"`, `1`, `null`, `{`} {
		if err := s.SetProvider("alpha", json.RawMessage(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	if err := s.SetProvider("", json.RawMessage(`{}`)); err == nil {
		t.Error("accepted an empty id")
	}
	if err := s.SetProvider("alpha", json.RawMessage(`{"a":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.SetProvider("alpha", nil); err != nil {
		t.Fatal(err)
	}
	re, _ := NewStore(s.Path()[:len(s.Path())-len("/settings.json")])
	if re.Provider("alpha") != nil {
		t.Error("removed provider settings came back")
	}
}

// The phase gate's check on a real profile (aria.fm-lf48.2): point
// ARIA_SETTINGS_COPY at a COPY of a real settings.json. The test works on its
// own copy of that, so even the copy is never written.
func TestRealProfileCopySurvives(t *testing.T) {
	src := os.Getenv("ARIA_SETTINGS_COPY")
	if src == "" {
		t.Skip("set ARIA_SETTINGS_COPY to a copy of a real settings.json")
	}
	body, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	dir := writeProfile(t, string(body))
	before, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := before.Get()
	if err := before.SetProvider("probe", json.RawMessage(`{"probe":true}`)); err != nil {
		t.Fatal(err)
	}
	after, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := after.Get(); !reflect.DeepEqual(got, want) {
		t.Errorf("a real profile's settings changed:\n got %+v\nwant %+v", got, want)
	}
	// Every top-level section of the original is still there.
	var orig, now map[string]json.RawMessage
	_ = json.Unmarshal(body, &orig)
	saved, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	_ = json.Unmarshal(saved, &now)
	for k := range orig {
		if _, ok := now[k]; !ok {
			t.Errorf("section %q was dropped", k)
		}
	}
	t.Logf("%d sections kept, providers namespace added", len(orig))
}
