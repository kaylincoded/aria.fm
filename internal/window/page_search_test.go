package window

import (
	"fmt"
	"image"
	"testing"
	"time"

	"aria.fm/internal/theme"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// typeSearch types q into the focused field and waits out the debounce, as
// a listener does: the field has the focus from AutoFocus.
func typeSearch(tt *ui.Tester, q string, debounce time.Duration) {
	tt.Type(q)
	settle(tt)
	tt.Advance(debounce + 20*time.Millisecond)
	settle(tt)
}

func openSearch(t *testing.T, w, h int) (*Shell, *ui.Tester, chan string) {
	t.Helper()
	s, tt, calls := newTestShell(t, w, h, false)
	asHandler(s, func() { s.nav.reset("search") })
	settle(tt)
	return s, tt, calls
}

// Before a query the page is the empty state; two characters start a search
// and the Tracks tab shows what came back.
func TestSearchEmptyThenResults(t *testing.T) {
	s, tt, calls := openSearch(t, 1280, 800)
	for _, want := range []string{"Search", "Search Spotify", "Find tracks, albums, artists, or playlists. Results update as you type."} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	typeSearch(tt, "night", searchDebounce)
	if got := next(t, calls); got != "search" {
		t.Errorf("the page asked for %q, not a search", got)
	}
	shot(t, tt, "search-1280")
	for _, want := range []string{"Night Terror", "Nightjar", "VOWWS"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	if p := pageState(s, route{kind: "search"}, func() *searchState { return nil }); p.sent != "night" {
		t.Errorf("sent %q", p.sent)
	}
}

// One character asks nothing of the backend, and the debounce holds the
// request back until the typing stops.
func TestSearchDebounces(t *testing.T) {
	s, tt, _ := openSearch(t, 1280, 800)
	tt.Type("n")
	settle(tt)
	tt.Advance(time.Second)
	settle(tt)
	p := pageState(s, route{kind: "search"}, func() *searchState { return nil })
	if p.sent != "" {
		t.Errorf("one character searched for %q", p.sent)
	}
	tt.Type("ight")
	settle(tt)
	tt.Advance(searchDebounce / 2)
	settle(tt)
	if p.sent != "" {
		t.Errorf("searched %q before the debounce elapsed", p.sent)
	}
	tt.Advance(searchDebounce)
	settle(tt)
	if p.sent != "night" {
		t.Errorf("after the debounce, sent %q", p.sent)
	}
}

// The tabs switch between the four kinds; each grid shows its own cards.
func TestSearchTabs(t *testing.T) {
	_, tt, _ := openSearch(t, 1280, 800)
	typeSearch(tt, "night", searchDebounce)
	for _, tab := range []struct{ label, want string }{
		{"ARTISTS", "Night Verses"},
		{"ALBUMS", "Nightjar"},
		{"PLAYLISTS", "Night Shift"},
	} {
		if err := tt.Click(tab.label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if !tt.HasText(tab.want) {
			t.Errorf("%s tab lacks %q: %q", tab.label, tab.want, tt.Texts())
		}
	}
	shot(t, tt, "search-playlists-1280")
	// The albums grid names the artist and the release year.
	if err := tt.Click("ALBUMS"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("VOWWS · 2020") {
		t.Errorf("album card lacks its artist and year: %q", tt.Texts())
	}
}

// Clicking a result card navigates; a right-click opens the kind's menu.
func TestSearchCardNavigatesAndMenus(t *testing.T) {
	s, tt, _ := openSearch(t, 1280, 800)
	typeSearch(tt, "night", searchDebounce)
	if err := tt.Click("ARTISTS"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.RightClick("Night Verses"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, want := range []string{"Follow", "Start radio", "Copy link to artist"} {
		if !tt.HasText(want) {
			t.Errorf("artist menu lacks %q: %q", want, tt.Texts())
		}
	}
	asHandler(s, func() { s.closeMenu() })
	settle(tt)
	if err := tt.Click("Night Verses"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if r := s.nav.current(); r.kind != "artist" || r.id != "ar-nightverses" {
		t.Fatalf("the card went to %+v", r)
	}
}

// A query with no results says so: All for every kind, with no other tab
// to send anyone to, and a kind's tab naming the kind.
func TestSearchNoResults(t *testing.T) {
	_, tt, _ := openSearch(t, 1280, 800)
	typeSearch(tt, "zzz", searchDebounce)
	if !shows(tt, "No results for “zzz”") || !shows(tt, "Try a different spelling.") {
		t.Errorf("empty search: %q", tt.Texts())
	}
	if shows(tt, "Top result") || shows(tt, "Tracks") && tt.HasText("Show all") {
		t.Errorf("an empty search drew parts of All: %q", tt.Texts())
	}
	shot(t, tt, "search-empty-1280")
	for _, tab := range [][2]string{{"TRACKS", "tracks"}, {"ALBUMS", "albums"}, {"ARTISTS", "artists"}, {"PLAYLISTS", "playlists"}} {
		if err := tt.Click(tab[0]); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if !shows(tt, "No "+tab[1]+" for “zzz”") ||
			!shows(tt, "Try a different spelling, or switch tabs to look in another category.") {
			t.Errorf("%s with nothing: %q", tab[0], tt.Texts())
		}
	}
}

// The clear × empties the field and the results go with it.
func TestSearchClear(t *testing.T) {
	_, tt, _ := openSearch(t, 1280, 800)
	typeSearch(tt, "night", searchDebounce)
	if err := tt.Click("Clear search"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("Night Terror") || !tt.HasText("Search Spotify") {
		t.Errorf("after clearing: %q", tt.Texts())
	}
}

// TestSearchScreenshots writes the page at the widths the grid changes at.
func TestSearchScreenshots(t *testing.T) {
	for _, sz := range [][2]int{{1600, 900}, {1100, 760}, {800, 700}, {622, 685}, {420, 760}} {
		_, tt, _ := openSearch(t, sz[0], sz[1])
		typeSearch(tt, "night", searchDebounce)
		if err := tt.Click("ALBUMS"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		shot(t, tt, fmt.Sprintf("search-albums-%dx%d", sz[0], sz[1]))
	}
}

// The Library filter's escape hatch and the palette's exit row are one
// seam: the query is carried over and the Search page opens on it.
func TestSearchCatalogSeam(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	// A query the shelves don't match is where the fork shows.
	typeFilter(t, tt, "eden")
	if err := tt.Click("Search the catalog instead"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if r := s.nav.current(); r.kind != "search" {
		t.Fatalf("the escape hatch went to %+v", r)
	}
	tt.Advance(searchDebounce + 20*time.Millisecond)
	settle(tt)
	if !tt.HasText("The Summoning") {
		t.Errorf("the Search page didn't take the query: %q", tt.Texts())
	}
}

// The results grid packs as many cards to a row as fit at cardMin or wider
// (aria.fm-0hrx.34): five across at 1600, two below xs.
func TestSearchGridColumns(t *testing.T) {
	cardY := func(tt *ui.Tester, title string) float32 {
		t.Helper()
		r, ok := tt.Find(title)
		if !ok {
			t.Fatalf("no card %q among %q", title, tt.Texts())
		}
		return r.Y
	}
	// Five albums answer "night", and 1600 makes five columns: one row.
	_, tt, _ := openSearch(t, 1600, 900)
	typeSearch(tt, "night", searchDebounce)
	if err := tt.Click("ALBUMS"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	first, fifth := cardY(tt, "Nightjar"), cardY(tt, "Last Night On Earth")
	if first != fifth {
		t.Errorf("at 1600 the fifth card is at %v, not beside the first at %v", fifth, first)
	}
	// Below xs the grid is two across, so the third card is a row down.
	_, tt, _ = openSearch(t, 420, 760)
	typeSearch(tt, "night", searchDebounce)
	if err := tt.Click("ALBUMS"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if top, wrapped := cardY(tt, "Nightjar"), cardY(tt, "The Night Pilot"); wrapped <= top {
		t.Errorf("at 420 the third card is at %v, not under the first at %v", wrapped, top)
	}
}

// The Search field takes the focus on every return to the page, a return
// from a detail page included: SearchPage.tsx:69-75 focuses on each edge of
// `visible`, which is nav.current.kind === "search" (aria.fm-i24e.19.49).
func TestSearchRefocusesOnReturn(t *testing.T) {
	s, tt, _ := openSearch(t, 1280, 800)
	p := pageState(s, route{kind: "search"}, func() *searchState { return nil })
	if !p.focused {
		t.Fatal("the field isn't focused on arrival")
	}
	typeSearch(tt, "night", searchDebounce)
	asHandler(s, func() { s.navigate(route{kind: "album", id: "al-1"}) })
	settle(tt)
	asHandler(s, func() { s.nav.back() })
	settle(tt)
	tt.Frame()
	if !p.focused {
		t.Fatal("returning to Search from a detail page leaves the field unfocused; the 0.8.x app refocuses it on every return")
	}
	// Type-ready: the keys go to the field, after what it held.
	tt.Type("s")
	settle(tt)
	if p.query != "nights" {
		t.Errorf("typing after the return gave %q", p.query)
	}
}

// The first-load skeleton holds from the first request until the first
// results: SearchPage.tsx sets `loading` when a request goes out and only
// the current request's answer clears it, so a keystroke under a request
// that is still out leaves it set through that keystroke's debounce
// (:83-111; aria.fm-i24e.19.49).
func TestSearchSkeletonHoldsWhileTyping(t *testing.T) {
	s, tt, b := newHeldSearchShell(t, 1280, 800)
	asHandler(s, func() { s.nav.reset("search") })
	settle(tt)
	release := b.hold("ni")
	defer release()
	// The skeleton's placeholder bars are the secondary color; count them in
	// the results area, clear of the field and the tabs, and of All's round
	// pictures (the top result's at the left, the first artist's below),
	// which stand on that color.
	bars := func() int {
		img := tt.Image()
		sc := float32(img.Bounds().Dx()) / 1280
		area := image.Rect(int(380*sc), int(260*sc), int(700*sc), int(500*sc))
		return countColor(img, area, s.k.Secondary)
	}
	empty := bars()
	// Before any request the debounce shows no skeleton: the 0.8.x app sets the
	// flag inside the timer.
	tt.Type("ni")
	tt.Frame()
	if n := bars(); n > empty {
		t.Errorf("a skeleton (%d pixels) inside the first debounce, before anything was asked", n)
	}
	tt.Advance(searchDebounce + 20*time.Millisecond)
	tt.Frame()
	tt.Frame()
	shot(t, tt, "search-skeleton-first-request-out")
	loading := bars()
	if loading <= empty {
		t.Fatalf("no skeleton with the first request out (%d pixels, %d before any query)", loading, empty)
	}
	// One more letter while "ni" is still out.
	tt.Type("g")
	tt.Frame()
	tt.Frame()
	shot(t, tt, "search-skeleton-next-keystroke")
	if typing := bars(); typing <= empty {
		t.Errorf("the skeleton dropped out for the next keystroke's debounce while the first request is still out (%d pixels, %d with the request out)", typing, loading)
	}
	// "nig" lands: results replace the skeleton, though "ni" never answered.
	tt.Advance(searchDebounce + 20*time.Millisecond)
	settle(tt)
	if !tt.HasText("Night Terror") || bars() > empty {
		t.Errorf("after the second query's results: skeleton pixels %d, texts %q", bars(), tt.Texts())
	}
	// Under two characters nothing is loading.
	p := pageState(s, route{kind: "search"}, func() *searchState { return nil })
	asHandler(s, func() { p.query = "n" })
	settle(tt)
	if p.loading || bars() > empty {
		t.Errorf("one character: loading %v, skeleton pixels %d", p.loading, bars())
	}
}

// searchFieldBorder is the color of the Search field's top border at the
// window's middle: the first pixel down from the title that isn't the
// page's background.
func searchFieldBorder(t *testing.T, s *Shell, tt *ui.Tester) style.Color {
	t.Helper()
	img := tt.Image()
	sc := float32(img.Bounds().Dx()) / 1280
	bg := s.k.Background
	for y := int(100 * sc); y < int(125*sc); y++ {
		if px := img.RGBAAt(int(700*sc), y); px.R != bg.R || px.G != bg.G || px.B != bg.B {
			return style.RGB(px.R, px.G, px.B)
		}
	}
	t.Fatal("no field border between y 100 and 125")
	return style.Color{}
}

// Focused, the Search field's border lightens to muted-foreground at 40%:
// "border border-border … focus:border-muted-foreground/40"
// (SearchPage.tsx:133), as the Library filter's does (aria.fm-i24e.19.49).
func TestSearchFieldBorderLightensWhenFocused(t *testing.T) {
	s, tt, _ := openSearch(t, 1280, 800)
	p := pageState(s, route{kind: "search"}, func() *searchState { return nil })
	if !p.focused {
		t.Fatal("the field isn't focused on arrival")
	}
	settle(tt)
	shot(t, tt, "search-field-focused")
	focused := searchFieldBorder(t, s, tt)
	// A tab takes the focus away.
	if err := tt.Click("ALBUMS"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if p.focused {
		t.Fatal("clicking a tab left the focus in the field")
	}
	shot(t, tt, "search-field-blurred")
	blurred := searchFieldBorder(t, s, tt)
	if blurred != s.k.Border {
		t.Errorf("unfocused, the border is %v, not the border token %v", blurred, s.k.Border)
	}
	// muted-foreground at 40% over the field's own bg-card, which a CSS
	// border is painted on: #464646 in the 0.8.x app's default theme.
	mix := func(fg, bg uint8) int { return int(float32(bg) + (float32(fg)-float32(bg))*0.4 + 0.5) }
	near := func(got uint8, want int) bool { return int(got)-want <= 2 && want-int(got) <= 2 }
	fg, bg := s.k.MutedForeground, s.k.Card
	if !near(focused.R, mix(fg.R, bg.R)) || !near(focused.G, mix(fg.G, bg.G)) || !near(focused.B, mix(fg.B, bg.B)) {
		t.Errorf("focused, the border is %v; muted-foreground at 40%% over the card is about {%d %d %d} (unfocused it is %v)",
			focused, mix(fg.R, bg.R), mix(fg.G, bg.G), mix(fg.B, bg.B), blurred)
	}
}

// The two-character floor counts as the 0.8.x app's does: `.length`, UTF-16 code
// units (SearchPage.tsx:84, CommandPalette.tsx:289). One accented letter or
// one CJK character is one, and waits for a second; a character outside the
// Basic Multilingual Plane is two by itself (aria.fm-i24e.19.49).
func TestSearchFloorCountsUTF16Units(t *testing.T) {
	for _, c := range []struct {
		q     string
		units int
	}{
		{"é", 1}, {"日", 1}, {"ß", 1},
		{"éa", 2}, {"日本", 2}, {"é", 2}, {"🎵", 2},
	} {
		if got := utf16Len(c.q); got != c.units {
			t.Errorf("utf16Len(%q) = %d, want %d", c.q, got, c.units)
		}
		want := 0
		if c.units >= 2 {
			want = 1
		}
		// The Search page.
		s, tt, b := newHeldSearchShell(t, 1280, 800)
		asHandler(s, func() { s.nav.reset("search") })
		settle(tt)
		typeSearch(tt, c.q, searchDebounce)
		if got := len(b.asked()); got != want {
			t.Errorf("Search page, %q (%d UTF-16 units): %d searches sent, want %d", c.q, c.units, got, want)
		}
		// The palette: its catalog search, and the exit row that needs the
		// same two.
		s, tt, b = newHeldSearchShell(t, 1280, 800)
		asHandler(s, s.openPalette)
		settle(tt)
		typeSearch(tt, c.q, paletteDebounce)
		if got := len(b.asked()); got != want {
			t.Errorf("palette, %q (%d UTF-16 units): %d searches sent, want %d", c.q, c.units, got, want)
		}
		if got := tt.HasText("See all results for"); got != (want == 1) {
			t.Errorf("palette, %q (%d UTF-16 units): exit row shown %v", c.q, c.units, got)
		}
	}
}

// The palette and the Search page build their rows again in a Watch on
// the revision, and the Watch's apply bumps the revision when the rows
// changed (aria.fm-gt8g). Rows built from what they built must come out
// the same, or each revision asks for the next and the window never
// rests: across a query the revisions stay few, and once the answer is in
// nothing more is written or drawn.
func TestSearchRowsSettle(t *testing.T) {
	for _, c := range []struct {
		name     string
		open     func(s *Shell)
		debounce time.Duration
		rows     string
	}{
		{"search", func(s *Shell) { s.nav.reset("search") }, searchDebounce, "Top result"},
		{"palette", (*Shell).openPalette, paletteDebounce, "Night Terror"},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Idle: nothing plays, so nothing but the rows asks for a frame.
			s, tt, _ := newTestShell(t, 1280, 800, true)
			asHandler(s, func() { c.open(s) })
			settle(tt)
			at := s.rev.Peek()
			typeSearch(tt, "night", c.debounce)
			if !tt.HasText(c.rows) {
				t.Fatalf("no %q: %q", c.rows, tt.Texts())
			}
			// Five letters, a debounce and an answer: a revision or a few
			// for each. A loop is thousands.
			if n := s.rev.Peek() - at; n > 60 {
				t.Errorf("%d revisions across one query", n)
			}
			// Two seconds of frames: the field's caret blinks through them,
			// which paints, and runs no binding.
			rev, before := s.rev.Peek(), tt.Stats()
			for range 120 {
				tt.Frame()
			}
			after := tt.Stats()
			t.Logf("over 120 idle frames: %d drawn, %d bindings run, %d made", after.Frames-before.Frames, after.Bindings-before.Bindings, after.Made-before.Made)
			if n := s.rev.Peek() - rev; n != 0 {
				t.Errorf("%d revisions with nothing happening", n)
			}
			if n := after.Bindings - before.Bindings; n != 0 {
				t.Errorf("%d bindings run with nothing happening", n)
			}
			if n := after.Made - before.Made; n != 0 {
				t.Errorf("%d nodes made with nothing happening", n)
			}
		})
	}
}

// sign is -1, 0 or 1 as n is negative, zero or positive.
func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}

// searchInput is the Search field's input, clipped to what shows.
func searchInput(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	a, ok := tt.AccessByRole(ui.RoleTextField, "Search")
	if !ok {
		t.Fatal("no Search input")
	}
	return a.Bounds
}

// The Search field's placeholder is `placeholder:text-muted-foreground/60`
// over its bg-card, as the Library filter's (TestPlaceholderInkIsTheAppsMuted):
// no pixel of it inks past that color where its glyphs overlap
// (aria.fm-gt8g.23).
func TestSearchPlaceholderInkIsTheAppsMuted(t *testing.T) {
	for _, d := range desktops[:2] {
		t.Run(d.name, func(t *testing.T) {
			s, tt := onDesktop(t, d, 1280, 800)
			asHandler(s, func() { s.nav.reset("search") })
			settle(tt)
			// Blurred, so the caret is not in the field.
			if err := tt.Click("ALBUMS"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			r := searchInput(t, tt)
			img := tt.Image()
			ground := luma(toRGBA(s.k.Card))
			want := luma(toRGBA(over(theme.WithAlpha(s.k.MutedForeground, 0.6), s.k.Card)))
			// The pixel farthest from the card, toward the ink.
			peak := ground
			for y := int(r.Y); y < int(r.Y+r.H); y++ {
				for x := int(r.X); x < int(r.X+r.W); x++ {
					l := luma(img.RGBAAt(x, y))
					if (want > ground && l > peak) || (want < ground && l < peak) {
						peak = l
					}
				}
			}
			// Past the full-coverage ink by more than rounding is over-ink:
			// v0.11 peaked at 98 over a 98, 1.0's translucent ink at 104.
			// Short of it by a little is a glyph stem's antialiasing.
			if d := (peak - want) * sign(want-ground); d < -6 || d > 2 {
				t.Errorf("the placeholder's strongest pixel is %d, want muted-foreground at 60%% over the card, %d (card %d)", peak, want, ground)
			}
		})
	}
}

// Focused and empty, the Search field's caret stands the height of its
// text-sm line, as v0.11's did (14px, y124–137 in search-field-focused),
// not 1.0's 28px input floor (aria.fm-gt8g.23).
func TestSearchCaretIsTheLinesHeight(t *testing.T) {
	s, tt, _ := openSearch(t, 1280, 800)
	p := pageState(s, route{kind: "search"}, func() *searchState { return nil })
	if !p.focused {
		t.Fatal("the field isn't focused on arrival")
	}
	settle(tt)
	r := searchInput(t, tt)
	img := tt.Image()
	// The caret is the tallest run of foreground-bright pixels in the
	// input's first few columns, left of the placeholder's first glyph.
	fg := luma(toRGBA(s.k.Foreground))
	tallest := 0
	for x := int(r.X); x < int(r.X)+4; x++ {
		run := 0
		for y := int(r.Y) - 8; y < int(r.Y+r.H)+8; y++ {
			if l := luma(img.RGBAAt(x, y)); l >= fg-40 {
				run++
				tallest = max(tallest, run)
			} else {
				run = 0
			}
		}
	}
	if tallest == 0 {
		t.Fatalf("no caret in the input's first columns (input %v)", r)
	}
	if tallest > 16 {
		t.Errorf("the caret is %dpx tall; the text-sm line's is about 14 (input %v)", tallest, r)
	}
}
