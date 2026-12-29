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
	if !strings.Contains(read(t, "internal/window/overlay_preferences.go"), `Label("Preferences")`) {
		t.Fatal("internal/window/overlay_preferences.go no longer labels its window Preferences: what the README should say has changed")
	}
	for _, file := range preferencesDocs {
		for i, line := range strings.Split(read(t, file), "\n") {
			if settingsWord.MatchString(line) {
				t.Errorf("%s:%d says Settings where the app says Preferences: %.160s", file, i+1, strings.TrimSpace(line))
			}
		}
	}
}

// settingsWord is the word as a name. "settings" in lower case is the file
// and the Go package, which are called that.
var settingsWord = regexp.MustCompile(`\bSettings\b`)

// preferencesDocs are the files held to the app's word for its window.
var preferencesDocs = []string{"README.md", "docs/features.md", "docs/install.md"}

// asPublished are the notes of releases that shipped saying "Settings", and
// the history that summarizes them. They are records of what was published
// with those releases and are left as they were (aria.fm-i24e.33); the notes
// What's New shows are the running version's, so no one on a current build
// is shown them.
var asPublished = []string{
	"docs/releases/v0.6.6.md",
	"docs/releases/v0.6.7.md",
	"docs/releases/v0.7.6.md",
	"docs/release-history.md",
}

// The check above must never be widened over the published notes: it would
// ask for history to be rewritten. And they are still what was published.
func TestPublishedNotesAreLeftAsPublished(t *testing.T) {
	for _, file := range asPublished {
		for _, held := range preferencesDocs {
			if held == file || strings.HasSuffix(held, "/") && strings.HasPrefix(file, held) {
				t.Errorf("%s is held to \"Preferences\" through %s; it is a record of a release and stays as published", file, held)
			}
		}
		if !settingsWord.MatchString(read(t, file)) {
			t.Errorf("%s no longer says Settings: published notes are not edited to today's names", file)
		}
	}
}
