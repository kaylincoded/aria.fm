package repocheck

import (
	"regexp"
	"strings"
	"testing"
)

// The README names the app's places as the app does. Its feature list sent
// the reader to "Settings" for What's New; the window is Preferences
// (aria.fm-i24e.22).
func TestReadmeCallsPreferencesWhatTheAppDoes(t *testing.T) {
	if !strings.Contains(read(t, "cmd/aria.fm/preferences.go"), `Label("Preferences")`) {
		t.Fatal("cmd/aria.fm/preferences.go no longer labels its window Preferences: what the README should say has changed")
	}
	// The word as a name. "settings" in lower case is the file and the Go
	// package, which are called that.
	settings := regexp.MustCompile(`\bSettings\b`)
	for i, line := range strings.Split(read(t, "README.md"), "\n") {
		if settings.MatchString(line) {
			t.Errorf("README.md:%d says Settings where the app says Preferences: %.160s", i+1, strings.TrimSpace(line))
		}
	}
}
