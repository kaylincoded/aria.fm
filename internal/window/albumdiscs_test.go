package window

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// An album page's additions (aria.fm-0hrx.16): the headings of an album of
// several discs, "More by" under its tracks, and the line over its name on
// the days its release date has something to say.

// albumShell is a shell on an album's page, tall enough for all of it.
// before runs on the fixture ahead of the page's first read.
func albumShell(t *testing.T, id string, before func(f *fixture)) (*Shell, *ui.Tester) {
	t.Helper()
	s, tt, _ := newTestShell(t, 1280, 1500, false)
	if before != nil {
		before(s.b.(*fixture))
	}
	s.navigate(route{kind: "album", id: id})
	retouch(s)
	arrive(tt)
	settleMotion(tt)
	return s, tt
}

func TestDiscHeads(t *testing.T) {
	on := func(discs ...int) []types.Track {
		out := make([]types.Track, len(discs))
		for i, d := range discs {
			out[i].DiscNumber = d
		}
		return out
	}
	for _, c := range []struct {
		name   string
		tracks []types.Track
		want   []int
	}{
		{"one disc has no headings", on(1, 1, 1), nil},
		{"no track says its disc", on(0, 0), nil},
		{"two discs", on(1, 1, 2, 2, 2), []int{1, 0, 2, 0, 0}},
		{"three discs, one track on the second", on(1, 2, 3, 3), []int{1, 2, 3, 0}},
		// An album cached before discs were kept, its later pages read
		// since: the tracks that say nothing begin nothing.
		{"the first page says nothing", on(0, 0, 2, 2), []int{0, 0, 2, 0}},
		{"no album", nil, nil},
	} {
		if got := discHeads(c.tracks); !slices.Equal(got, c.want) {
			t.Errorf("%s: discHeads = %v, want %v", c.name, got, c.want)
		}
	}
}

// rowNumbers are the track numbers the page draws, in order.
func rowNumbers(tt *ui.Tester) []string {
	var out []string
	texts := tt.Texts()
	for i, text := range texts {
		if strings.Trim(text, "0123456789") == "" && text != "" && i > 0 && i+1 < len(texts) && texts[i-1] == texts[i+1] {
			out = append(out, text)
		}
	}
	return out
}

// An album of two discs says where each begins, over the first track of
// each, and its numbers start again. al-1's last four tracks come with the
// second fetch, which numbers them as the first did.
func TestATwoDiscAlbumSaysWhereEachDiscBegins(t *testing.T) {
	_, tt := albumShell(t, "al-1", func(f *fixture) { f.albumDiscs = map[string]int{"al-1": 7} })
	if got := after(t, tt, "DISC 1", 2); got[0] != "Crawl Back To My Coffin" || got[1] != "1" {
		t.Errorf("after DISC 1 come %q, want the album's first track", got)
	}
	if got := after(t, tt, "DISC 2", 2); got[0] != "Deep Cut 8" || got[1] != "1" {
		t.Errorf("after DISC 2 come %q, want the eighth track, numbered 1", got)
	}
	want := []string{"1", "2", "3", "4", "5", "6", "7", "1", "2", "3", "4", "5", "6", "7"}
	if got := rowNumbers(tt); !slices.Equal(got, want) {
		t.Errorf("the rows are numbered %q, want %q", got, want)
	}
	// The heading is inside the panel, over its row and at the rows' inset.
	// A track's name finds its option of the list (aria.fm-q8sq), the
	// list's row, which holds a disc's heading over the track: so the
	// heading is under the seventh's option and at the top of the
	// eighth's, where it was between the two tracks' own rows.
	head, row := place(t, tt, "DISC 2"), place(t, tt, "Deep Cut 8")
	last := place(t, tt, "Deep Cut 7")
	if head.Y < last.Y+last.H || head.Y < row.Y || head.Y+head.H > row.Y+row.H/2 {
		t.Errorf("DISC 2 at %+v is not between the seventh track at %+v and the eighth at %+v", head, last, row)
	}
	shot(t, tt, "album-discs")
}

func TestAOneDiscAlbumHasNoDiscHeading(t *testing.T) {
	_, tt := albumShell(t, "al-1", nil)
	if tt.HasText("DISC") {
		t.Errorf("an album of one disc shows a disc heading: %q", tt.Texts())
	}
	want := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14"}
	if got := rowNumbers(tt); !slices.Equal(got, want) {
		t.Errorf("the rows are numbered %q, want %q", got, want)
	}
}

func TestMoreBy(t *testing.T) {
	al := func(id, name, kind string) types.Album { return types.Album{ID: id, Name: name, AlbumType: kind} }
	this := al("a", "This One", "album")
	ids := func(as []types.Album) string {
		var out []string
		for _, a := range as {
			out = append(out, a.ID)
		}
		return strings.Join(out, " ")
	}
	for _, c := range []struct {
		name string
		all  []types.Album
		cols int
		want string
		more bool
	}{
		{"the other albums, in the order they came", []types.Album{al("c", "C", "album"), this, al("b", "B", "album")}, 5, "c b", false},
		{"one row, and more behind it", []types.Album{al("b", "B", "album"), al("c", "C", "album"), al("d", "D", "album")}, 2, "b c", true},
		{"singles are behind Show all, not in the row", []types.Album{al("b", "B", "album"), al("s", "S", "single")}, 5, "b", true},
		{"no other album: the other releases", []types.Album{this, al("s", "S", "single"), al("k", "K", "compilation")}, 5, "s k", false},
		{"the same album under another id is not another", []types.Album{al("a-eu", "this one", "album"), al("b", "B", "album")}, 5, "b", false},
		{"nothing else", []types.Album{this}, 5, "", false},
		{"nothing at all", nil, 5, "", false},
	} {
		shown, more := moreBy(c.all, &this, c.cols)
		if ids(shown) != c.want || more != c.more {
			t.Errorf("%s: moreBy = %q, more %v; want %q, more %v", c.name, ids(shown), more, c.want, c.more)
		}
	}
}

// "More by" stands under the album's closed panel: the artist's other
// albums, newest first, as the artist page's cards. "Show all" opens the
// artist's page, and a card its album.
func TestMoreByTheAlbumsArtist(t *testing.T) {
	s, tt := albumShell(t, "al-0", nil)
	// One "Show all": 1.0's tester lists a label only where it says more
	// than the texts inside it, where v0.11's listed the pill's label and
	// its text both (aria.fm-gt8g).
	want := []string{"Show all", "Play Dark Sun", "Dark Sun", "2024",
		"Play Creature In The Black Night", "Creature In The Black Night", "2022"}
	if got := after(t, tt, "More by Dayseeker", len(want)); !slices.Equal(got, want) {
		t.Errorf("after the heading come %q, want %q", got, want)
	}
	// The last track's slice closes the panel: its 8 of padding and its
	// edge are under the row, then the 40 above the heading. The track's
	// name finds its option of the list (aria.fm-q8sq), the whole slice,
	// padding and edge included, where it found the row inside it: so
	// the 40 is what stands between the option and the heading.
	last, head := place(t, tt, "Deep Cut 11"), place(t, tt, "More by Dayseeker")
	if gap := head.Y - (last.Y + last.H); gap < 40 {
		t.Errorf("the heading is %v under the last track; the panel did not close over it", gap)
	}
	shot(t, tt, "album-more-by")

	tap(t, tt, "Show all")
	if r := s.nav.current(); r.kind != "artist" || r.id != fixtureArtistID {
		t.Fatalf("Show all went to %+v, want the artist's page", r)
	}
	s.nav.back()
	retouch(s)
	arrive(tt)
	tap(t, tt, "Dark Sun")
	if r := s.nav.current(); r.kind != "album" || r.id != "al-2" {
		t.Errorf("the card went to %+v, want its album", r)
	}
}

// An artist with nothing else has no shelf, and no heading over nothing.
func TestNoMoreByWithNothingElse(t *testing.T) {
	all := fixtureDiscography
	fixtureDiscography = all[:1]
	t.Cleanup(func() { fixtureDiscography = all })
	_, tt := albumShell(t, "al-0", nil)
	if tt.HasText("More by") || tt.HasText("Show all") {
		t.Errorf("an artist with no other release has a shelf: %q", tt.Texts())
	}
	place(t, tt, "Deep Cut 11")
}

func TestReleaseNote(t *testing.T) {
	// One instant, three calendars: noon UTC on December 11 is already
	// the 12th on Kiritimati and still the 11th in Pago Pago an hour
	// before; an hour after midnight UTC it is the 10th there.
	utc := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	kiritimati := utc.In(time.FixedZone("+14", 14*3600))
	pagoPago := time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC).In(time.FixedZone("-11", -11*3600))
	for _, c := range []struct {
		date, stated string
		now          time.Time
		want         string
	}{
		{"2022-12-11", "day", utc, "4 years ago today"},
		{"2025-12-11", "day", utc, "1 year ago today"},
		{"2022-12-11", "", utc, "4 years ago today"}, // unstated, and three parts
		{"2022-12-12", "day", utc, ""},
		{"2022-12-12", "day", kiritimati, "4 years ago today"},
		{"2022-12-11", "day", kiritimati, ""},
		{"2022-12-10", "day", pagoPago, "4 years ago today"},
		{"2022-12-11", "day", pagoPago, ""},
		{"2026-12-11", "day", utc, "Released this week"},
		{"2026-12-05", "day", utc, "Released this week"},
		{"2026-12-04", "day", utc, ""},
		{"2026-12-12", "day", utc, ""}, // out tomorrow, here
		{"2026-12-12", "day", kiritimati, "Released this week"},
		{"2026-12-10", "day", pagoPago, "Released this week"},
		{"2026-12-11", "day", pagoPago, ""},
		// Only a date given to the day has a day to speak of.
		{"2022-12", "month", utc, ""},
		{"2022", "year", utc, ""},
		{"2022-12-11", "month", utc, ""},
		{"2022-12-11", "year", utc, ""},
		{"2026-12", "month", utc, ""},
		{"", "day", utc, ""},
		{"nope-12-11", "day", utc, ""},
		{"2022-12-11-01", "day", utc, ""},
		{"2022-02-30", "day", time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC), ""},
		// January 1 is where a release known only by its year is filed.
		{"1981-01-01", "day", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC), ""},
		{"2025-12-31", "day", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC), "Released this week"},
		{"2026-01-01", "day", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC), "Released this week"},
		// A leap day has its birthday on leap days.
		{"2024-02-29", "day", time.Date(2028, 2, 29, 12, 0, 0, 0, time.UTC), "4 years ago today"},
		{"2024-02-29", "day", time.Date(2027, 2, 28, 12, 0, 0, 0, time.UTC), ""},
		{"2024-02-29", "day", time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC), ""},
	} {
		if got := releaseNote(c.date, c.stated, c.now); got != c.want {
			t.Errorf("releaseNote(%q, %q, %s) = %q, want %q", c.date, c.stated, c.now.Format("2006-01-02 15:04 -07"), got, c.want)
		}
	}
}

// The line over an album's name says so on the day: the page reads the
// window's own clock, in its own zone, so the dates here are counted from
// today as that zone has it.
func TestTheLineOverAnAlbumsName(t *testing.T) {
	today := time.Now()
	day := func(years, days int) string { return today.AddDate(-years, 0, -days).Format("2006-01-02") }
	birthday := "ALBUM · 4 YEARS AGO TODAY"
	if _, m, d := today.Date(); (m == time.January && d == 1) || today.AddDate(-4, 0, 0).Day() != today.Day() {
		// January 1 has no birthday, and February 29 had none four years
		// before a year that is not a leap year.
		birthday = "ALBUM"
	}
	for _, c := range []struct {
		name, released, want string
	}{
		{"its birthday", day(4, 0), birthday},
		{"out two days ago", day(0, 2), "ALBUM · RELEASED THIS WEEK"},
		{"out today", day(0, 0), "ALBUM · RELEASED THIS WEEK"},
		{"out eight days ago", day(0, 8), "ALBUM"},
	} {
		_, tt := albumShell(t, "al-0", func(f *fixture) { f.albumReleased = map[string]string{"al-0": c.released} })
		// After the list's name, which a screen reader reads before its
		// rows (aria.fm-q8sq): the header is its first row.
		if got := after(t, tt, albumListLabel, 1); got[0] != c.want {
			t.Errorf("%s (%s): the line over the name is %q, want %q", c.name, c.released, got[0], c.want)
		}
		if c.name == "its birthday" {
			shot(t, tt, "album-birthday")
		}
	}
	// al-1's date is given to the month and al-2's to the year, whatever
	// the day: neither has a day to speak of.
	for _, id := range []string{"al-1", "al-2"} {
		_, tt := albumShell(t, id, nil)
		if tt.HasText("AGO TODAY") || tt.HasText("THIS WEEK") {
			t.Errorf("%s, dated without a day, says %q", id, tt.Texts())
		}
	}
}
