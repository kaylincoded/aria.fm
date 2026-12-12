package history

import (
	"reflect"
	"testing"
	"time"
)

// aria.fm-wl67.7. statsFixture, newest first, on New York's clock:
//
//	10 Mar 10:00  one    50 s
//	10 Mar 09:10  two    20 s   (too short to count)
//	10 Mar 09:00  three  400 s
//	 8 Mar 23:59  three  400 s
//	 8 Mar 03:30  two    100 s
//	 8 Mar 01:30  one    200 s
//	 7 Mar 23:30  one    200 s
//	31 Dec 23:00  four   60 s

func tracksOf(plays []Play) []string {
	var out []string
	for _, p := range plays {
		out = append(out, p.TrackName)
	}
	return out
}

func TestRecentsPagesCarryTheirDaysTotals(t *testing.T) {
	s := statsFixture(t)
	first, err := s.Recents(Query{Limit: 3}, newYork)
	if err != nil {
		t.Fatal(err)
	}
	if got := tracksOf(first.Plays); !reflect.DeepEqual(got, []string{"one", "two", "three"}) || !first.More {
		t.Fatalf("first page %v (more %v)", got, first.More)
	}
	// The day's total leaves the twenty-second play out.
	if want := map[string]Stat{"2026-03-10": {2, 450_000}}; !reflect.DeepEqual(first.Days, want) {
		t.Errorf("first page's days %v, want %v", first.Days, want)
	}
	second, err := s.Recents(Query{Limit: 3, After: first.Next}, newYork)
	if err != nil {
		t.Fatal(err)
	}
	if got := tracksOf(second.Plays); !reflect.DeepEqual(got, []string{"three", "two", "one"}) || !second.More {
		t.Fatalf("second page %v (more %v)", got, second.More)
	}
	if want := map[string]Stat{"2026-03-08": {3, 700_000}}; !reflect.DeepEqual(second.Days, want) {
		t.Errorf("second page's days %v, want %v", second.Days, want)
	}
}

// A day cut by the page's end still reads its whole total, and a day with
// no play on the page is not listed.
func TestRecentsDaysAreWholeDays(t *testing.T) {
	s := statsFixture(t)
	page, err := s.Recents(Query{Limit: 5}, newYork)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Stat{"2026-03-10": {2, 450_000}, "2026-03-08": {3, 700_000}}
	if len(page.Plays) != 5 || !reflect.DeepEqual(page.Days, want) {
		t.Errorf("%d plays, days %v, want %v", len(page.Plays), page.Days, want)
	}
	// A search narrows the plays, not what their days came to.
	page, err = s.Recents(Query{Text: "two"}, newYork)
	if err != nil {
		t.Fatal(err)
	}
	if got := tracksOf(page.Plays); !reflect.DeepEqual(got, []string{"two", "two"}) || page.More || !reflect.DeepEqual(page.Days, want) {
		t.Errorf("search: %v (more %v), days %v, want %v", got, page.More, page.Days, want)
	}
}

func TestRecentsDaysAreTheListenersDays(t *testing.T) {
	s := statsFixture(t)
	// On UTC's calendar New York's evenings fall on the next day.
	page, err := s.Recents(Query{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Stat{
		"2026-03-10": {2, 450_000},
		"2026-03-09": {1, 400_000},
		"2026-03-08": {3, 500_000},
		"2026-01-01": {1, 60_000},
	}
	if len(page.Plays) != 8 || page.More || !reflect.DeepEqual(page.Days, want) {
		t.Errorf("%d plays (more %v), days %v, want %v", len(page.Plays), page.More, page.Days, want)
	}
	// A range is the feed's too: Sunday the 8th alone, in New York.
	sunday := Filter{FromMs: ny(2026, 3, 8, 0, 0), ToMs: ny(2026, 3, 9, 0, 0)}
	page, err = s.Recents(Query{Filter: sunday}, newYork)
	if err != nil {
		t.Fatal(err)
	}
	if got := tracksOf(page.Plays); !reflect.DeepEqual(got, []string{"three", "two", "one"}) ||
		!reflect.DeepEqual(page.Days, map[string]Stat{"2026-03-08": {3, 700_000}}) {
		t.Errorf("sunday: %v, days %v", got, page.Days)
	}
}

func TestRecentsOfAnEmptyLog(t *testing.T) {
	page, err := open(t).Recents(Query{}, time.UTC)
	if err != nil || len(page.Plays) != 0 || page.More || page.Days != nil {
		t.Errorf("%+v err=%v", page, err)
	}
}

func TestDeleteRemovesOnePlayAndItsCredits(t *testing.T) {
	s := statsFixture(t)
	page, err := s.Recents(Query{Limit: 4}, newYork)
	if err != nil {
		t.Fatal(err)
	}
	gone := page.Plays[3] // "three", late on Sunday the 8th
	if ok, err := s.Delete(gone.ID); err != nil || !ok {
		t.Fatalf("delete: %v, %v", ok, err)
	}
	if n, _ := s.Count(); n != 7 {
		t.Errorf("%d plays left, want 7", n)
	}
	after, err := s.Recents(Query{}, newYork)
	if err != nil {
		t.Fatal(err)
	}
	if got := tracksOf(after.Plays); !reflect.DeepEqual(got, []string{"one", "two", "three", "two", "one", "one", "four"}) {
		t.Errorf("after the delete: %v", got)
	}
	if got := after.Days["2026-03-08"]; got != (Stat{2, 300_000}) {
		t.Errorf("Sunday now reads %+v, want 2 plays, 300 s", got)
	}
	var credits int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM play_artists WHERE play_id = ?`, gone.ID).Scan(&credits); err != nil || credits != 0 {
		t.Errorf("%d credits of the deleted play left, err=%v", credits, err)
	}
	// Once gone it is not there to delete, and neither is a play that never was.
	for _, id := range []int64{gone.ID, 9999} {
		if ok, err := s.Delete(id); err != nil || ok {
			t.Errorf("delete %d again: %v, %v", id, ok, err)
		}
	}
	if n, _ := s.Count(); n != 7 {
		t.Errorf("%d plays after deleting nothing", n)
	}
}
