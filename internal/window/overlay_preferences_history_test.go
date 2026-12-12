package window

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
)

// aria.fm-wl67.10: Preferences ▸ History.

// historyPrefs opens Preferences on its History tab, with a place for an
// export to go: the returned path is where the next one is saved, and
// empty it to back out of the dialog.
func historyPrefs(t *testing.T, w, h int) (*Shell, *ui.Tester, chan string, *string) {
	t.Helper()
	s, tt, calls := openPrefs(t, w, h)
	to := new(string)
	prev := chooseSaveFile
	chooseSaveFile = func(string) (string, error) { return *to, nil }
	t.Cleanup(func() { chooseSaveFile = prev })
	tap(t, tt, "History")
	settle(tt)
	return s, tt, calls, to
}

// The tab as it stands, for the eye.
func TestHistoryPrefsShots(t *testing.T) {
	for _, w := range []int{1280, 420} {
		_, tt, _, _ := historyPrefs(t, w, 800)
		shot(t, tt, "prefs-history-"+strconv.Itoa(w))
		tap(t, tt, "Delete")
		settle(tt)
		shot(t, tt, "prefs-history-confirm-"+strconv.Itoa(w))
	}
}

// export presses the Export row's button: the row's name and the button's
// are the same word, and Find lands on the name.
func export(t *testing.T, tt *ui.Tester) {
	t.Helper()
	clickToggle(t, tt, 1280, "Export")
}

// called is what the UI has asked of the backend and nobody has read yet.
func called(calls chan string) []string {
	var got []string
	for {
		select {
		case c := <-calls:
			got = append(got, c)
		default:
			return got
		}
	}
}

// held is how many plays the fixture's log holds.
func held(t *testing.T, s *Shell) int {
	t.Helper()
	log, err := s.b.(*fixture).statsLog()
	if err != nil {
		t.Fatal(err)
	}
	n, err := log.Count()
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// The tab says what the canvas says, in words that hold for everyone: the
// history is aria.fm's copy, on this computer, and the music service's own
// record is none of its business.
func TestHistoryTabSaysWhoseHistoryItIs(t *testing.T) {
	_, tt, _, _ := historyPrefs(t, 1280, 800)
	for _, want := range []string{
		"Keep my listening history",
		"The history aria.fm gathers is stored on this computer only. Turning this off stops recording; what is already there stays until you delete it.",
		"Export",
		"Everything aria.fm has recorded, as one file you can open anywhere.",
		"Delete history",
		"All of it, from aria.fm's copy. The record your music service keeps is not affected. This cannot be undone.",
	} {
		if !tt.HasText(want) {
			t.Errorf("the History tab lacks %q", want)
		}
	}
	// It sits between Playback and Account in the rail.
	if !inOrder(tt.Texts(), []string{"Playback", "History", "Account"}) {
		t.Errorf("the rail reads %q", tt.Texts())
	}
}

func TestKeepingHistoryIsASwitch(t *testing.T) {
	s, tt, calls, _ := historyPrefs(t, 1280, 800)
	f := s.b.(*fixture)
	called(calls)
	clickToggle(t, tt, 1280, "Keep my listening history")
	awaitCall(t, calls, "set-keep-history")
	settle(tt)
	if !s.prefs().settings.History.Off || !f.settings.History.Off {
		t.Errorf("switched off, the page holds %+v and the backend %+v", s.prefs().settings.History, f.settings.History)
	}
	clickToggle(t, tt, 1280, "Keep my listening history")
	awaitCall(t, calls, "set-keep-history")
	settle(tt)
	if s.prefs().settings.History.Off || f.settings.History.Off {
		t.Errorf("switched on again, the page holds %+v and the backend %+v", s.prefs().settings.History, f.settings.History)
	}
	// A save that fails puts the switch back and says so.
	f.failSet = true
	clickToggle(t, tt, 1280, "Keep my listening history")
	settle(tt)
	if s.prefs().settings.History.Off || !tt.HasText("Couldn't save setting: nope") {
		t.Errorf("after a failed save the page holds %+v: %q", s.prefs().settings.History, tt.Texts())
	}
}

func TestExportWritesTheHistoryWhereTheListenerSays(t *testing.T) {
	s, tt, calls, to := historyPrefs(t, 1280, 800)
	n := held(t, s)
	// The file is offered under a name with the day in it, as a
	// spreadsheet's.
	asked := ""
	chooseSaveFile = func(name string) (string, error) { asked = name; return *to, nil }
	*to = filepath.Join(t.TempDir(), "mine.csv")
	called(calls)
	export(t, tt)
	awaitCall(t, calls, "export-history:"+*to)
	settle(tt)
	if want := "aria.fm-history-" + time.Now().Format(time.DateOnly) + ".csv"; asked != want {
		t.Errorf("the file was offered as %q, want %q", asked, want)
	}
	data, err := os.ReadFile(*to)
	if err != nil || strings.Count(string(data), "\n") != n+1 {
		t.Errorf("the file holds %d lines, %v; want a header and %d plays", strings.Count(string(data), "\n"), err, n)
	}
	if want := "Exported " + plural(n, "play"); !tt.HasText(want) {
		t.Errorf("no word of the export, want %q: %q", want, tt.Texts())
	}
	// The listener backs out of the dialog: nothing is written or said.
	tt.Advance(10 * time.Second)
	settle(tt)
	*to = ""
	export(t, tt)
	settle(tt)
	if got := called(calls); slices.ContainsFunc(got, func(c string) bool { return strings.HasPrefix(c, "export-history") }) || tt.HasText("Exported "+plural(n, "play")) {
		t.Errorf("backing out of the dialog still exported: %q", got)
	}
	// An export that fails says so.
	*to = filepath.Join(t.TempDir(), "mine.csv")
	s.b.(*fixture).statsErr = errors.New("disk I/O error")
	export(t, tt)
	settle(tt)
	if !tt.HasText("Couldn't export the history: disk I/O error") {
		t.Errorf("no word of the failed export: %q", tt.Texts())
	}
	// And the button works again after each of them.
	s.b.(*fixture).statsErr = nil
	called(calls)
	export(t, tt)
	awaitCall(t, calls, "export-history:"+*to)
}

// With no dialog to ask where the file goes there is no export to offer.
func TestExportNeedsSomewhereToSave(t *testing.T) {
	prev := chooseSaveFile
	chooseSaveFile = nil
	t.Cleanup(func() { chooseSaveFile = prev })
	_, tt, _ := openPrefs(t, 1280, 800)
	tap(t, tt, "History")
	settle(tt)
	if tt.HasText("Export") || !tt.HasText("Delete history") {
		t.Errorf("with nowhere to save, the tab reads %q", tt.Texts())
	}
}

// Delete asks first, saying how much goes, and Cancel leaves it all.
func TestDeleteHistoryAsksFirst(t *testing.T) {
	s, tt, calls, to := historyPrefs(t, 1280, 800)
	n := held(t, s)
	ask := "Delete all " + plural(n, "play") + " from the listening history?"
	if tt.HasText(ask) || tt.HasText("Delete all") {
		t.Fatalf("the question is up before anyone asked: %q", tt.Texts())
	}
	tap(t, tt, "Delete")
	settle(tt)
	if !tt.HasText(ask) || !tt.HasText("Delete all") || !tt.HasText("Cancel") {
		t.Fatalf("Delete did not ask %q: %q", ask, tt.Texts())
	}
	called(calls)
	tap(t, tt, "Cancel")
	settle(tt)
	if got := called(calls); slices.Contains(got, "delete-history") || held(t, s) != n || tt.HasText(ask) {
		t.Errorf("Cancel left %d of %d plays, the question up %v, calls %q", held(t, s), n, tt.HasText(ask), got)
	}
	// One more play is recorded before it is asked again: the question
	// counts afresh each time it is put.
	log, err := s.b.(*fixture).statsLog()
	if err != nil {
		t.Fatal(err)
	}
	if added, err := log.Record(history.Play{
		Source: history.SourceApp, Provider: "fixture", MsPlayed: 200_000, PlayedAtMs: time.Now().UnixMilli(),
		TrackRef: "fixture:track:one-more", TrackName: "One More",
	}); err != nil || !added {
		t.Fatalf("one more play: %v, %v", added, err)
	}
	ask = "Delete all " + plural(n+1, "play") + " from the listening history?"
	// Asked again and confirmed, it all goes, and the pages that had read
	// it read again.
	s.cache["stats:probe"] = &loaded{done: true}
	s.cache["own:probe"] = &loaded{done: true}
	tap(t, tt, "Delete")
	settle(tt)
	if !tt.HasText(ask) {
		t.Fatalf("asked again with one more play, want %q: %q", ask, tt.Texts())
	}
	tap(t, tt, "Delete all")
	awaitCall(t, calls, "delete-history")
	settle(tt)
	if held(t, s) != 0 || !tt.HasText("Listening history deleted") {
		t.Errorf("confirmed, %d plays are left: %q", held(t, s), tt.Texts())
	}
	// The question is answered, and gone: nothing stands under the row.
	for _, gone := range []string{"Delete all", "Cancel", "The listening history is empty."} {
		if tt.HasText(gone) {
			t.Errorf("after the delete %q still stands: %q", gone, tt.Texts())
		}
	}
	if _, kept := s.cache["stats:probe"]; kept {
		t.Errorf("what Stats had read of the history was kept")
	}
	if _, kept := s.cache["own:probe"]; kept {
		t.Errorf("what the pages had read of the listener's plays was kept")
	}
	// Recording goes on: it was the history that went, not the switch.
	if s.prefs().settings.History.Off {
		t.Errorf("the delete switched recording off")
	}
	// The tab is free again: an export still goes out, and asked to delete
	// what is no longer there, it says there is nothing and offers only
	// the way out.
	called(calls)
	*to = filepath.Join(t.TempDir(), "after.csv")
	export(t, tt)
	if got := next(t, calls); !strings.HasPrefix(got, "export-history:") {
		t.Errorf("after a delete, Export asked %q of the backend", got)
	}
	settle(tt)
	tap(t, tt, "Delete")
	settle(tt)
	if !tt.HasText("The listening history is empty.") || tt.HasText("Delete all") || tt.HasText("Cancel") {
		t.Fatalf("asked to delete an empty history: %q", tt.Texts())
	}
	// The line's own Close, at its right end: the dialog has one too.
	clickToggle(t, tt, 1280, "The listening history is empty.")
	settle(tt)
	if tt.HasText("The listening history is empty.") || !tt.HasText("Delete history") {
		t.Errorf("Close did not take the line down and leave the tab: %q", tt.Texts())
	}
}

// A delete that fails says so, and leaves the question up to try again.
func TestADeleteThatFailsSaysSo(t *testing.T) {
	s, tt, _, _ := historyPrefs(t, 1280, 800)
	tap(t, tt, "Delete")
	settle(tt)
	s.b.(*fixture).statsErr = errors.New("disk I/O error")
	tap(t, tt, "Delete all")
	settle(tt)
	if !tt.HasText("Couldn't delete the history: disk I/O error") || !tt.HasText("Delete all") {
		t.Errorf("after a failed delete: %q", tt.Texts())
	}
}

// On a narrow window the rows and the question stay inside the dialog.
func TestHistoryTabFitsANarrowWindow(t *testing.T) {
	_, tt, _, _ := historyPrefs(t, 420, 800)
	tap(t, tt, "Delete")
	settle(tt)
	for _, mark := range []string{"Export", "Delete all", "Cancel"} {
		if r := place(t, tt, mark); r.X < 20 || r.X+r.W > 400 {
			t.Errorf("%q is at %+v, outside a dialog of 420", mark, r)
		}
	}
}
