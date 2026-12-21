package window

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The Stats page's header is the Library's, and stays where it is while
// the page under it scrolls (aria.fm-wl67.21).

// statsShort opens Stats in a window too short for the page, without the
// sidebar, so "Stats" and "Library" name the pages' own titles.
func statsShort(t *testing.T, w, h int) (*Shell, *ui.Tester) {
	t.Helper()
	s, tt, _ := newTestShell(t, w, h, false)
	s.b.(*fixture).stats.plays = fixturePlays
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	return s, tt
}

// place is where a text or a labeled control stands.
func place(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(name)
	if !ok {
		t.Fatalf("no %q in %q", name, tt.Texts())
	}
	return r
}

func TestTheStatsHeaderStaysWhileThePageScrolls(t *testing.T) {
	tabs := []struct {
		tab string
		// held are the header's parts, and moves a part of what scrolls.
		held  []string
		moves string
	}{
		{"Overview", []string{"Overview", "Recents", "Recap", "4 weeks", "All time", "Plays", "Time"}, "MINUTES"},
		// The first day's sum: found below, as it depends on the hour.
		{"Recents", []string{"Overview", "Recents", "Recap", "Filter history"}, ""},
		{"Recap", []string{"Overview", "Recents", "Recap", "Week", "Year", "Earlier", "Later"}, "MINUTES"},
	}
	for _, w := range []int{1280, 420} {
		for _, tab := range tabs {
			_, tt := statsShort(t, w, 700)
			tap(t, tt, tab.tab)
			if tab.tab == "Recap" {
				// Recap opens on this week, which early on a Monday has no
				// plays and so nothing to scroll; the week before always has
				// the fixture's (aria.fm-ydq7: CI red at 07:31 UTC on a
				// Monday).
				tap(t, tt, "Earlier")
			}
			before := map[string]ui.Rect{}
			for _, name := range tab.held {
				before[name] = place(t, tt, name)
			}
			if tab.moves == "" {
				i := slices.IndexFunc(feed(t, tt), func(text string) bool { return strings.Contains(text, " PLAY") })
				tab.moves = feed(t, tt)[max(i, 0)]
			}
			was, shown := tt.Find(tab.moves)
			tt.Wheel(ui.Point{X: float32(w) / 2, Y: 500}, 0, 400, true, 0)
			arrive(tt)
			for _, name := range tab.held {
				if now := place(t, tt, name); now != before[name] {
					t.Errorf("%d wide, %s: %q went from %+v to %+v as the page scrolled", w, tab.tab, name, before[name], now)
				}
			}
			if now, still := tt.Find(tab.moves); still == shown && now == was {
				t.Errorf("%d wide, %s: the page did not scroll (%q is at %+v)", w, tab.tab, tab.moves, now)
			}
		}
	}
}

// The tabs stand where they stood whichever is in front, with a play
// button beside the title or without one.
func TestTheStatsTabsStayWhereTheyAre(t *testing.T) {
	for _, w := range []int{1280, 420} {
		_, tt := statsShort(t, w, 900)
		var first [3]ui.Rect
		for i, tab := range []string{"Overview", "Recents", "Recap"} {
			tap(t, tt, tab)
			for j, name := range []string{"Overview", "Recents", "Recap"} {
				r := place(t, tt, name)
				if i == 0 {
					first[j] = r
				} else if r != first[j] {
					t.Errorf("%d wide, on %s: the %s tab is at %+v, and was at %+v on Overview", w, tab, name, r, first[j])
				}
			}
		}
	}
}

func TestStatsAndTheLibraryShareAHeader(t *testing.T) {
	for _, w := range []int{1280, 420} {
		s, tt := statsShort(t, w, 900)
		tap(t, tt, "Recents")
		title, tab, filter := place(t, tt, "Stats"), place(t, tt, "Overview"), place(t, tt, "Filter history")
		jump := place(t, tt, "Jump to a date")
		poke(s, func() { s.nav.reset("library") })
		arrive(tt)
		libTitle, libTab, libFilter := place(t, tt, "Library"), place(t, tt, "Songs"), place(t, tt, "Filter library")
		// A wide window has the sidebar, whose items carry the same names.
		if w < bpXS && title != (ui.Rect{X: libTitle.X, Y: libTitle.Y, W: title.W, H: libTitle.H}) {
			t.Errorf("%d wide: the Stats title is at %+v and the Library's at %+v", w, title, libTitle)
		}
		if tab.H != libTab.H || tab.X != libTab.X {
			t.Errorf("%d wide: the first Stats tab is at %+v and the Library's at %+v", w, tab, libTab)
		}
		// The history's filter has the way to a date beside it
		// (aria.fm-wl67.18): the two end where the Library's filter ends.
		// Beside the tabs the filter is the Library's size; under them the
		// two share the Library's line, the filter from where the
		// Library's begins.
		// A filter's words end short of its field by the same room in
		// both; the button's are a line inside its pill, a gap from the
		// field.
		const line, gap = 1, 8
		room := jump.X - line - gap - (filter.X + filter.W)
		end, libEnd := jump.X+jump.W+line, libFilter.X+libFilter.W+room
		if filter.H != libFilter.H || room < 0 || end < libEnd-0.5 || end > libEnd+0.5 {
			t.Errorf("%d wide: the history filter is at %+v with the way to a date at %+v, and the Library's at %+v", w, filter, jump, libFilter)
		}
		if w >= bpSM && filter.W != libFilter.W || w < bpSM && filter.X != libFilter.X {
			t.Errorf("%d wide: the history filter is at %+v and the Library's at %+v", w, filter, libFilter)
		}
	}
}

// "/" goes to the filter, as it does in the Library, and Escape clears it
// without the wait typing has.
func TestSlashFiltersTheHistory(t *testing.T) {
	_, tt, _ := recentsShell(t, statsWeek)
	tt.Key(0, ui.KeySlash)
	settle(tt)
	tt.Type("holding abs")
	tt.Advance(searchDebounce)
	arrive(tt)
	if texts := feed(t, tt); !slices.Contains(texts, "Afterlife") || slices.Contains(texts, "Pale Moonlight") {
		t.Fatalf("after / and an artist's name the feed reads %q", texts)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if texts := feed(t, tt); !slices.Contains(texts, "Pale Moonlight") {
		t.Errorf("after Escape the feed still reads %q", texts)
	}
	if !tt.HasText("Stats") || !tt.HasText("Filter history") {
		t.Errorf("Escape left the page: %q", tt.Texts())
	}
}

// Changing the period or the order leaves the page where it was read to.
func TestChangingThePeriodLeavesThePageWhereItWas(t *testing.T) {
	_, tt := statsShort(t, 1280, 700)
	top := place(t, tt, "Top artists")
	tt.Wheel(ui.Point{X: 640, Y: 500}, 0, 120, true, 0)
	arrive(tt)
	read := place(t, tt, "Top artists")
	if read == top {
		t.Fatalf("the page did not scroll: Top artists is at %+v", read)
	}
	for _, choice := range []string{"6 months", "Time", "All time", "Plays"} {
		tap(t, tt, choice)
		if now := place(t, tt, "Top artists"); now != read {
			t.Errorf("after %s, Top artists went from %+v to %+v", choice, read, now)
		}
	}
}

// The pointer over a day of the day chart moves no day: not that one, and
// not the ones beside it (aria.fm-wl67.22).
func TestHoveringADayMovesNoDay(t *testing.T) {
	for _, period := range []string{"4 weeks", "6 months"} {
		_, tt, _ := statsShell(t, 1600, fixturePlays)
		tap(t, tt, period)
		var days []string
		for _, text := range tt.Texts() {
			if strings.HasSuffix(text, " min") && strings.Contains(text, ", ") && strings.Contains(text, " · ") && !slices.Contains(days, text) {
				days = append(days, text)
			}
		}
		// The four weeks are all there; of a month, the days so far.
		if len(days) < 28 && period == "4 weeks" || len(days) == 0 {
			t.Fatalf("%s: %d days in %q", period, len(days), tt.Texts())
		}
		before := map[string]ui.Rect{}
		for _, day := range days {
			before[day] = place(t, tt, day)
		}
		over := before[days[len(days)/2]]
		tt.MoveTo(ui.Point{X: over.X + over.W/2, Y: over.Y + over.H/2})
		settle(tt)
		for _, day := range days {
			if now := place(t, tt, day); now != before[day] {
				t.Errorf("%s: with the pointer on %q, %q went from %+v to %+v", period, days[len(days)/2], day, before[day], now)
			}
		}
	}
}

// What scrolls under the header stands in the header's own margins: a
// Recents day begins where the tabs do, in from them by a row's padding.
func TestTheFeedStandsUnderItsHeader(t *testing.T) {
	for _, w := range []int{1280, 420} {
		_, tt := statsShort(t, w, 900)
		tap(t, tt, "Recents")
		texts := feed(t, tt)
		i := slices.IndexFunc(texts, func(text string) bool { return strings.Contains(text, " PLAY") })
		if i < 1 {
			t.Fatalf("%d wide: no day in %q", w, texts)
		}
		tab, day := place(t, tt, "Overview"), place(t, tt, texts[i-1])
		if day.X != tab.X+8 {
			t.Errorf("%d wide: the first day begins at %v and the tabs at %v, want the day 8 in from them", w, day.X, tab.X)
		}
	}
}

// The filter is the Library's 208 beside the tabs. Under them it takes the
// page's width with the way to a date (aria.fm-wl67.18): the filter all of
// it that the button leaves.
func TestTheHistoryFilterFillsANarrowPage(t *testing.T) {
	for _, w := range []int{1280, 420} {
		_, tt := statsShort(t, w, 900)
		tap(t, tt, "Recents")
		field, tab := place(t, tt, "Filter history"), place(t, tt, "Overview")
		// The field's text stands inside its pill: the icon, the padding
		// and the key cap take the rest.
		switch {
		case w >= bpSM && field.W >= 208:
			t.Errorf("%d wide: the filter's text is %v across, in a pill of 208", w, field.W)
		case w < bpSM:
			jump := place(t, tt, "Jump to a date")
			// The button ends where the page does, and the filter's pill
			// a gap before the button.
			right := float32(w) - libraryPadX(float32(w)) - scrollGutter
			if end := jump.X + jump.W + 1; end < right-0.5 || end > right+0.5 || field.X+field.W < jump.X-60 {
				t.Errorf("%d wide: the filter ends at %v and the way to a date is at %+v; the page ends at %v", w, field.X+field.W, jump, right)
			}
		}
		if w < bpSM && field.Y < tab.Y+tab.H {
			t.Errorf("%d wide: the filter is at %+v, beside the tabs at %+v", w, field, tab)
		}
	}
}

// The tab in front has a ground behind its name, and the others none.
func TestTheTabInFrontHasAGround(t *testing.T) {
	_, tt := statsShort(t, 1280, 900)
	ground := func(tab string) color.RGBA {
		t.Helper()
		r := place(t, tt, tab)
		// Inside the pill's padding, left of its name.
		return tt.Image().RGBAAt(int(r.X)+4, int(r.Y+r.H/2))
	}
	for _, front := range []string{"Overview", "Recents", "Recap"} {
		tap(t, tt, front)
		// The pointer is on the tab it pressed, which does not change its
		// ground.
		lit := ground(front)
		for _, other := range []string{"Overview", "Recents", "Recap"} {
			if other != front && ground(other) == lit {
				t.Errorf("with %s in front, %s has the same ground (%v)", front, other, lit)
			}
		}
	}
}
