package window

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerPage("artist", (*Shell).artistPage) }

// ArtistPage.tsx's own constants.
const (
	albumPageSize   = 50
	topTracksShown  = 5
	artistNameTight = -0.025 // tracking-tight, as a share of the font size
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// artistState is what ArtistPage keeps between frames: the two Show all
// toggles, and whether a catalog fetch's failure has been toasted. The
// toasts are once each, as the TSX's catch arms are.
type artistState struct {
	// scroll is where the page is scrolled, kept here so it stands while
	// the page is under another one and isn't built.
	scroll ui.ScrollState
	list   ui.ListState
	view   ui.Rect // the list's box, the frame before's
	// width and offset are the page's width and where it was scrolled to
	// at it, and reflowed that the last frame was laid out at another
	// width: a list keeps its place by a row, which a new width reflows,
	// and the page keeps the offset as the scroll container it was did
	// (aria.fm-i24e.32).
	width, offset float32
	reflowed      bool
	showAllTop    bool
	// own is the page's hold on the listener's plays of the artist, and
	// plays this frame's count of each top track.
	own            ownPlays
	plays          map[string]int
	showAllRelated bool
	toldTop        bool
	toldAlbums     bool
	// sectionsAt is when each section first showed: a CSS animation
	// starts as its element mounts, so a section landing late (related
	// artists) arrives on its own clock, not the first one's.
	sectionsAt map[string]time.Time
	// catalogAt is when the catalog was first in hand: the sections wait
	// from then for the frost, up to frostHold.
	catalogAt time.Time
}

// frostHold is how long the sections wait, once the catalog is in, for the
// popular panel's frost. The panel without it is its plain fill, darker
// than with it, and a frost landing after the entrance lightened the panel
// a moment after it showed (aria.fm-fn5n). A frost that doesn't come in
// that time is let go, and fades in as it did; one that failed, or that
// there is none of, isn't waited for.
const frostHold = 400 * time.Millisecond

// artistPage is ArtistPage.tsx: the header over the hero backdrop, the
// popular tracks in their frost panel, the discography by release group,
// and the related artists last.
func (s *Shell) artistPage(r route, w float32) {
	c := ui.Current()
	st := pageState(s, r, func() *artistState { return &artistState{} })
	id := r.id

	// The header commits as soon as the artist lands; the sections wait on
	// both catalog fetches, so the faster one can't render first and get
	// shoved down (aria.fm-2ew3). Related artists are fail-soft: empty means
	// the section doesn't render, and they never hold the catalog up.
	artist, artistDone, artistErr := load(s, "artist:"+id, func(b Backend) (*types.Artist, error) { return b.GetArtist(id) })
	// peekArtist(id) ?? peekArtistHint(id): while the fetch is out, the
	// hint the previous page stashed paints the header (aria.fm-i24e.19.24).
	if artist == nil && !artistDone {
		artist = s.peekHintArtist(id)
	}
	top, topDone, topErr := load(s, "artist:top:"+id, func(b Backend) ([]types.Track, error) { return b.GetArtistTopTracks(id) })
	albums, albumsDone, albumsErr := load(s, "artist:albums:"+id, artistAlbums(id))
	related, _, _ := load(s, "artist:related:"+id, func(b Backend) ([]types.Artist, error) { return b.GetArtistRelated(id), nil })
	// Monthly listeners (never followers) come from the pathfinder GraphQL,
	// which needs a live librespot session; on failure the genres stand
	// alone, and the count stays hidden until a real value arrives.
	listeners, _, _ := load(s, "artist:listeners:"+id, func(b Backend) (int64, error) { return b.GetArtistMonthlyListeners(id) })
	// The listener's own plays of the artist and of each top track
	// (aria.fm-wl67.8), read once the artist is known by its ref.
	var own *history.Own
	if artist != nil {
		own, st.plays = s.ownOf(&st.own, c.Now(), artist.URI, "", top)
	}
	// With the artist itself not shown the page says why, once: a toast for
	// each of its parts would say it again (aria.fm-0hrx.11).
	if artist != nil && topDone && topErr != nil && !st.toldTop {
		st.toldTop = true
		s.toast(formatError(topErr, "Top tracks"), toastError, "")
	}
	if artist != nil && albumsDone && albumsErr != nil && !st.toldAlbums {
		st.toldAlbums = true
		s.toast(formatError(albumsErr, "Albums"), toastError, "")
	}

	// Feed this artist's photo to the shared backdrop behind the detail
	// stack, before the early returns: the layer holds the previous hero
	// until this one resolves.
	heroURL := ""
	if artist != nil {
		heroURL = artURL(artist.Images, "large")
	}
	s.registerHero(r.key(), heroURL)

	// The page is one windowed list (aria.fm-i24e.32): the header, the
	// popular tracks, and each release group and "Fans also like" as a row
	// for its title and a row for each row of its grid, so a frame builds
	// the cards in view and not the 70 of a large catalog. Sections were
	// children of a ui.Scroll, every card built on every frame. As the
	// track pages do (component_tracklist.go), the list is the scroller itself.
	var rows []artistRow
	head := func() {
		if artist == nil {
			if !artistDone {
				s.artistHeaderSkeleton(w)
				return
			}
			ui.Column().Style(style.Padding(24, 24, 24, 24)).Children(func() {
				s.pageFault(artistErr, func() {
					for _, part := range []string{"", "top:", "albums:", "related:", "listeners:"} {
						s.forget("artist:" + part + id)
					}
				})
			})
			return
		}
		s.artistHeader(artist, listeners, own, w)
	}
	rows = append(rows, artistRow{key: "head", build: head})
	// Asked for as soon as the hero is known, so the blur runs while the
	// catalog is fetched rather than after it.
	frost := s.art.frost(heroURL)
	if artist != nil && topDone && albumsDone {
		now := c.Now()
		if st.catalogAt.IsZero() {
			st.catalogAt = now
		}
		wait := time.Duration(0)
		if len(top) > 0 && frost == nil && s.art.frostComing(heroURL) {
			wait = frostHold - now.Sub(st.catalogAt)
		}
		if wait > 0 {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(wait)
		} else {
			rows = s.artistSections(st, rows, artist, top, albums, related, heroURL, w)
		}
	}
	// Another width reflows the grids, and a list holds the row at its
	// top where it was: the rows above come back other heights, and a
	// window narrowed past 520 and widened again came back 20 DIPs off.
	// The page keeps its offset instead, as the scroll container it was
	// did: the frame laid out at the new width moves the list, and the
	// one after puts the offset back.
	switch {
	case st.width != 0 && st.width != w:
		st.reflowed = true
		// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
		c.AnimationFrame()
	case st.reflowed:
		st.reflowed = false
		st.scroll.Y = st.offset
	default:
		st.offset = st.scroll.Y
	}
	st.width = w
	// The rows of a first frame ask for no cover (firstRows).
	st.list.Key = func(i int) any { return rows[i].key }
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	list := ui.List(&st.list, len(rows), s.art.firstRows(&st.list, func(i int) {
		rows[i].build()
	})).TrackScroll(&st.scroll).Style(style.Grow(1), style.MinHeight(0), style.Padding(0, scrollGutter, 0, 0))
	// The frost keeps the last box known: a page built again after a frame
	// without its list (covered under another page) has none for a frame,
	// and the popular panel lost its frost to a dark flash (aria.fm-6hos).
	if b := list.Bounds(); b.W > 0 {
		st.view = b
	}
}

// artistAlbums reads an artist's releases of every group, the duplicates
// collapsed and the newest first. The artist page and an album page's
// "More by" ask under one key, so either finds what the other read.
func artistAlbums(id string) func(b Backend) ([]types.Album, error) {
	return func(b Backend) ([]types.Album, error) {
		page, err := b.GetArtistAlbums(id, "album,single,compilation", albumPageSize, 0)
		if err != nil {
			return nil, err
		}
		return dedupeAlbums(page.Items), nil
	}
}

// artistRow is one row of the artist page's list: its key, which keeps its
// place and its state as rows come and go above it, and what builds it.
type artistRow struct {
	key   string
	build func()
}

// artistSections appends the page's sections to rows, each section's rows
// with the gaps and the padding the column of sections had: px either side,
// 24 above the first and under the last, 40 between sections, 16 under a
// title and between a grid's rows. Each row of a section arrives on that
// section's beat (sectionIn), as the section did.
func (s *Shell) artistSections(st *artistState, rows []artistRow, a *types.Artist, top []types.Track, albums []types.Album, related []types.Artist, heroURL string, w float32) []artistRow {
	c := ui.Current()
	px := float32(16)
	if w >= bpSM {
		px = 24
	}
	if st.sectionsAt == nil {
		st.sectionsAt = map[string]time.Time{}
	}
	type section struct {
		key   string
		parts []func()
		gaps  []float32 // under each part, inside the section
	}
	var secs []section
	if len(top) > 0 {
		secs = append(secs, section{key: "popular", parts: []func(){func() { s.popularSection(st, a, top, heroURL, w) }}, gaps: []float32{0}})
	}
	cols := s.pageColumns(w)
	grid := func(sec *section, n int, card func(i int)) {
		for r := range (n + cols - 1) / cols {
			if r > 0 {
				sec.gaps[len(sec.gaps)-1] = cardGap
			}
			sec.parts = append(sec.parts, func() {
				// TODO(mygo 1.0): .Columns(cols) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(cardGap)).Children(func() {
					for i := r * cols; i < min(n, (r+1)*cols); i++ {
						card(i)
					}
				})
			})
			sec.gaps = append(sec.gaps, 0)
		}
	}
	g := groupAlbums(albums)
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, grp := range []struct {
		title  string
		albums []types.Album
	}{{"Albums", g.albums}, {"Singles & EPs", g.singles}, {"Compilations", g.compilations}} {
		if len(grp.albums) == 0 {
			continue
		}
		title, al := grp.title, grp.albums
		sec := section{key: title, parts: []func(){func() { textLG.on(ui.Text(title)).Style(style.FontWeight(300)) }}, gaps: []float32{16}}
		grid(&sec, len(al), func(i int) { s.artistAlbumCard("album-"+itoa(i)+"-"+al[i].ID, &al[i]) })
		secs = append(secs, sec)
	}
	// Discovery trailhead — deliberately the LAST section: the "where
	// next?" beat lands after the catalog.
	if len(related) > 0 {
		shown := s.relatedShown(st, related, w)
		sec := section{key: "related", parts: []func(){func() { s.relatedArtistsTitle(st, related, w) }}, gaps: []float32{16}}
		grid(&sec, len(shown), func(i int) { s.relatedArtistCard("related-"+itoa(i)+"-"+shown[i].ID, &shown[i]) })
		secs = append(secs, sec)
	}
	for n, sec := range secs {
		since, ok := st.sectionsAt[sec.key]
		if !ok {
			since = c.Now()
			st.sectionsAt[sec.key] = since
		}
		for j, part := range sec.parts {
			padTop, bottom := float32(0), sec.gaps[j]
			if n == 0 && j == 0 {
				padTop = 24
			}
			if j == len(sec.parts)-1 {
				bottom = 40
				if n == len(secs)-1 {
					bottom = 24
				}
			}
			rows = append(rows, artistRow{key: sec.key + "#" + itoa(j), build: func() {
				// Faded in where they rest, without the rise: fading and
				// rising at once, each section painted in a layer the GPU
				// drew 12 DIPs off at some widths (aria.fm-ya9g, aria.fm-tt8o).
				// TODO(mygo 1.0): .Padding(bottom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				sectionFade(ui.Column().Key(sec.key), since, n).Style(style.Padding(padTop, px, bottom, px)).Children(part)
			}})
		}
	}
	return rows
}

// artistHeader is ArtistPage's <header>: content-sized with matching
// top/bottom padding, so the gap above the title equals the gap below it
// and a two-line name stays balanced. Under the name is the strip of
// figures (aria.fm-0hrx.30): the monthly listeners and the listener's own.
func (s *Shell) artistHeader(a *types.Artist, listeners int64, own *history.Own, w float32) {
	c := ui.Current()
	hdr := ui.Column().Key("header").Style(style.Padding(44, 24, 20, 24))
	// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
	if hdr.RightClicked() {
		s.openArtistMenu(hdr, a)
	}
	// The header's padding either side, and the gutter the list keeps for
	// its scrollbar.
	room := s.pageWidth(w) - 48 - scrollGutter
	hdr.Children(func() {
		s.artistKicker(a.Genres, room)
		size := text4XL
		if w >= bpSM {
			size = text6XL
		}
		// TODO(mygo 1.0): .LetterSpacing(artistNameTight * size.px) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LetterSpacing(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		size.on(ui.Text(a.Name)).Style(style.FontWeight(300), style.LineHeight(1.25), style.LetterSpacing(artistNameTight*size.px), style.Margin(4, 0, 0, 0))
		var lead *stat
		if listeners > 0 {
			lead = &stat{fmtFollowers(listeners), "monthly listeners"}
		}
		s.artistStrip(lead, ownStats(own, c.Now().Location()), a.Name, room, w)
	})
}

// artistKicker is the line over the name: ARTIST, and after it the first
// three of the artist's genres, quieter (aria.fm-0hrx.30). The genres
// that do not fit the room are left off from the last, never cut.
func (s *Shell) artistKicker(genres []string, room float32) {
	k := &s.k
	const kicker, gap = "ARTIST", 8
	tracking := 0.1 * textXS.px
	ui.Row().Style(style.Height(textXS.line), style.Gap(gap), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textXS.on(ui.Text(kicker)).Style(style.LetterSpacing(tracking), style.TextColor(theme.WithAlpha(k.Foreground, 0.7)), style.NoWrap(true))
		genres = genres[:min(3, len(genres))]
		left := room - stripWide(kicker, textXS.px, tracking) - 2*gap - stripWide("·", textXS.px, 0)
		line := ownFit(genres, left, func(text string) float32 { return stripWide(text, textXS.px, 0) }, ", ")
		if line == "" || stripWide(line, textXS.px, 0) > left {
			return
		}
		ink := theme.WithAlpha(k.Foreground, 0.55)
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textXS.on(ui.Text("·")).Style(style.TextColor(ink), style.NoWrap(true))
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textXS.on(ui.Text(line)).Style(style.TextColor(ink), style.NoWrap(true))
	})
}

// The artist header's strip of figures (aria.fm-0hrx.30), as the approved
// board F has it: each figure an 18 px number over a 13 px label, on a
// band of the theme's ground over the backdrop.
var (
	statValue = textSize{18, 24}
	statLabel = textSize{13, 18}
)

const (
	// statStripPadY is the strip's padding over and under its figures, and
	// statPadX a figure's either side of it.
	statStripPadY, statPadX = 10, 16
	// statStripH is the strip's height with one row of figures: the padding,
	// the number's line, the one between, and the label's.
	statStripH = 2*statStripPadY + 24 + 1 + 18
	// statStripRadius rounds the strip's corners.
	statStripRadius = 12
	// pillH is the See in Stats pill's height, and pillPadX its padding
	// either side of its words.
	pillH, pillPadX = 32, 14
	// seeInStats is the pill's words.
	seeInStats = "See in Stats →"
)

// stripGap is the gap between the name and the strip: the board's 14
// under the large name, 12 under the small one.
func stripGap(w float32) float32 {
	if w >= bpSM {
		return 14
	}
	return 12
}

// stripWide is how wide text is set at px, rounded up with a DIP to spare,
// as the strip measures what fits.
func stripWide(text string, px, tracking float32) float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
	wd, _ := c.MeasureText(0, ui.Span{Text: text, Style: style.Of(style.Font(fontSans), style.FontSize(px), style.LetterSpacing(bodyTracking+tracking))})
	return float32(math.Ceil(float64(wd))) + 1
}

// statWide is how wide a figure's words are, the number's or the label's.
func statWide(st stat) float32 {
	return max(stripWide(st.value, statValue.px, 0), stripWide(st.label, statLabel.px, 0))
}

// stripForm is how the strip lays out at the room it has.
type stripForm int

const (
	// stripOneRow: every figure and the way to Stats in one band.
	stripOneRow stripForm = iota
	// stripPillUnder: the figures in one band, the way to Stats under it.
	stripPillUnder
	// stripFolded: the listener's figures behind Your listening.
	stripFolded
)

// stripFormFor is the strip's form for its figures in room, from their
// measured words rather than the window's width, so long numbers fold the
// strip sooner instead of being cut.
func stripFormFor(lead *stat, own []stat, room float32) stripForm {
	if len(own) == 0 {
		return stripOneRow
	}
	row := float32(4) // the strip's padding after its last figure
	if lead != nil {
		row += statWide(*lead) + 2*statPadX + 1
	}
	for _, st := range own {
		row += statWide(st) + 2*statPadX
	}
	switch {
	case row+2+pillWide()+6 <= room:
		return stripOneRow
	case row <= room:
		return stripPillUnder
	}
	return stripFolded
}

// pillWide is the See in Stats pill's width.
func pillWide() float32 { return stripWide(seeInStats, text13.px, 0) + 2*pillPadX }

// artistStrip is the band of figures under the artist's name: the monthly
// listeners, a divider, and the listener's own, then the way to Stats. It
// is statStripH tall whatever it holds, nothing at all included, so the header
// stays as tall as its skeleton while the figures are read
// (aria.fm-2ew3). name is what Stats is asked to show.
func (s *Shell) artistStrip(lead *stat, own []stat, name string, room, w float32) {
	k := &s.k
	// TODO(mygo 1.0): .Margin(stripGap(w)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("strip-room").Style(style.Margin(stripGap(w), 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if lead == nil && len(own) == 0 {
			ui.Box().Style(style.Height(statStripH))
			return
		}
		form := stripFormFor(lead, own, room)
		if form == stripFolded {
			s.foldedStrip(lead, own, name, room)
			return
		}
		// TODO(mygo 1.0): .Background(k.StatStrip) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("strip").Style(style.AlignSelf(style.Start), style.Align(style.Center), style.Padding(statStripPadY, 4, statStripPadY, 0), style.Radius(statStripRadius), style.Background(k.StatStrip)).Role(ui.RoleGroup).Label("Artist stats").Children(func() {
			if lead != nil {
				s.statColumn(*lead, 0)
				if len(own) > 0 {
					s.stripDivider()
				}
			}
			for _, st := range own {
				s.statColumn(st, 0)
			}
			if form == stripOneRow && len(own) > 0 {
				s.seeInStatsPill(name).Style(style.Margin(0, 6, 0, 2))
			}
		})
		if form == stripPillUnder {
			s.seeInStatsPill(name).Style(style.Margin(12, 0, 0, 0))
		}
	})
}

// statColumn is one figure: its number over its label, 16 in from either
// side, and padY over and under.
func (s *Shell) statColumn(st stat, padY float32) ui.Element {
	k := &s.k
	return ui.Column().Style(style.Gap(1), style.Padding(padY, statPadX, padY, statPadX), style.Align(style.Start), style.NoShrink(true)).Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.95)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		statValue.on(ui.Text(st.value)).Style(style.FontWeight(400), style.FontFeatures("tnum"), style.NoWrap(true), style.TextColor(theme.WithAlpha(k.Foreground, 0.95)))
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		statLabel.on(ui.Text(st.label)).Style(style.NoWrap(true), style.TextColor(theme.WithAlpha(k.Foreground, 0.7)))
	})
}

// stripDivider parts the provider's figure from the listener's own.
func (s *Shell) stripDivider() {
	// TODO(mygo 1.0): .Background(theme.WithAlpha(s.k.Foreground, 0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(1), style.Height(30), style.NoShrink(true), style.Background(theme.WithAlpha(s.k.Foreground, 0.12)))
}

// seeInStatsPill is the way from the strip to the listener's plays of the
// artist in Stats: the brand at a tint, its words in the brand's light ink.
func (s *Shell) seeInStatsPill(name string) ui.Element {
	k := &s.k
	b := ui.ButtonBase().Key("see-in-stats").Style(style.Height(pillH), style.Padding(0, pillPadX, 0, pillPadX), style.Radius(roundFull), style.AlignSelf(style.Start), style.Align(style.Center), style.NoShrink(true), style.Cursor(style.CursorPointer)).Label("See in Stats")
	bg := theme.WithAlpha(k.Primary, 0.18)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		bg = theme.WithAlpha(k.Primary, 0.26)
	}
	b.OnClick(func() {
		s.navigate(route{kind: "stats", id: name})
	})
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Background(bg).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.PrimaryInk) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		text13.on(ui.Text(seeInStats)).Style(style.TextColor(k.PrimaryInk), style.NoWrap(true))
	})
	return b
}

// foldedStrip is the strip where the figures do not fit one row: the
// listeners and Your listening, one button the strip's full height, which
// opens the listener's figures two by two under a rule, and the way to
// Stats under them. Open or shut is the listener's to keep, for every
// artist and the next launch.
func (s *Shell) foldedStrip(lead *stat, own []stat, name string, room float32) {
	k := &s.k
	const label, gap, chevron = "Your listening", 20, 16
	open := s.artistOwnOpen
	// The figures' cells are as wide as the widest of them, and two of
	// them as wide as the button at least; one to a row where two would
	// not fit the room.
	cell := float32(0)
	for _, st := range own {
		cell = max(cell, statWide(st)+2*statPadX)
	}
	button := float32(16+14) + stripWide(label, text13.px, 0) + 6 + chevron
	if lead != nil {
		button += statWide(*lead) + 2*gap + 1
	}
	cols := 2
	if 2*cell > room {
		cols = 1
	}
	cell = max(cell, float32(math.Ceil(float64(button)/float64(cols))))
	// TODO(mygo 1.0): .Background(k.StatStrip) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("strip").Style(style.AlignSelf(style.Start), style.Radius(statStripRadius), style.Background(k.StatStrip)).
		Role(ui.RoleGroup).Label("Artist stats").Children(func() {
		b := ui.ButtonBase().Key("your-listening").Style(style.Padding(statStripPadY, 14, statStripPadY, 16), style.Align(style.Center), style.Justify(style.Start), style.Radius(statStripRadius), style.Cursor(style.CursorPointer)).Label(label).Expanded(open)
		ink := theme.WithAlpha(k.Foreground, 0.8)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			ink = k.Foreground
		}
		// TODO(mygo 1.0): this handler changes s.artistOwnOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		b.OnClick(func() {
			s.artistOwnOpen = !open
			s.saveUIPrefs()
		})
		b.Children(func() {
			ui.Row().Style(style.Gap(gap), style.Align(style.Center)).Children(func() {
				if lead != nil {
					s.statColumn(*lead, 0).Style(style.Padding(0, 0, 0, 0))
					s.stripDivider()
				}
				ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					text13.on(ui.Text(label)).Style(style.TextColor(ink), style.NoWrap(true))
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					g := ui.Icon(icon("chevron-down")).Style(style.FontSize(chevron), style.NoShrink(true), style.TextColor(ink))
					if open {
						// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
						g.Rotate(180)
					}
				})
			})
		})
		if !open {
			return
		}
		// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Foreground, 0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Height(1), style.Background(theme.WithAlpha(k.Foreground, 0.12)))
		ui.Column().Style(style.Padding(4, 0, 14, 0)).Children(func() {
			for r := 0; r < len(own); r += cols {
				ui.Row().Children(func() {
					for _, st := range own[r:min(len(own), r+cols)] {
						s.statColumn(st, statStripPadY).Style(style.Width(cell))
					}
				})
			}
			ui.Row().Style(style.Padding(6, 16, 0, 16)).Children(func() { s.seeInStatsPill(name) })
		})
	})
}

// artistHeaderSkeleton mirrors the loaded header over the backdrop, not an
// opaque hero slab with no counterpart in the real layout (aria.fm-d7z).
// Each bar sits in a box the height of the real text line, and the strip's
// stand-in is the strip's height, so the block is as tall as the loaded
// header and nothing below it shifts when the name lands (aria.fm-2ew3).
func (s *Shell) artistHeaderSkeleton(w float32) {
	k := &s.k
	nameH, barH, barW, stripW := float32(45), float32(28), float32(192), float32(220)
	if w >= bpSM {
		nameH, barH, barW, stripW = 75, 44, 256, 320
	}
	ui.Column().Key("artist-skeleton").Style(style.Padding(44, 24, 20, 24)).Children(func() {
		ui.Row().Style(style.Height(textXS.line), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Secondary, 0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(56), style.Height(10), style.Radius(rounded), style.Background(theme.WithAlpha(k.Secondary, 0.5)))
		})
		ui.Row().Style(style.Height(nameH), style.Align(style.Center), style.Margin(4, 0, 0, 0)).Children(func() {
			// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Secondary, 0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(barW), style.Height(barH), style.Radius(rounded), style.Background(theme.WithAlpha(k.Secondary, 0.5)))
		})
		// TODO(mygo 1.0): .Margin(stripGap(w)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Secondary, 0.3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(stripW), style.Height(statStripH), style.Margin(stripGap(w), 0, 0, 0), style.Radius(statStripRadius), style.Background(theme.WithAlpha(k.Secondary, 0.3)))
	})
}

// popularSection is the artist's top tracks. The Play pill plays the artist,
// as the service's own clients do: the player refuses the top tracks as a
// bare list (aria.fm-4n0l). A row sends the list starting at itself: the
// player loads it here (aria.fm-4n0l.2), and where it cannot, App.Play
// replays a refusal in that track's album.
func (s *Shell) popularSection(st *artistState, a *types.Artist, top []types.Track, heroURL string, w float32) {
	k := &s.k
	uris := make([]string, 0, len(top))
	for i := range top {
		uris = append(uris, top[i].URI)
	}
	ui.Column().Key("popular").Children(func() {
		ui.Row().Style(style.Margin(0, 0, 16, 0), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			textLG.on(ui.Text("Popular")).Style(style.FontWeight(300))
			b := ui.ButtonBase().Key("play-top").Style(style.Padding(6, 16, 6, 16), style.Radius(roundFull)).Label("Play")
			bg := k.Primary
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() {
				bg = theme.WithAlpha(k.Primary, 0.9)
			}
			b.OnClick(func() {
				if a.URI != "" {
					s.playInContext(a.URI, "")
				} else {
					s.playTrackList(uris, "")
				}
			})
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(bg).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					// playInContext keys pending on the context with no
					// offset: match that here.
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if p := s.pendingPlayURI; p != "" && (p == a.URI || (a.URI == "" && p == uris[0])) {
						loaderSpin(12, k.PrimaryFg)
					} else {
						// TODO(mygo 1.0): .TextColor(k.PrimaryFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(solidIcon("play")).Style(style.FontSize(12), style.TextColor(k.PrimaryFg))
					}
					// TODO(mygo 1.0): .TextColor(k.PrimaryFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textXS.on(ui.Text("Play")).Style(style.TextColor(k.PrimaryFg))
				})
			})
		})
		shown := top
		if !st.showAllTop && len(shown) > topTracksShown {
			shown = shown[:topTracksShown]
		}
		cur := ""
		if s.st.track != nil {
			cur = s.st.track.URI
		}
		room := playsRoom()
		s.frostPanel("popular-panel", heroURL, st.view, 8, func() {
			ui.Column().Style(style.Gap(2)).Children(func() {
				for i := range shown {
					t := &shown[i]
					s.trackRow("top-"+itoa(i)+"-"+t.URI, t, trackRowOpts{
						wrapTitle:    true,
						trackNumber:  i + 1,
						hideArtists:  true,
						current:      cur == t.URI,
						playing:      cur == t.URI && s.st.playing,
						pending:      s.pendingPlayURI == t.URI,
						onPlay:       func(uri string) { s.playTrackList(uris, uri) },
						onAddToQueue: s.addToQueue,
						playsRoom:    room,
						plays:        playsOf(st.plays, t.URI),
					}, w)
				}
			})
		})
		if len(top) > topTracksShown {
			label := "Show all " + strconv.Itoa(len(top))
			if st.showAllTop {
				label = "Show less"
			}
			// Outline sibling of the Play pill above — a control that looks
			// like one, not bare text (aria.fm-6al). Filled like the track
			// panel so the border doesn't vanish when scroll carries it into
			// the bright zone of the hero backdrop.
			// TODO(mygo 1.0): this handler changes st.showAllTop, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.outlinePill("show-all-top", label).Style(style.Margin(12, 0, 0, 0)).OnClick(func() {
				st.showAllTop = !st.showAllTop
			})
		}
	})
}

// outlinePill is the outline sibling of the primary Play pill: the Show
// all / Show less control on this page.
func (s *Shell) outlinePill(key, label string) ui.Element {
	k := &s.k
	// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Card, 0.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Style(style.AlignSelf(style.Start), style.Padding(6, 16, 6, 16), style.Radius(roundFull), style.BorderWidth(1), style.Background(theme.WithAlpha(k.Card, 0.25))).Label(label)
	ink, edge := k.MutedForeground, k.Border
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		ink, edge = k.Foreground, theme.WithAlpha(k.MutedForeground, 0.6)
	}
	// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
	b.BorderColor(edge).Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textXS.on(ui.Text(label)).Style(style.TextColor(ink))
	})
	return b
}

// artistAlbumCard is ArtistPage.tsx's own AlbumCard, not EntityCards'; it ArtistPage's AlbumCard: the cover with a Play button that
// appears under the pointer, the name, and the year with the release type.
// Hover is a panel behind the tile, not a cover zoom (aria.fm-x8xt).
func (s *Shell) artistAlbumCard(key string, a *types.Album) {
	k := &s.k
	card := ui.Column().Key(key).Style(style.Padding(8), style.Radius(rounded), style.Cursor(style.CursorPointer))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hover := card.Hovered()
	if hover {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		card.Background(theme.WithAlpha(k.Secondary, 0.4))
		// Warm the entity and the high-res hero so the album page lands with
		// them cached. Not on mount: a 50-card grid of fetches starves the
		// visible thumbnails on cold navigations.
		id := a.ID
		_, _, _ = load(s, "album:"+id, func(b Backend) (*types.Album, error) { return b.GetAlbum(id) })
		s.art.get(artURL(a.Images, "large"))
	}
	card.OnClick(func() {
		s.hintAlbum(a)
		s.navAlbum(a.ID)
	})
	// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
	if card.RightClicked() {
		s.openAlbumMenu(card, a)
	}
	pending := s.pendingPlayURI != "" && s.pendingPlayURI == a.URI
	card.Children(func() {
		// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		cover := ui.Box().Key("cover").Style(style.AspectRatio(1), style.Radius(rounded), style.Overflow(style.Clip), style.Background(k.Secondary), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 15, Spread: -3, Color: style.RGBA(0, 0, 0, 0.1)}, style.BoxShadow{X: 0, Y: 4, Blur: 6, Spread: -4, Color: style.RGBA(0, 0, 0, 0.1)}), style.Margin(0, 0, 8, 0))
		cover.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if bmp := s.art.sized(midArt(a.Images), cover.LayoutBounds().W); bmp != nil {
				ui.Image(bmp).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
			}
			// TODO(mygo 1.0): .Background(k.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Opacity(dim(!hover && !pending, 0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := ui.ButtonBase().Key("play").Style(style.Position(style.Absolute), style.Right(8), style.Bottom(8), style.Width(36), style.Height(36), style.Radius(roundFull), style.Background(k.Primary), style.Justify(style.Center), style.Align(style.Center), style.Opacity(dim(!hover && !pending, 0))).Label("Play " + a.Name)
			b.OnClick(func() {
				s.playInContext(a.URI, "")
			})
			b.Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if pending {
					loaderSpin(14, k.PrimaryFg)
				} else {
					// TODO(mygo 1.0): .TextColor(k.PrimaryFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(solidIcon("play")).Style(style.FontSize(14), style.TextColor(k.PrimaryFg))
				}
			})
		})
		textSM.on(ui.Text(a.Name)).Style(style.SingleLine(true))
		sub := releaseYear(a.ReleaseDate)
		switch a.AlbumType {
		case "single":
			sub += " · Single"
		case "compilation":
			sub += " · Compilation"
		}
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textXS.on(ui.Text(sub)).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)), style.SingleLine(true))
	})
}

// relatedShown is what "Fans also like" shows: collapsed to two complete
// rows, Show all revealing up to four, so no row is ever ragged at any
// width. A row holds as many as the width makes (aria.fm-0hrx.34), so
// what is past the last whole row is left out. Fail-soft — an empty list
// renders nothing.
func (s *Shell) relatedShown(st *artistState, artists []types.Artist, w float32) []types.Artist {
	rows := 2
	if st.showAllRelated {
		rows = 4
	}
	return artists[:wholeRows(len(artists), s.pageColumns(w), rows)]
}

// wholeRows is how many of n cards stand in at most rows rows of cols:
// whole rows only, but for a first row there are too few to fill.
func wholeRows(n, cols, rows int) int {
	k := min(n, rows*cols)
	if k > cols {
		k -= k % cols
	}
	return k
}

// relatedArtistsTitle is the title row of "Fans also like", with its Show
// all when four rows show more than two.
func (s *Shell) relatedArtistsTitle(st *artistState, artists []types.Artist, w float32) {
	ui.Row().Key("related").Style(style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
		textLG.on(ui.Text("Fans also like")).Style(style.FontWeight(300))
		if cols := s.pageColumns(w); wholeRows(len(artists), cols, 4) > wholeRows(len(artists), cols, 2) {
			label := "Show all"
			if st.showAllRelated {
				label = "Show less"
			}
			// TODO(mygo 1.0): this handler changes st.showAllRelated, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.outlinePill("show-all-related", label).OnClick(func() {
				st.showAllRelated = !st.showAllRelated
			})
		}
	})
}

// relatedArtistCard is one circle in "Fans also like". Hover is wash and
// shadow only — deliberately no lift or scale (DESIGN.md: restraint on the
// hot path).
func (s *Shell) relatedArtistCard(key string, a *types.Artist) {
	k := &s.k
	b := ui.ButtonBase().Key(key).Style(style.MinWidth(0), style.Padding(8), style.Radius(roundXL)).Label(a.Name)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hover := b.Hovered()
	if hover {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(theme.WithAlpha(k.Secondary, 0.4))
		// Warm the entity and the hero during hover so the destination
		// artist page paints instantly, as the album cards do.
		id := a.ID
		_, _, _ = load(s, "artist:"+id, func(bk Backend) (*types.Artist, error) { return bk.GetArtist(id) })
		s.art.get(artURL(a.Images, "large"))
	}
	b.OnClick(func() {
		s.hintArtist(a)
		s.navArtist(a.ID)
	})
	// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
	if b.RightClicked() {
		s.openArtistMenu(b, a)
	}
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Stretch)).Children(func() {
			shadow := func(e ui.Element) ui.Element {
				if hover {
					// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
					return e.Shadow(0, 20, 25, -5, style.RGBA(0, 0, 0, 0.1)).Shadow(0, 8, 10, -6, style.RGBA(0, 0, 0, 0.1))
				}
				// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
				return e.Shadow(0, 10, 15, -3, style.RGBA(0, 0, 0, 0.1)).Shadow(0, 4, 6, -4, style.RGBA(0, 0, 0, 0.1))
			}
			// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			avatar := shadow(ui.Box().Key("avatar").Style(style.AspectRatio(1), style.Radius(roundFull), style.Overflow(style.Clip), style.Background(k.Secondary)))
			avatar.Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if bmp := s.art.sized(midArt(a.Images), avatar.LayoutBounds().W); bmp != nil {
					ui.Image(bmp).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
				}
			})
			name := textSM.on(ui.Text(a.Name)).Style(style.TextAlign(style.Center), style.SingleLine(true), style.MinWidth(0), style.Margin(12, 0, 0, 0))
			if hover {
				// TODO(mygo 1.0): .Underline is an attribute now: put s.Underline(true) in the element's Style, given a signal or a function of the state
				name.Underline()
			}
		})
	})
}

// midArt is the medium image a card shows: images[1], the medium avatar or
// cover, falling back to images[0]. The backend sorts its sources
// largest-first to match the Web API convention.
func midArt(imgs []types.Image) string {
	switch {
	case len(imgs) > 1:
		return imgs[1].URL
	case len(imgs) == 1:
		return imgs[0].URL
	}
	return ""
}

type albumGroups struct {
	albums, singles, compilations []types.Album
}

func groupAlbums(items []types.Album) albumGroups {
	var g albumGroups
	for _, a := range items {
		switch a.AlbumType {
		case "single":
			g.singles = append(g.singles, a)
		case "compilation":
			g.compilations = append(g.compilations, a)
		default:
			g.albums = append(g.albums, a)
		}
	}
	return g
}

// dedupeAlbums collapses the duplicate releases Spotify returns for albums
// available in several markets (same name, slightly different ids) by
// lowercase name, keeping the earliest release date.
func dedupeAlbums(items []types.Album) []types.Album {
	byName := map[string]types.Album{}
	order := make([]string, 0, len(items))
	for _, a := range items {
		key := strings.ToLower(a.Name)
		existing, ok := byName[key]
		if !ok {
			byName[key] = a
			order = append(order, key)
			continue
		}
		if a.ReleaseDate < existing.ReleaseDate {
			byName[key] = a
		}
	}
	out := make([]types.Album, 0, len(order))
	for _, key := range order {
		out = append(out, byName[key])
	}
	// Newest first, as v0.8.2 sorted the collapsed list.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].ReleaseDate > out[j-1].ReleaseDate; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// releaseYear is lib/releaseDate.ts's: the year alone, for surfaces too
// small for more, and nothing at all for a string it cannot read.
func releaseYear(date string) string {
	if len(date) < 4 {
		return ""
	}
	year := date[:4]
	for _, r := range year {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return year
}

// fmtFollowers is ArtistPage's: the monthly-listener count, short.
func fmtFollowers(n int64) string {
	switch {
	case n >= 1_000_000:
		return strconv.FormatFloat(float64(n)/1_000_000, 'f', 1, 64) + "M"
	case n >= 1_000:
		return strconv.FormatFloat(float64(n)/1_000, 'f', 1, 64) + "K"
	}
	return strconv.FormatInt(n, 10)
}
