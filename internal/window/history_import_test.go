package window

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
)

// aria.fm-wl67.5: bringing a listening history in.

func streamsJSON(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Streaming_History_Audio_2020.json")
	text := `[{"ts":"2020-01-20T10:03:00Z","ms_played":60000,"master_metadata_track_name":"Old Song","master_metadata_album_artist_name":"Old Artist","master_metadata_album_album_name":"Old Album","spotify_track_uri":"test:track:a"}]`
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func choosing(t *testing.T, paths ...string) {
	t.Helper()
	prev := chooseImportFiles
	chooseImportFiles = func() ([]string, error) { return paths, nil }
	t.Cleanup(func() { chooseImportFiles = prev })
}

func noPlays(time.Time) []history.Play { return nil }

func dropOn(t *testing.T, tt *ui.Tester, text string, paths ...string) {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("no %q to drop on: %q", text, tt.Texts())
	}
	if !tt.DropFiles(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, paths...) {
		t.Fatalf("nothing under %q takes files", text)
	}
	arrive(tt)
}

func TestHistoryImportShots(t *testing.T) {
	choosing(t)
	for _, w := range []int{1600, 1100, 420} {
		shot(t, statsAt(t, w, noPlays), "stats-first-day-"+strconv.Itoa(w))
	}
	for _, w := range []int{1280, 420} {
		_, tt, _, _ := historyPrefs(t, w, 800)
		shot(t, tt, "prefs-history-import-"+strconv.Itoa(w))
	}
}

// Both places say how long the package that can be imported takes, and the
// empty page says that the quick one is not it.
func TestTheWaitIsThatOfTheExtendedHistory(t *testing.T) {
	choosing(t)
	tt := statsAt(t, 1600, noPlays)
	all := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{`Select "Extended streaming history"`, "up to 30 days", `"Account data" takes 5 days`, "only the past year"} {
		if !strings.Contains(all, want) {
			t.Errorf("the empty Stats page lacks %q: %q", want, all)
		}
		_, prefs, _, _ := historyPrefs(t, 1280, 800)
		if said := strings.Join(prefs.Texts(), "\n"); !strings.Contains(said, want) {
			t.Errorf("Preferences lacks %q: %q", want, said)
		}
	}
}

func TestAHistoryDroppedOnTheEmptyPageFillsIt(t *testing.T) {
	choosing(t)
	tt := statsAt(t, 1600, noPlays)
	dropOn(t, tt, "Drop your Spotify listening history here", streamsJSON(t))
	if !tt.HasText("Imported 1 play, back to Jan 2020") {
		t.Errorf("no word of the import: %q", tt.Texts())
	}
	if tt.HasText("Drop your Spotify listening history here") {
		t.Error("the page still reads as empty")
	}
}

func TestBothPlacesLinkToTheRequest(t *testing.T) {
	choosing(t)
	opened, prev := "", openLink
	openLink = func(u string) { opened = u }
	t.Cleanup(func() { openLink = prev })
	tt := statsAt(t, 1600, noPlays)
	tap(t, tt, "Request it from Spotify")
	if opened != historyRequestURL {
		t.Errorf("opened %q", opened)
	}
	opened = ""
	_, prefs, _, _ := historyPrefs(t, 1280, 800)
	tap(t, prefs, "Request")
	if opened != historyRequestURL {
		t.Errorf("Preferences opened %q", opened)
	}
}

func TestImportFromPreferences(t *testing.T) {
	path := streamsJSON(t)
	choosing(t, path)
	s, tt, calls, _ := historyPrefs(t, 1280, 800)
	n := held(t, s)
	s.cache["stats:probe"] = &loaded{done: true}
	called(calls)
	tap(t, tt, "Import")
	awaitCall(t, calls, "import-history:"+path)
	arrive(tt)
	if held(t, s) != n+1 || !tt.HasText("Imported 1 play, back to Jan 2020") {
		t.Errorf("%d plays, want %d: %q", held(t, s), n+1, tt.Texts())
	}
	if _, kept := s.cache["stats:probe"]; kept {
		t.Error("what Stats had read of the history was kept")
	}
	want := "Last import " + time.Now().Format("Jan 2, 2006") + " · 1 play back to Jan 2020. A newer download adds only what is missing."
	if !tt.HasText(want) {
		t.Errorf("no %q in %q", want, tt.Texts())
	}
	// The same file again, dropped this time.
	dropOn(t, tt, "Import from Spotify", path)
	if held(t, s) != n+1 || !tt.HasText("Nothing new: the history already has 1 play from it") {
		t.Errorf("again: %d plays, %q", held(t, s), tt.Texts())
	}
	// A file that is something else says so, and the button works again.
	other := filepath.Join(t.TempDir(), "other.json")
	if err := os.WriteFile(other, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	dropOn(t, tt, "Import from Spotify", other)
	if !tt.HasText("Couldn't import the history: no streaming history was found in it") || s.importing {
		t.Errorf("a wrong file, importing %v: %q", s.importing, tt.Texts())
	}
	// Backing out of the dialog asks nothing.
	choosing(t)
	called(calls)
	tap(t, tt, "Import")
	arrive(tt)
	if got := called(calls); len(got) != 0 || s.importing {
		t.Errorf("backing out: importing %v, calls %q", s.importing, got)
	}
}

func TestImportedWords(t *testing.T) {
	at := time.Date(2019, 11, 9, 12, 0, 0, 0, time.Local).UnixMilli()
	for want, res := range map[string]history.ImportResult{
		"Imported 64,512 plays, back to Nov 2019":                       {Read: 64_549, Added: 64_512, FirstMs: at},
		"Imported 3 plays":                                              {Read: 3, Added: 3},
		"Nothing new: the history already has 2 plays from it":          {Read: 2, FirstMs: at},
		"There were no plays in it to import":                           {},
		"Imported 1 play, back to Nov 2019. 2 entries couldn't be read": {Read: 1, Added: 1, FirstMs: at, Unread: 2},
	} {
		if got := importedWords(res); got != want {
			t.Errorf("%+v reads %q, want %q", res, got, want)
		}
	}
}
