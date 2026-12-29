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
		"All of it or a range of dates, from aria.fm's copy. The record your music service keeps is not affected. This cannot be undone.",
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
	// The red button says how many plays go (aria.fm-wl67.24).
	red := "Delete " + plural(n, "play")
	if tt.HasText(ask) || tt.HasText(red) {
		t.Fatalf("the question is up before anyone asked: %q", tt.Texts())
	}
	tap(t, tt, "Delete")
	settle(tt)
	if !tt.HasText(ask) || !tt.HasText(red) || !tt.HasText("Cancel") {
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
	red = "Delete " + plural(n+1, "play")
	// Asked again and confirmed, it all goes, and the pages that had read
	// it read again.
	s.cache["stats:probe"] = &loaded{done: true}
	s.cache["own:probe"] = &loaded{done: true}
	tap(t, tt, "Delete")
	settle(tt)
	if !tt.HasText(ask) {
		t.Fatalf("asked again with one more play, want %q: %q", ask, tt.Texts())
	}
	tap(t, tt, red)
	awaitCall(t, calls, "delete-history")
	settle(tt)
	if held(t, s) != 0 || !tt.HasText("Listening history deleted") {
		t.Errorf("confirmed, %d plays are left: %q", held(t, s), tt.Texts())
	}
	// The question is answered, and gone: nothing stands under the row.
	for _, gone := range []string{red, "A range of dates", "Cancel", "The listening history is empty."} {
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
	if !tt.HasText("The listening history is empty.") || tt.HasText("Delete 0 plays") || tt.HasText("A range of dates") || tt.HasText("Cancel") {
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
	red := "Delete " + plural(held(t, s), "play")
	s.b.(*fixture).statsErr = errors.New("disk I/O error")
	tap(t, tt, red)
	settle(tt)
	if !tt.HasText("Couldn't delete the history: disk I/O error") || !tt.HasText(red) {
		t.Errorf("after a failed delete: %q", tt.Texts())
	}
}

// On a narrow window the rows and the question stay inside the dialog.
func TestHistoryTabFitsANarrowWindow(t *testing.T) {
	s, tt, _, _ := historyPrefs(t, 420, 800)
	tap(t, tt, "Delete")
	settle(tt)
	for _, mark := range []string{"Export", "Delete " + plural(held(t, s), "play"), "Cancel", "All of it", "A range of dates"} {
		if r := place(t, tt, mark); r.X < 20 || r.X+r.W > 400 {
			t.Errorf("%q is at %+v, outside a dialog of 420", mark, r)
		}
	}
}

// aria.fm-wl67.24: a range of dates.

// rangePrefs is Preferences ▸ History over statsWeek's seven plays: two
// yesterday (one of twelve seconds), two the day before, one three days
// ago, one four days ago and one forty days ago.
func rangePrefs(t *testing.T, w int) (*Shell, *ui.Tester, chan string) {
	t.Helper()
	s, tt, calls := newTestShell(t, w, 800, false)
	s.b.(*fixture).stats.plays = statsWeek
	handled(s, tt, func() { s.preferencesOpen = true })
	settle(tt)
	tap(t, tt, "History")
	settle(tt)
	if n := held(t, s); n != 7 {
		t.Fatalf("the history holds %d plays, want statsWeek's 7", n)
	}
	return s, tt, calls
}

// chooseDays opens the calendar from the button named open and shows the
// period from one day to another.
func chooseDays(t *testing.T, tt *ui.Tester, open string, from, to int) {
	t.Helper()
	tap(t, tt, open)
	settle(tt)
	cal := &calendar{t: t, tt: tt, shown: monthOf(ago(0))}
	if _, ok := tt.Find(ago(to).Format("Mon, Jan 2") + ", chosen"); ok {
		// It opened on the period already chosen.
		cal.shown = monthOf(ago(to))
	}
	cal.pick(ago(from))
	cal.pick(ago(to))
	tap(t, tt, "Show")
	settle(tt)
}

// between counts the plays the log holds on the days from one to another.
func between(t *testing.T, s *Shell, from, to int) int {
	t.Helper()
	log, err := s.b.(*fixture).statsLog()
	if err != nil {
		t.Fatal(err)
	}
	n, err := log.CountRange(dayStart(ago(from)), dayEnd(ago(to)))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestDeleteARangeOfDates(t *testing.T) {
	s, tt, calls := rangePrefs(t, 1280)
	today := ago(0)
	tap(t, tt, "Delete")
	settle(tt)
	// All of it is asked at once, and the button says how many go.
	if !tt.HasText("Delete all 7 plays from the listening history?") || !tt.HasText("Delete 7 plays") || !tt.HasText("A range of dates") {
		t.Fatalf("Delete asked %q", tt.Texts())
	}
	// A range waits for its days: nothing can be deleted yet.
	tap(t, tt, "A range of dates")
	settle(tt)
	if !tt.HasText("Choose the first and the last day to delete.") || !tt.HasText("Choose dates") || tt.HasText("Delete 7 plays") ||
		shows(tt, "Delete all") || !tt.HasText("Cancel") {
		t.Fatalf("a range with no days asks %q", tt.Texts())
	}
	chooseDays(t, tt, "Choose dates", 3, 2)
	name := periodWords(ago(3), ago(2), today)
	ask := "Delete the 3 plays from " + dayWords(ago(3), today) + " to " + dayWords(ago(2), today) + " from the listening history?"
	if !tt.HasText(name) || !tt.HasText(ask) || !tt.HasText("Delete 3 plays") || tt.HasText("Choose dates") {
		t.Fatalf("with its days the range asks %q; want %q under %q", tt.Texts(), ask, name)
	}
	if !s.preferencesOpen {
		t.Fatal("choosing the days closed Preferences")
	}
	// Nothing has gone yet.
	if got := called(calls); slices.Contains(got, "delete-history-between") || slices.Contains(got, "delete-history") || held(t, s) != 7 {
		t.Fatalf("before it was confirmed: %d plays, calls %q", held(t, s), got)
	}
	s.cache["stats:probe"] = &loaded{done: true}
	s.cache["own:probe"] = &loaded{done: true}
	tap(t, tt, "Delete 3 plays")
	awaitCall(t, calls, "delete-history-between")
	settle(tt)
	// Both days went, whole, and the days either side of them stayed.
	if held(t, s) != 4 || between(t, s, 3, 2) != 0 || between(t, s, 1, 1) != 2 || between(t, s, 4, 4) != 1 {
		t.Errorf("after the delete: %d plays, %d in the range, %d the day after, %d the day before",
			held(t, s), between(t, s, 3, 2), between(t, s, 1, 1), between(t, s, 4, 4))
	}
	if !tt.HasText("Deleted 3 plays") || tt.HasText("Listening history deleted") {
		t.Errorf("nothing says three plays went: %q", tt.Texts())
	}
	for _, gone := range []string{"Delete 3 plays", "A range of dates", "Cancel", name} {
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
	// Asked again it starts over: all of it, of what is left.
	tap(t, tt, "Delete")
	settle(tt)
	if !tt.HasText("Delete all 4 plays from the listening history?") || !tt.HasText("Delete 4 plays") || tt.HasText(name) {
		t.Errorf("asked again: %q", tt.Texts())
	}
}

// What a range says of itself: a day alone, a range with nothing in it,
// and all of it again.
func TestADeleteRangeSaysWhatItHolds(t *testing.T) {
	s, tt, calls := rangePrefs(t, 1280)
	today := ago(0)
	tap(t, tt, "Delete")
	settle(tt)
	tap(t, tt, "A range of dates")
	settle(tt)
	// One day, and every play of it: the twelve seconds too, which Stats
	// does not count and the history holds.
	chooseDays(t, tt, "Choose dates", 1, 1)
	day := dayWords(ago(1), today)
	if ask := "Delete the 2 plays on " + day + " from the listening history?"; !tt.HasText(ask) || !tt.HasText("Delete 2 plays") || !tt.HasText(day) {
		t.Errorf("one day asks %q, want %q", tt.Texts(), ask)
	}
	// A range nothing was played in has nothing to delete.
	chooseDays(t, tt, day, 20, 10)
	quiet := "Nothing was played from " + dayWords(ago(20), today) + " to " + dayWords(ago(10), today) + "."
	if !tt.HasText(quiet) || tt.HasText("Delete 0 plays") || tt.HasText("Delete 2 plays") || !tt.HasText("Cancel") {
		t.Errorf("a quiet range asks %q, want %q and no button", tt.Texts(), quiet)
	}
	// All of it again asks of all of it.
	tap(t, tt, "All of it")
	settle(tt)
	if !tt.HasText("Delete all 7 plays from the listening history?") || !tt.HasText("Delete 7 plays") || tt.HasText(quiet) {
		t.Errorf("back on all of it: %q", tt.Texts())
	}
	// And the range is as it was left.
	tap(t, tt, "A range of dates")
	settle(tt)
	if !tt.HasText(quiet) {
		t.Errorf("back on the range: %q", tt.Texts())
	}
	// Cancel deletes nothing, and the next question starts over.
	called(calls)
	tap(t, tt, "Cancel")
	settle(tt)
	if got := called(calls); slices.Contains(got, "delete-history-between") || slices.Contains(got, "delete-history") || held(t, s) != 7 {
		t.Errorf("Cancel left %d plays, calls %q", held(t, s), got)
	}
	tap(t, tt, "Delete")
	settle(tt)
	if !tt.HasText("Delete all 7 plays from the listening history?") || tt.HasText(quiet) {
		t.Errorf("asked again after Cancel: %q", tt.Texts())
	}
}

// Escape with the calendar open closes the calendar and leaves Preferences
// and its question; a press outside the calendar does the same.
func TestTheDeleteCalendarClosesAlone(t *testing.T) {
	s, tt, _ := rangePrefs(t, 1280)
	tap(t, tt, "Delete")
	settle(tt)
	tap(t, tt, "A range of dates")
	settle(tt)
	for how, leave := range map[string]func(){
		"Escape":          func() { tt.Key(0, ui.KeyEscape) },
		"a press outside": func() { tt.ClickAt(ui.Point{X: 30, Y: 30}) },
	} {
		tap(t, tt, "Choose dates")
		settle(tt)
		if !tt.HasText("Choose the first day.") {
			t.Fatalf("no calendar: %q", tt.Texts())
		}
		leave()
		settle(tt)
		if tt.HasText("Choose the first day.") || !s.preferencesOpen || !tt.HasText("Choose the first and the last day to delete.") {
			t.Fatalf("after %s: the calendar up %v, Preferences open %v: %q", how, tt.HasText("Choose the first day."), s.preferencesOpen, tt.Texts())
		}
	}
	// The calendar stands inside the window, under its button.
	tap(t, tt, "Choose dates")
	settle(tt)
	at, panel := place(t, tt, "Choose dates"), place(t, tt, "Choose a date")
	if panel.X < 8 || panel.X+panel.W > 1280-8 || panel.Y+panel.H > 800-8 || panel.Y < 8 {
		t.Errorf("the calendar is at %+v, its button at %+v", panel, at)
	}
}

// A range that cannot be counted says so and offers nothing to press; one
// that cannot be deleted says so and stays asked.
func TestADeleteRangeThatFails(t *testing.T) {
	s, tt, _ := rangePrefs(t, 1280)
	tap(t, tt, "Delete")
	settle(tt)
	tap(t, tt, "A range of dates")
	settle(tt)
	chooseDays(t, tt, "Choose dates", 3, 2)
	s.b.(*fixture).statsErr = errors.New("disk I/O error")
	tap(t, tt, "Delete 3 plays")
	settle(tt)
	if !tt.HasText("Couldn't delete the history: disk I/O error") || !tt.HasText("Delete 3 plays") || held(t, s) != 7 {
		t.Errorf("after a failed delete, %d plays: %q", held(t, s), tt.Texts())
	}
	// Another range is counted afresh, and cannot be.
	chooseDays(t, tt, periodWords(ago(3), ago(2), ago(0)), 4, 1)
	if !tt.HasText("Couldn't read the listening history: disk I/O error") || tt.HasText("Delete 3 plays") || shows(tt, "Delete all") ||
		!tt.HasText("Cancel") {
		t.Errorf("a range that cannot be counted: %q", tt.Texts())
	}
}

// The question keeps to the dialog at every width, and once a range is
// asked for its line stays where it is as the days are chosen. Asking for
// one may move it, to make room for the dates below md (aria.fm-8vaj).
func TestTheDeleteRangeFits(t *testing.T) {
	for _, w := range []int{340, 420, 640, 1280} {
		s, tt, _ := rangePrefs(t, w)
		tap(t, tt, "Delete")
		settle(tt)
		tap(t, tt, "A range of dates")
		settle(tt)
		asked := place(t, tt, "Cancel")
		shot(t, tt, "prefs-history-range-"+strconv.Itoa(w))
		chooseDays(t, tt, "Choose dates", 3, 2)
		shot(t, tt, "prefs-history-range-chosen-"+strconv.Itoa(w))
		dialog := place(t, tt, "Preferences")
		_ = dialog
		for _, mark := range []string{"All of it", "A range of dates", periodWords(ago(3), ago(2), ago(0)), "Delete 3 plays", "Cancel"} {
			if r := place(t, tt, mark); r.X < 8 || r.X+r.W > float32(w)-8 {
				t.Errorf("at %d, %q is at %+v", w, mark, r)
			}
		}
		if got := place(t, tt, "Cancel"); got.Y != asked.Y {
			t.Errorf("at %d, Cancel moved from %v to %v as the range was chosen", w, asked.Y, got.Y)
		}
		// Nor when the question takes a second line, as a range
		// from another year's does, or a third, as that does in a
		// narrow window and on some dates at 640 (aria.fm-tk76).
		p := s.prefs()
		handled(s, tt, func() { p.deleteFrom, p.deleteTo = ago(400), ago(1) })
		settle(tt)
		ask := place(t, tt, "Delete the 7 plays from "+dayWords(ago(400), ago(0))+" to "+dayWords(ago(1), ago(0))+" from the listening history?")
		if got := place(t, tt, "Cancel"); got.Y != asked.Y || ask.H < 2*textXS.line {
			t.Errorf("at %d, Cancel moved from %v to %v under a question %v high", w, asked.Y, got.Y, ask.H)
		}
		// Nor when both days carry a year, the longest the dates
		// run: within a past year, and across two (aria.fm-8vaj).
		y := ago(0).Year()
		noon := func(y int, m time.Month, d int) time.Time { return dayNoon(time.Date(y, m, d, 0, 0, 0, 0, time.Local)) }
		for i, r := range [][2]time.Time{{noon(y-1, 11, 18), noon(y-1, 12, 22)}, {noon(y-2, 12, 18), noon(y-1, 1, 22)}} {
			handled(s, tt, func() { p.deleteFrom, p.deleteTo = r[0], r[1] })
			settle(tt)
			label := periodWords(r[0], r[1], ago(0))
			shot(t, tt, "prefs-history-range-years-"+strconv.Itoa(i)+"-"+strconv.Itoa(w))
			if d := place(t, tt, label); d.X+d.W > float32(w)-8 {
				t.Errorf("at %d, %q is at %+v", w, label, d)
			}
			if got := place(t, tt, "Cancel"); got.Y != asked.Y {
				t.Errorf("at %d, Cancel moved from %v to %v for %q", w, asked.Y, got.Y, label)
			}
		}
	}
}
