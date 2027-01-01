package window

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The releases before this one, from the modal and from Preferences
// (aria.fm-obkg).

func openOn(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	settle(tt)
	tt.Advance(300 * time.Millisecond)
	settle(tt)
}

func releasesShow(t *testing.T, tt *ui.Tester, when string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !tt.HasText(w) {
			t.Errorf("%s: no %q among %q", when, w, tt.Texts())
		}
	}
}

func TestWhatsNewEarlierReleases(t *testing.T) {
	_, tt := openWhatsNew(t, 1280, 820, fixtureNotes)
	shot(t, tt, "whats-new-1-news")
	if tt.HasText("v0.4.1") {
		t.Error("the modal opens on more than its own release")
	}
	openOn(t, tt, "Earlier releases")
	shot(t, tt, "whats-new-2-earlier")
	// Every headline of a release, not one that stands for it, and not the
	// release the modal is about.
	releasesShow(t, tt, "the list", "v0.4.1", "Oct 30", "Search as you type", "Sharper covers", "Dec 3, 2025")
	if tt.HasText("Ten-band equalizer") || tt.HasText("Open v0.5.0") {
		t.Error("the list of earlier releases has this one")
	}

	// A line opens what it's about where it is, and closes again. Others
	// stay as they are.
	const covers, search = "Artwork is fetched at the size it is shown", "Songs, albums and artists together, with the best match first"
	if tt.HasText(covers) {
		t.Error("a description shows before its line is clicked")
	}
	openOn(t, tt, "Sharper covers")
	openOn(t, tt, "Search as you type")
	shot(t, tt, "whats-new-3-line")
	releasesShow(t, tt, "two lines open", covers, search, "v0.4.2")
	line, text := place(t, tt, "Sharper covers"), place(t, tt, covers)
	if text.Y < line.Y+line.H-1 || text.Y > line.Y+line.H+8 {
		t.Errorf("the description is at %v, its line at %v", text, line)
	}
	openOn(t, tt, "Search as you type")
	if tt.HasText(search) || !tt.HasText(covers) {
		t.Error("closing one line didn't close it alone")
	}

	// The version opens the release whole, and Back is the list as it was.
	openOn(t, tt, "Open v0.4.1")
	shot(t, tt, "whats-new-4-release")
	releasesShow(t, tt, "the release", "What's new in v0.4.1", covers, search, "Full changelog")
	if tt.HasText("v0.4.2") {
		t.Error("the list is still there beside the release")
	}
	openOn(t, tt, "Back")
	releasesShow(t, tt, "back on the list", "Earlier releases", "v0.4.2", covers)
	if tt.HasText(search) {
		t.Error("Back opened a line that was closed")
	}
}

// However far into the releases it is closed from, the modal has been seen.
func TestWhatsNewClosedFromARelease(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 820, false)
	s.b.(*fixture).conn.notes = fixtureNotes
	s.pendingWhatsNew()
	settle(tt)
	openOn(t, tt, "Earlier releases")
	openOn(t, tt, "Open v0.4.1")
	drain(calls)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if got := next(t, calls); got != "dismiss-whats-new" || s.whatsNewOpen() {
		t.Errorf("Escape called %q, open %v", got, s.whatsNewOpen())
	}
}

// The list comes back to where it was left, in both places.
func TestReleasesKeepTheirPlace(t *testing.T) {
	check := func(t *testing.T, tt *ui.Tester, at, open string) {
		t.Helper()
		r := place(t, tt, at)
		for range 4 {
			tt.Scroll(ui.Point{X: r.X + 5, Y: r.Y + 5}, 0, 60)
			settle(tt)
		}
		before := place(t, tt, open)
		if before.Y >= place(t, tt, at).Y+1000 || place(t, tt, at).Y >= r.Y {
			t.Fatal("the list didn't scroll")
		}
		openOn(t, tt, open)
		if b := place(t, tt, "Back"); b.Y < 0 || b.Y > r.Y+20 {
			t.Errorf("the release opened scrolled: Back is at %v", b)
		}
		openOn(t, tt, "Back")
		if after := place(t, tt, open); after.Y < before.Y-1 || after.Y > before.Y+1 {
			t.Errorf("%q was at %v and came back at %v", open, before.Y, after.Y)
		}
	}
	t.Run("modal", func(t *testing.T) {
		_, tt := openWhatsNew(t, 1280, 520, fixtureNotes)
		openOn(t, tt, "Earlier releases")
		check(t, tt, "v0.4.2", "Open v0.4.0")
	})
	t.Run("preferences", func(t *testing.T) {
		// So short that the release overflows too, and would open part way
		// down; the tab's own button is out of reach at this height.
		s, tt, _ := openPrefs(t, 1280, 320)
		s.update(func() { s.prefs().tab = "whats-new" })
		settle(tt)
		check(t, tt, "v0.5.0", "Open v0.4.0")
		openOn(t, tt, "Open v0.4.0")
		if y := s.prefs().scroll.Y(); y != 0 {
			t.Errorf("the release opened %v down", y)
		}
	})
}

func TestWhatsNewAfterReleasesPassedOver(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	c := &s.b.(*fixture).conn
	c.notes, c.notesPassed = fixtureNotes, fixtureReleases[1:3]
	s.pendingWhatsNew()
	settle(tt)
	shot(t, tt, "whats-new-5-passed-over")
	releasesShow(t, tt, "the modal", "What's new in v0.5.0", "Ten-band equalizer", "v0.4.2", "v0.4.1", "Sharper covers",
		"Artwork is fetched at the size it is shown")
	openOn(t, tt, "Earlier releases")
	releasesShow(t, tt, "the list", "v0.4.0", "v0.3.0")
	if tt.HasText("v0.4.1") {
		t.Error("the earlier releases repeat what the modal showed")
	}
}

// With nothing earlier to read, nothing offers it.
func TestWhatsNewOfTheFirstRelease(t *testing.T) {
	_, tt := openWhatsNew(t, 1280, 820, fixtureReleases[len(fixtureReleases)-1])
	releasesShow(t, tt, "the modal", "What's new in v0.3.0", "Full changelog")
	if tt.HasText("Earlier releases") {
		t.Error("the first release offers earlier ones")
	}
}

// Preferences has the releases whether or not the modal opens by itself.
func TestPreferencesWhatsNew(t *testing.T) {
	s, tt, calls := openPrefs(t, 1280, 820)
	const title = "Show What's New first launch after updates"
	if tt.HasText(title) {
		t.Error("the switch is still on General")
	}
	openOn(t, tt, "What's new")
	drain(calls)
	clickToggle(t, tt, 1280, title)
	if got := next(t, calls); got != "set-whats-new-auto" {
		t.Errorf("the switch called %q", got)
	}
	settle(tt)
	if s.prefs().settings.Update.WhatsNewAutoShow {
		t.Error("the switch didn't move")
	}
	releasesShow(t, tt, "the tab", "v0.5.0", "Ten-band equalizer", "v0.4.2")
	shot(t, tt, "whats-new-6-prefs")
	openOn(t, tt, "Open v0.5.0")
	shot(t, tt, "whats-new-7-prefs-release")
	releasesShow(t, tt, "the release", "What's new in v0.5.0", "Full changelog")
	if tt.HasText(title) {
		t.Error("the switch stays over a release")
	}
}

// From the keyboard: Back has the focus in a release, the row it was opened
// from has it after, and Enter opens a line.
func TestReleasesByKeyboard(t *testing.T) {
	_, tt := openWhatsNew(t, 1280, 820, fixtureNotes)
	openOn(t, tt, "Earlier releases")
	openOn(t, tt, "Open v0.4.2")
	if !tt.Focused("Back") {
		t.Error("the release opened without the focus on Back")
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if !tt.Focused("Open v0.4.2") {
		t.Error("the list came back without the focus on the release it left")
	}
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	releasesShow(t, tt, "Enter on a line", "The first click after a long pause no longer does nothing")
}

func TestReleaseDate(t *testing.T) {
	day := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		day  time.Time
		year int
		want string
	}{{day, 2026, "Dec 28"}, {day, 2027, "Dec 28, 2026"}, {time.Time{}, 2026, ""}} {
		if got := releaseDate(c.day, time.Date(c.year, 12, 30, 0, 0, 0, 0, time.Local)); got != c.want {
			t.Errorf("releaseDate(%v) in %d = %q, want %q", c.day, c.year, got, c.want)
		}
	}
}

// A description stands on its own line, so it starts as a sentence does.
// Names keep the way they are written.
func TestDescriptionsStartWithACapital(t *testing.T) {
	for in, want := range map[string]string{
		"find and follow shows": "Find and follow shows",
		"aria.fm holds it":      "aria.fm holds it",
		"macOS too":             "macOS too",
		"Ctrl/⌘ with +":         "Ctrl/⌘ with +",
		"there's a setup":       "There's a setup",
		"Éa, écoute":            "Éa, écoute",
		"":                      "",
	} {
		if got := sentence(in); got != want {
			t.Errorf("sentence(%q) = %q, want %q", in, got, want)
		}
	}
}
