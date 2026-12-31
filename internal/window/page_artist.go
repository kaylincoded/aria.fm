package window

import (
	"fmt"
	"math"
	"slices"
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

// artistState is what ArtistPage keeps across its remakes: the two Show
// all toggles, and whether a catalog fetch's failure has been toasted. The
// toasts are once each, as the TSX's catch arms are.
type artistState struct {
	// scroll is where the page is scrolled, kept here so it stands while
	// the page is under another one and the list goes with its remakes.
	scroll *ui.ScrollState
	view   ui.Rect // the list's box, as last laid out
	// stage reads the list's box at paint, for the popular panel's frost.
	stage func() ui.Rect
	// showAllTop and showAllRelated are the Show all toggles.
	showAllTop     bool
	showAllRelated bool
	// about is whether the About tab is in front, and bioOpen whether a
	// biography shortened there was opened (page_artist_about.go).
	about, bioOpen bool
	// tabsRoom is whether the sections drew under the tabs' room before it
	// was known whether there are any.
	tabsRoom bool
	// own is the page's hold on the listener's plays of the artist.
	own        ownPlays
	toldTop    bool
	toldAlbums bool
	// sectionsAt is when each section first showed: a CSS animation
	// starts as its element mounts, so a section landing late (related
	// artists) arrives on its own clock, not the first one's.
	sectionsAt map[string]time.Time
	// catalogAt is when the catalog was first in hand: the sections wait
	// from then for the frost, up to frostHold, and heldAsked is whether
	// the timer that ends the wait has been set.
	catalogAt time.Time
	heldAsked bool
}

// frostHold is how long the sections wait, once the catalog is in, for the
// popular panel's frost. The panel without it is its plain fill, darker
// than with it, and a frost landing after the entrance lightened the panel
// a moment after it showed (aria.fm-fn5n). A frost that doesn't come in
// that time is let go, and fades in as it did; one that failed, or that
// there is none of, isn't waited for.
const frostHold = 400 * time.Millisecond

// artistData is what the artist page shows as of a revision.
type artistData struct {
	artist            *types.Artist
	artistDone        bool
	artistErr         error
	top               []types.Track
	topErr, albumsErr error
	albums            []types.Album
	related           []types.Artist
	listeners         int64
	about             *types.ArtistAbout
	aboutDone         bool
	own               *history.Own
	plays             map[string]int
	heroURL           string
	sections          bool
}

// artistPage is ArtistPage.tsx: the header over the hero backdrop, the
// popular tracks in their frost panel, the discography by release group,
// and the related artists last.
func (s *Shell) artistPage(r route) {
	st := pageState(s, r, func() *artistState { return &artistState{} })
	if st.scroll == nil {
		st.scroll = ui.NewScrollState()
	}
	id := r.id
	// What the page shows, read once a revision (aria.fm-gt8g).
	dm := ui.NewMemoFunc(bind(s, func() *artistData { return s.artistData(r, st) }), func(a, b *artistData) bool { return false })
	data := dm.Get
	// With the artist itself not shown the page says why, once: a toast for
	// each of its parts would say it again (aria.fm-0hrx.11).
	type told struct{ top, albums bool }
	ui.Watch(func() told {
		d := data()
		return told{top: d.artist != nil && d.topErr != nil, albums: d.artist != nil && d.albumsErr != nil}
	}, func(t, _ told) {
		d := dm.Peek()
		if t.top && !st.toldTop {
			st.toldTop = true
			s.toast(formatError(d.topErr, "Top tracks"), toastError, "")
			s.touch()
		}
		if t.albums && !st.toldAlbums {
			st.toldAlbums = true
			s.toast(formatError(d.albumsErr, "Albums"), toastError, "")
			s.touch()
		}
	})
	// Feed this artist's photo to the shared backdrop behind the detail
	// stack, whatever the page shows: the layer holds the previous hero
	// until this one resolves.
	ui.Watch(func() string { return data().heroURL }, func(url, _ string) {
		s.registerHero(r.key(), url)
		s.seatHero(r.key(), func() *ui.ScrollState { return st.scroll }, func() float32 {
			if a := data().artist; a != nil {
				return s.artistReach(a)
			}
			return 0
		})
		s.touch()
	})

	// The page is one windowed list (aria.fm-i24e.32): the header, the
	// popular tracks, and each release group and "Fans also like" as a row
	// for its title and a row for each row of its grid, so a frame builds
	// the cards in view and not the 70 of a large catalog. Sections were
	// children of a ui.Scroll, every card built on every frame. As the
	// track pages do (component_tracklist.go), the list is the scroller
	// itself. Each row is made once, and again when its ver changes.
	builds := map[string]func(){}
	rows := bind(s, func() []detailRow {
		d := data()
		var out []artistRow
		out = append(out, s.artistHeadRow(d, id))
		if tabs, ok := s.artistTabsRow(st, d); ok {
			out = append(out, tabs)
		}
		switch {
		case st.about && d.artist != nil && !d.about.Empty():
			out = append(out, s.artistAboutRow(st, d))
		case d.sections:
			out = s.artistSections(st, out, d)
		}
		items := make([]detailRow, len(out))
		clear(builds)
		for i, row := range out {
			items[i] = detailRow{key: row.key, i: -1, ver: row.ver}
			builds[row.key] = row.build
		}
		return items
	})
	list := s.detailList(st.scroll, "", rows, func(row detailRow, _ rowAt) {
		if build := builds[row.key]; build != nil {
			build()
		}
	})
	list.Style(style.Grow(1), style.MinHeight(0), style.Padding(0, scrollGutter, 0, 0))
	// The list's box, which the popular panel's frost is placed by, read
	// as it paints. The frost keeps the last box known: a list not laid
	// out yet, as under another page, has none, and the popular panel lost
	// its frost to a dark flash (aria.fm-6hos).
	st.stage = func() ui.Rect {
		if b := list.Bounds(); b.W > 0 {
			st.view = b
		}
		return st.view
	}
	// Another width reflows the grids, and a list holds the row at its
	// top where it was: the rows above come back other heights, and a
	// window narrowed past 520 and widened again came back 20 DIPs off
	// (aria.fm-i24e.32). The page holds what the listener was looking at
	// instead: the card or row at the top of the view stays where it was
	// (aria.fm-gt8g.2).
	s.holdAnchor(list.Element, st.scroll)
}

// artistData reads what the artist page shows. The header commits as soon
// as the artist lands; the sections wait on both catalog fetches, so the
// faster one can't render first and get shoved down (aria.fm-2ew3).
// Related artists are fail-soft: empty means the section doesn't render,
// and they never hold the catalog up.
func (s *Shell) artistData(r route, st *artistState) *artistData {
	defer s.asking(r.slot())()
	id := r.id
	d := &artistData{}
	d.artist, d.artistDone, d.artistErr = load(s, "artist:"+id, func(b Backend) (*types.Artist, error) { return b.GetArtist(id) })
	// peekArtist(id) ?? peekArtistHint(id): while the fetch is out, the
	// hint the previous page stashed paints the header (aria.fm-i24e.19.24).
	if d.artist == nil && !d.artistDone {
		d.artist = s.peekHintArtist(id)
	}
	top, topDone, topErr := load(s, "artist:top:"+id, func(b Backend) ([]types.Track, error) { return b.GetArtistTopTracks(id) })
	albums, albumsDone, albumsErr := load(s, "artist:albums:"+id, artistAlbums(id))
	d.top, d.albums, d.topErr, d.albumsErr = top, albums, topErr, albumsErr
	d.related, _, _ = load(s, "artist:related:"+id, func(b Backend) ([]types.Artist, error) { return b.GetArtistRelated(id), nil })
	// Monthly listeners (never followers) come from the pathfinder GraphQL,
	// which needs a live librespot session; on failure the genres stand
	// alone, and the count stays hidden until a real value arrives.
	d.listeners, _, _ = load(s, "artist:listeners:"+id, func(b Backend) (int64, error) { return b.GetArtistMonthlyListeners(id) })
	d.about, d.aboutDone = s.loadArtistAbout(id)
	// The listener's own plays of the artist and of each top track
	// (aria.fm-wl67.8), read once the artist is known by its ref.
	if d.artist != nil {
		d.own, d.plays = s.ownOf(&st.own, s.now, d.artist.URI, "", top)
		d.heroURL = artURL(d.artist.Images, "large")
	}
	// Asked for as soon as the hero is known, so the blur runs while the
	// catalog is fetched rather than after it.
	frost := s.art.frost(d.heroURL)
	if d.artist != nil && topDone && albumsDone {
		now := ui.Current().Now()
		if st.catalogAt.IsZero() {
			st.catalogAt = now
		}
		wait := time.Duration(0)
		if len(top) > 0 && frost == nil && s.art.frostComing(d.heroURL) {
			wait = frostHold - now.Sub(st.catalogAt)
		}
		if wait > 0 {
			// The frost landing is a revision of its own; the hold's end
			// is this timer's.
			if !st.heldAsked {
				st.heldAsked = true
				ui.Current().After(wait, s.act(func() {}))
			}
		} else {
			d.sections = true
		}
	}
	return d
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
// place and its state as rows come and go above it, what it shows that can
// change under the key (detailRow's ver), and what builds it.
type artistRow struct {
	key   string
	ver   any
	build func()
}

// artistHeadVer is the header row's ver.
type artistHeadVer struct {
	artist    *types.Artist
	done      bool
	err       error
	listeners int64
	followers int64
	own       *history.Own
	sm        bool
	room      int
}

// artistHeadRow is the header's row: its skeleton while the artist is
// fetched, the fault if the fetch failed, or the header.
func (s *Shell) artistHeadRow(d *artistData, id string) artistRow {
	artist, done, err := d.artist, d.artistDone, d.artistErr
	listeners, own := d.listeners, d.own
	followers := int64(0)
	if d.about != nil {
		followers = d.about.Followers
	}
	ver := artistHeadVer{artist: artist, done: done, listeners: listeners, followers: followers, own: own, sm: s.winW >= bpSM, room: int(s.pageWidth())}
	if artist == nil && done {
		ver.err = err
	}
	return artistRow{key: "head", ver: ver, build: func() {
		if artist == nil {
			if !done {
				s.artistHeaderSkeleton()
				return
			}
			ui.Column().Style(style.Padding(24, 24, 24, 24)).Children(func() {
				s.pageFault(err, s.act(func() {
					for _, part := range []string{"", "top:", "albums:", "related:", "listeners:", "about:"} {
						s.forget("artist:" + part + id)
					}
				}))
			})
			return
		}
		s.artistHeader(artist, listeners, followers, own)
	}}
}

// artistPartVer is a section row's ver: where the row sits and what it
// shows. what names the content (the ids of a grid row, the state of the
// popular tracks), and the rest are its padding and its columns.
type artistPartVer struct {
	what               string
	px, padTop, bottom float32
	cols               int
}

// artistSections appends the page's sections to rows, each section's rows
// with the gaps and the padding the column of sections had: px either side,
// 24 above the first and under the last, 40 between sections, 16 under a
// title and between a grid's rows. Each row of a section arrives on that
// section's beat (sectionFade), as the section did.
func (s *Shell) artistSections(st *artistState, rows []artistRow, d *artistData) []artistRow {
	now := ui.Current().Now()
	a, top, albums, related := d.artist, d.top, d.albums, d.related
	px := libraryPadX(s.winW)
	if st.sectionsAt == nil {
		st.sectionsAt = map[string]time.Time{}
	}
	type section struct {
		key   string
		parts []func()
		whats []string
		gaps  []float32 // under each part, inside the section
	}
	var secs []section
	if len(top) > 0 {
		secs = append(secs, section{key: "popular", parts: []func(){func() { s.popularSection(st, a, top, d.plays, d.heroURL) }},
			whats: []string{s.popularVer(st, top, d.plays, d.heroURL)}, gaps: []float32{0}})
	}
	cols := s.pageColumns()
	grid := func(sec *section, n int, id func(i int) string, card func(i int)) {
		for r := range (n + cols - 1) / cols {
			if r > 0 {
				sec.gaps[len(sec.gaps)-1] = cardGap
			}
			var ids []string
			for i := r * cols; i < min(n, (r+1)*cols); i++ {
				ids = append(ids, id(i))
			}
			sec.parts = append(sec.parts, func() {
				ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(cardGap)).Children(func() {
					for i := r * cols; i < min(n, (r+1)*cols); i++ {
						card(i)
					}
				})
			})
			sec.whats = append(sec.whats, strings.Join(ids, ","))
			sec.gaps = append(sec.gaps, 0)
		}
	}
	g := groupAlbums(albums)
	for _, grp := range []struct {
		title  string
		albums []types.Album
	}{{"Albums", g.albums}, {"Singles & EPs", g.singles}, {"Compilations", g.compilations}} {
		if len(grp.albums) == 0 {
			continue
		}
		title, al := grp.title, grp.albums
		sec := section{key: title, parts: []func(){func() { textLG.on(ui.Text(title)).Style(style.FontWeight(300), style.TextColor(s.heroInk(1))) }}, whats: []string{title}, gaps: []float32{16}}
		grid(&sec, len(al), func(i int) string { return al[i].ID }, func(i int) { s.artistAlbumCard("album-"+itoa(i)+"-"+al[i].ID, &al[i]) })
		secs = append(secs, sec)
	}
	// Discovery trailhead — deliberately the LAST section: the "where
	// next?" beat lands after the catalog.
	if len(related) > 0 {
		shown := s.relatedShown(st, related)
		showAll := strconv.FormatBool(st.showAllRelated) + strconv.FormatBool(wholeRows(len(related), cols, 4) > wholeRows(len(related), cols, 2))
		sec := section{key: "related", parts: []func(){func() { s.relatedArtistsTitle(st, related) }}, whats: []string{showAll}, gaps: []float32{16}}
		grid(&sec, len(shown), func(i int) string { return shown[i].ID }, func(i int) { s.relatedArtistCard("related-"+itoa(i)+"-"+shown[i].ID, &shown[i]) })
		secs = append(secs, sec)
	}
	for n, sec := range secs {
		since, ok := st.sectionsAt[sec.key]
		if !ok {
			since = now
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
			rows = append(rows, artistRow{key: sec.key + "#" + itoa(j),
				ver: artistPartVer{what: sec.whats[j], px: px, padTop: padTop, bottom: bottom, cols: cols},
				build: func() {
					// Faded in where they rest, without the rise: fading and
					// rising at once, each section painted in a layer the GPU
					// drew 12 DIPs off at some widths (aria.fm-ya9g,
					// aria.fm-tt8o). A row made after its section's beat has
					// played, as one scrolled into view, is simply there.
					fade := style.Of()
					if ui.Current().Now().Sub(since) < sectionInDur+time.Duration(min(n, 4))*60*time.Millisecond {
						fade = sectionFade(n)
					}
					ui.Column().Key(sec.key).Style(fade, style.Padding(padTop, px, bottom, px)).Children(part)
				}})
		}
	}
	return rows
}

// artistHeader is ArtistPage's <header>: content-sized with matching
// top/bottom padding, so the gap above the title equals the gap below it
// and a two-line name stays balanced. Under the name is the strip of
// figures (aria.fm-0hrx.30): the monthly listeners, the followers
// (aria.fm-9ry6) and the listener's own.
// It is made for the window's width and the values as they stand; the list
// makes it again when they change.
func (s *Shell) artistHeader(a *types.Artist, listeners, followers int64, own *history.Own) {
	hdr := ui.Column().Key("header").Style(style.Padding(44, 24, 20, 24))
	s.onRightClick(hdr, func(at ui.Point) { s.openArtistMenu(at, a) })
	// The header's padding either side, and the gutter the list keeps for
	// its scrollbar.
	room := s.pageWidth() - 48 - scrollGutter
	sm := s.winW >= bpSM
	hdr.Children(func() {
		s.artistKicker(a.Genres, room)
		size := text4XL
		if sm {
			size = text6XL
		}
		size.on(ui.Text(a.Name)).Style(style.FontWeight(300), style.LineHeight(1.25), style.LetterSpacing(artistNameTight*size.px), style.Margin(4, 0, 0, 0), style.TextColor(s.heroInk(1)))
		var lead []stat
		if listeners > 0 {
			lead = append(lead, stat{fmtFollowers(listeners), "monthly listeners"})
		}
		if followers > 0 {
			lead = append(lead, stat{fmtFollowers(followers), "followers"})
		}
		s.artistStrip(lead, ownStats(own, s.now.Location()), a.URI, room, sm)
	})
}

// artistReach is how far from the page's left the header's bare text runs:
// the longer of the name and the line over it. The strip under them has a
// ground of its own.
func (s *Shell) artistReach(a *types.Artist) float32 {
	size := text4XL
	if s.winW >= bpSM {
		size = text6XL
	}
	kicker := "ARTIST · " + strings.Join(a.Genres[:min(3, len(a.Genres))], ", ")
	return 24 + min(max(stripWide(a.Name, size.px, artistNameTight*size.px), stripWide(kicker, textXS.px, 0)), s.pageWidth()-48-scrollGutter)
}

// artistKicker is the line over the name: ARTIST, and after it the first
// three of the artist's genres, quieter (aria.fm-0hrx.30). The genres
// that do not fit the room are left off from the last, never cut.
func (s *Shell) artistKicker(genres []string, room float32) {
	const kicker, gap = "ARTIST", 8
	tracking := 0.1 * textXS.px
	ui.Row().Style(style.Height(textXS.line), style.Gap(gap), style.Align(style.Center)).Children(func() {
		textXS.on(ui.Text(kicker)).Style(style.LetterSpacing(tracking), style.TextColor(s.heroInk(0.7)), style.NoWrap(true))
		genres = genres[:min(3, len(genres))]
		left := room - stripWide(kicker, textXS.px, tracking) - 2*gap - stripWide("·", textXS.px, 0)
		line := ownFit(genres, left, func(text string) float32 { return stripWide(text, textXS.px, 0) }, ", ")
		if line == "" || stripWide(line, textXS.px, 0) > left {
			return
		}
		ink := s.heroInk(0.55)
		textXS.on(ui.Text("·")).Style(style.TextColor(ink), style.NoWrap(true))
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

// stripGap is the gap between the name and the strip at the window's
// width w: the board's 14 under the large name, 12 under the small one.
func stripGap(w float32) float32 {
	if w >= bpSM {
		return 14
	}
	return 12
}

// stripWide is how wide text is set at px, rounded up with a DIP to spare,
// as the strip measures what fits.
func stripWide(text string, px, tracking float32) float32 {
	wd := ui.ShapeText(text, style.Of(style.Font(fontFor(px)), style.FontSize(px), style.LetterSpacing(bodyTracking+tracking)), 0).Width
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
func stripFormFor(lead []stat, own []stat, room float32) stripForm {
	if len(own) == 0 {
		return stripOneRow
	}
	row := float32(4) // the strip's padding after its last figure
	if len(lead) > 0 {
		row++ // the divider
	}
	for _, st := range slices.Concat(lead, own) {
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

// artistStrip is the band of figures under the artist's name: the
// provider's (lead), a divider, and the listener's own, then the way to Stats. It
// is statStripH tall whatever it holds, nothing at all included, so the header
// stays as tall as its skeleton while the figures are read
// (aria.fm-2ew3). ref is the artist's, whose page in Stats the way opens
// (aria.fm-zb1b); sm is whether the window is past the sm breakpoint. The
// header it is in is made again when its figures or the room change.
func (s *Shell) artistStrip(lead []stat, own []stat, ref string, room float32, sm bool) {
	k := &s.k
	gap := stripGap(bpSM - 1)
	if sm {
		gap = stripGap(bpSM)
	}
	ui.Column().Key("strip-room").Style(style.Margin(gap, 0, 0, 0)).Children(func() {
		if len(lead) == 0 && len(own) == 0 {
			ui.Box().Style(style.Height(statStripH))
			return
		}
		form := stripFormFor(lead, own, room)
		if form == stripFolded {
			s.foldedStrip(lead, own, ref, room)
			return
		}
		ui.Row().Key("strip").Style(style.AlignSelf(style.Start), style.Align(style.Center), style.Padding(statStripPadY, 4, statStripPadY, 0), style.Radius(statStripRadius),
			style.Background(s.color(func() style.Color { return k.StatStrip }))).Role(ui.RoleGroup).Label("Artist stats").Children(func() {
			for _, st := range lead {
				s.statColumn(st, 0)
			}
			if len(lead) > 0 && len(own) > 0 {
				s.stripDivider()
			}
			for _, st := range own {
				s.statColumn(st, 0)
			}
			if form == stripOneRow && len(own) > 0 {
				s.seeInStatsPill(ref).Style(style.Margin(0, 6, 0, 2))
			}
		})
		if form == stripPillUnder {
			s.seeInStatsPill(ref).Style(style.Margin(12, 0, 0, 0))
		}
	})
}

// statColumn is one figure: its number over its label, 16 in from either
// side, and padY over and under.
func (s *Shell) statColumn(st stat, padY float32) ui.Element {
	return ui.Column().Style(style.Gap(1), style.Padding(padY, statPadX, padY, statPadX), style.Align(style.Start), style.NoShrink(true)).Children(func() {
		statValue.on(ui.Text(st.value)).Style(style.FontWeight(400), style.FontFeatures("tnum"), style.NoWrap(true), style.TextColor(s.heroInk(0.95)))
		statLabel.on(ui.Text(st.label)).Style(style.NoWrap(true), style.TextColor(s.heroInk(0.7)))
	})
}

// stripDivider parts the provider's figures from the listener's own.
func (s *Shell) stripDivider() {
	k := &s.k
	ui.Box().Style(style.Width(1), style.Height(30), style.NoShrink(true), style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.12) })))
}

// seeInStatsPill is the way from the strip to the listener's plays of the
// artist in Stats, the artist's own page there (aria.fm-zb1b): the brand
// at a tint, its words in the brand's light ink.
func (s *Shell) seeInStatsPill(ref string) ui.Element {
	k := &s.k
	return ui.ButtonBase().Key("see-in-stats").Style(style.Height(pillH), style.Padding(0, pillPadX, 0, pillPadX), style.Radius(roundFull), style.AlignSelf(style.Start), style.Align(style.Center), style.NoShrink(true), style.Cursor(style.CursorPointer),
		s.libFill(func() style.Color { return s.tintOver(0.18) }, func() style.Color { return s.tintOver(0.26) })).
		Label("See in Stats").
		OnClick(s.act(func() { s.navStatsArtist(ref) })).
		Children(func() {
			text13.on(ui.Text(seeInStats)).Style(style.TextColor(s.color(func() style.Color { return k.PrimaryInk })), style.NoWrap(true))
		})
}

// foldedStrip is the strip where the figures do not fit one row: the
// provider's and Your listening, under them where it does not fit beside, one button the strip's full height, which
// opens the listener's figures two by two under a rule, and the way to
// Stats under them. Open or shut is the listener's to keep, for every
// artist and the next launch.
func (s *Shell) foldedStrip(lead []stat, own []stat, ref string, room float32) {
	k := &s.k
	const label, gap, chevron, padL, padR = "Your listening", 20, 16, 16, 14
	open := s.when(func() bool { return s.artistOwnOpen })
	// The figures' cells are as wide as the widest of them, and two of
	// them as wide as the button at least; one to a row where two would
	// not fit the room.
	cell := float32(0)
	for _, st := range own {
		cell = max(cell, statWide(st)+2*statPadX)
	}
	mine := stripWide(label, text13.px, 0) + 6 + chevron
	leads := float32(0)
	for i, st := range lead {
		if i > 0 {
			leads += gap
		}
		leads += statWide(st)
	}
	button := padL + padR + mine
	under := false
	if len(lead) > 0 {
		beside := button + leads + 2*gap + 1
		if under = beside > room; under {
			button = padL + padR + max(leads, mine)
		} else {
			button = beside
		}
	}
	cols := 2
	if 2*cell > room {
		cols = 1
	}
	cell = max(cell, float32(math.Ceil(float64(button)/float64(cols))))
	ui.Column().Key("strip").Style(style.AlignSelf(style.Start), style.Radius(statStripRadius), style.Background(s.color(func() style.Color { return k.StatStrip }))).
		Role(ui.RoleGroup).Label("Artist stats").Children(func() {
		b := ui.ButtonBase().Key("your-listening").Group().Style(style.Padding(statStripPadY, padR, statStripPadY, padL), style.Align(style.Center), style.Justify(style.Start), style.Radius(statStripRadius), style.Cursor(style.CursorPointer)).Label(label).Expanded(open)
		b.OnClick(s.act(func() {
			s.artistOwnOpen = !s.artistOwnOpen
			s.saveUIPrefs()
		}))
		// The ink under the pointer is a state of the label's style,
		// following the button as its group.
		ink := style.Dynamic(bind(s, func() style.Attr {
			return style.Of(style.TextColor(theme.WithAlpha(k.Foreground, 0.8)), style.GroupHover(style.TextColor(k.Foreground)))
		}))
		b.Children(func() {
			row := ui.Row().Style(style.Gap(gap), style.Align(style.Center))
			if under {
				row.Style(style.Direction(style.Vertical), style.Gap(8), style.Align(style.Start))
			}
			row.Children(func() {
				if len(lead) > 0 {
					ui.Row().Style(style.Gap(gap), style.Align(style.Center)).Children(func() {
						for _, st := range lead {
							s.statColumn(st, 0).Style(style.Padding(0, 0, 0, 0))
						}
						if !under {
							s.stripDivider()
						}
					})
				}
				ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					text13.on(ui.Text(label)).Style(ink, style.NoWrap(true))
					ui.Icon(icon("chevron-down")).Style(style.FontSize(chevron), style.NoShrink(true), ink,
						style.Rotate(func() float32 {
							if open() {
								return 180
							}
							return 0
						}))
				})
			})
		})
		ui.Show(open, func() {
			ui.Box().Style(style.Height(1), style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.12) })))
			ui.Column().Style(style.Padding(4, 0, 14, 0)).Children(func() {
				for r := 0; r < len(own); r += cols {
					ui.Row().Children(func() {
						for _, st := range own[r:min(len(own), r+cols)] {
							s.statColumn(st, statStripPadY).Style(style.Width(cell))
						}
					})
				}
				ui.Row().Style(style.Padding(6, 16, 0, 16)).Children(func() { s.seeInStatsPill(ref) })
			})
		})
	})
}

// artistHeaderSkeleton mirrors the loaded header over the backdrop, not an
// opaque hero slab with no counterpart in the real layout (aria.fm-d7z).
// Each bar sits in a box the height of the real text line, and the strip's
// stand-in is the strip's height, so the block is as tall as the loaded
// header and nothing below it shifts when the name lands (aria.fm-2ew3).
// It is made for the window's breakpoint; the list makes it again when
// that changes.
func (s *Shell) artistHeaderSkeleton() {
	k := &s.k
	nameH, barH, barW, stripW := float32(45), float32(28), float32(192), float32(220)
	if s.winW >= bpSM {
		nameH, barH, barW, stripW = 75, 44, 256, 320
	}
	bar := s.color(func() style.Color { return theme.WithAlpha(k.Secondary, 0.5) })
	ui.Column().Key("artist-skeleton").Style(style.Padding(44, 24, 20, 24)).Children(func() {
		ui.Row().Style(style.Height(textXS.line), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(56), style.Height(10), style.Radius(rounded), style.Background(bar))
		})
		ui.Row().Style(style.Height(nameH), style.Align(style.Center), style.Margin(4, 0, 0, 0)).Children(func() {
			ui.Box().Style(style.Width(barW), style.Height(barH), style.Radius(rounded), style.Background(bar))
		})
		ui.Box().Style(style.Width(stripW), style.Height(statStripH), style.Margin(stripGap(s.winW), 0, 0, 0), style.Radius(statStripRadius),
			style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Secondary, 0.3) })))
	})
}

// popularVer is what the popular section shows that can change: the top
// tracks, the toggle, the playback and the listener's plays of the tracks
// shown, and the hero its frost comes from.
func (s *Shell) popularVer(st *artistState, top []types.Track, plays map[string]int, heroURL string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s|%d|%v|%s|", top[0].URI, len(top), st.showAllTop, heroURL)
	for _, t := range s.topShown(st, top) {
		v := s.trackVer(&t, playsOf(plays, t.URI))
		fmt.Fprintf(&b, "%v%v%v%s,", v.current, v.playing, v.pending, v.plays)
	}
	return b.String()
}

// topShown is the top tracks the section shows: five, or every one.
func (s *Shell) topShown(st *artistState, top []types.Track) []types.Track {
	if !st.showAllTop && len(top) > topTracksShown {
		return top[:topTracksShown]
	}
	return top
}

// popularSection is the artist's top tracks. The Play pill plays the artist,
// as the service's own clients do: the player refuses the top tracks as a
// bare list (aria.fm-4n0l). A row sends the list starting at itself: the
// player loads it here (aria.fm-4n0l.2), and where it cannot, App.Play
// replays a refusal in that track's album. It is made for the tracks and
// the playback as they stand; the list makes it again when they change.
func (s *Shell) popularSection(st *artistState, a *types.Artist, top []types.Track, plays map[string]int, heroURL string) {
	k := &s.k
	uris := make([]string, 0, len(top))
	for i := range top {
		uris = append(uris, top[i].URI)
	}
	ui.Column().Key("popular").Children(func() {
		ui.Row().Style(style.Margin(0, 0, 16, 0), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			textLG.on(ui.Text("Popular")).Style(style.FontWeight(300), style.TextColor(s.heroInk(1)))
			ui.ButtonBase().Key("play-top").Style(style.Padding(6, 16, 6, 16), style.Radius(roundFull),
				s.libFill(func() style.Color { return k.Primary }, func() style.Color { return theme.WithAlpha(k.Primary, 0.9) })).
				Label("Play").
				OnClick(s.act(func() {
					if a.URI != "" {
						s.playInContext(a.URI, "")
					} else {
						s.playTrackList(uris, "")
					}
				})).
				Children(func() {
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						// playInContext keys pending on the context with no
						// offset: match that here.
						ui.Show(s.when(func() bool {
							p := s.pendingPlayURI
							return p != "" && (p == a.URI || (a.URI == "" && p == uris[0]))
						}), func() {
							loaderSpin(12, k.PrimaryFg)
						}, func() {
							ui.Icon(solidIcon("play")).Style(style.FontSize(12), style.TextColor(s.color(func() style.Color { return k.PrimaryFg })))
						})
						textXS.on(ui.Text("Play")).Style(style.TextColor(s.color(func() style.Color { return k.PrimaryFg })))
					})
				})
		})
		shown := s.topShown(st, top)
		room := playsRoom()
		s.frostPanel("popular-panel", heroURL, st.stage, 8, func() {
			ui.Column().Style(style.Gap(2)).Children(func() {
				for i := range shown {
					t := &shown[i]
					v := s.trackVer(t, playsOf(plays, t.URI))
					s.trackRow("top-"+itoa(i)+"-"+t.URI, t, trackRowOpts{
						wrapTitle:    true,
						trackNumber:  i + 1,
						hideArtists:  true,
						current:      fixed(v.current),
						playing:      fixed(v.playing),
						pending:      fixed(v.pending),
						onPlay:       func(uri string) { s.playTrackList(uris, uri) },
						onAddToQueue: s.addToQueue,
						playsRoom:    room,
						plays:        fixed(v.plays),
					})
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
			s.outlinePill("show-all-top", label).Style(style.Margin(12, 0, 0, 0)).OnClick(s.act(func() {
				st.showAllTop = !st.showAllTop
			}))
		}
	})
}

// outlinePill is the outline sibling of the primary Play pill: the Show
// all / Show less control on this page.
func (s *Shell) outlinePill(key, label string) ui.Element {
	k := &s.k
	quiet := s.quietInk(1)
	b := ui.ButtonBase().Key(key).Group().Style(style.AlignSelf(style.Start), style.Padding(6, 16, 6, 16), style.Radius(roundFull), style.BorderWidth(1),
		style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Card, 0.25) })),
		style.Dynamic(bind(s, func() style.Attr {
			return style.Of(style.BorderColor(k.Border), style.Hover(style.BorderColor(theme.WithAlpha(k.MutedForeground, 0.6))))
		}))).Label(label)
	b.Children(func() {
		textXS.on(ui.Text(label)).Style(style.Dynamic(bind(s, func() style.Attr {
			return style.Of(style.TextColor(quiet()), style.GroupHover(style.TextColor(k.Foreground)))
		})))
	})
	return b
}

// cardArtSide is the side of a card's artwork in an artist page's grid,
// the room a column leaves inside the card's p-2: what v0.11 read off the
// cover's own box each frame.
func (s *Shell) cardArtSide() float32 {
	cols := float32(s.pageColumns())
	room := s.pageWidth() - 2*libraryPadX(s.winW) - scrollGutter
	return max(0, (room-(cols-1)*cardGap)/cols-16)
}

// artistAlbumCard is ArtistPage.tsx's own AlbumCard, not EntityCards'; it ArtistPage's AlbumCard: the cover with a Play button that
// appears under the pointer, the name, and the year with the release type.
// Hover is a panel behind the tile, not a cover zoom (aria.fm-x8xt).
func (s *Shell) artistAlbumCard(key string, a *types.Album) {
	k := &s.k
	card := ui.Column().Key(key).Group().Style(style.Padding(8), style.Radius(rounded), style.Cursor(style.CursorPointer),
		style.Dynamic(bind(s, func() style.Attr { return style.Hover(style.Background(theme.WithAlpha(k.Secondary, 0.4))) })))
	// Warm the entity and the high-res hero under the pointer so the album
	// page lands with them cached. Not on mount: a 50-card grid of fetches
	// starves the visible thumbnails on cold navigations.
	card.OnHover(func(in bool) {
		if !in {
			return
		}
		id := a.ID
		_, _, _ = load(s, "album:"+id, func(b Backend) (*types.Album, error) { return b.GetAlbum(id) })
		s.art.get(artURL(a.Images, "large"))
	})
	card.OnClick(s.act(func() {
		s.hintAlbum(a)
		s.navAlbum(a.ID)
	}))
	s.onRightClick(card, func(at ui.Point) { s.openAlbumMenu(at, a) })
	pending := s.when(func() bool { return s.pendingPlayURI != "" && s.pendingPlayURI == a.URI })
	card.Children(func() {
		cover := ui.Box().Key("cover").Style(style.AspectRatio(1), style.Radius(rounded), style.Overflow(style.Clip),
			style.Background(s.color(func() style.Color { return k.Secondary })),
			style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 15, Spread: -3, Color: style.RGBA(0, 0, 0, 0.1)}, style.BoxShadow{X: 0, Y: 4, Blur: 6, Spread: -4, Color: style.RGBA(0, 0, 0, 0.1)}), style.Margin(0, 0, 8, 0))
		cover.Children(func() {
			s.pageArt(midArt(a.Images), bind(s, s.cardArtSide), style.Of(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)))
			// The Play button shows under the pointer, and while its play
			// lands: the card's hover is a state of its style, following
			// the card as its group.
			ui.ButtonBase().Key("play").Style(style.Position(style.Absolute), style.Right(8), style.Bottom(8), style.Width(36), style.Height(36), style.Radius(roundFull),
				style.Background(s.color(func() style.Color { return k.Primary })), style.Justify(style.Center), style.Align(style.Center),
				style.Dynamic(func() style.Attr {
					if pending() {
						return style.Opacity(1)
					}
					return cardPlayHidden
				})).Label("Play " + a.Name).
				OnClick(s.act(func() { s.playInContext(a.URI, "") })).
				Children(func() {
					ui.Show(pending, func() {
						loaderSpin(14, k.PrimaryFg)
					}, func() {
						ui.Icon(solidIcon("play")).Style(style.FontSize(14), style.TextColor(s.color(func() style.Color { return k.PrimaryFg })))
					})
				})
		})
		textSM.on(ui.Text(a.Name)).Style(style.SingleLine(true), style.TextColor(s.heroInk(1)))
		sub := releaseYear(a.ReleaseDate)
		switch a.AlbumType {
		case "single":
			sub += " · Single"
		case "compilation":
			sub += " · Compilation"
		}
		textXS.on(ui.Text(sub)).Style(style.TextColor(s.quietInk(0.8)), style.SingleLine(true))
	})
}

// cardPlayHidden is a card's Play button away from the pointer: hidden,
// and shown while the card is hovered or the keyboard is on the button
// (aria.fm-upc2).
var cardPlayHidden = style.Of(style.Opacity(0), style.GroupHover(style.Opacity(1)), style.FocusWithin(style.Opacity(1)))

// relatedShown is what "Fans also like" shows: collapsed to two complete
// rows, Show all revealing up to four, so no row is ever ragged at any
// width. A row holds as many as the width makes (aria.fm-0hrx.34), so
// what is past the last whole row is left out. Fail-soft — an empty list
// renders nothing.
func (s *Shell) relatedShown(st *artistState, artists []types.Artist) []types.Artist {
	rows := 2
	if st.showAllRelated {
		rows = 4
	}
	return artists[:wholeRows(len(artists), s.pageColumns(), rows)]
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
func (s *Shell) relatedArtistsTitle(st *artistState, artists []types.Artist) {
	ui.Row().Key("related").Style(style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
		textLG.on(ui.Text("Fans also like")).Style(style.FontWeight(300), style.TextColor(s.heroInk(1)))
		if cols := s.pageColumns(); wholeRows(len(artists), cols, 4) > wholeRows(len(artists), cols, 2) {
			label := "Show all"
			if st.showAllRelated {
				label = "Show less"
			}
			s.outlinePill("show-all-related", label).OnClick(s.act(func() {
				st.showAllRelated = !st.showAllRelated
			}))
		}
	})
}

// relatedArtistCard is one circle in "Fans also like". Hover is wash and
// shadow only — deliberately no lift or scale (DESIGN.md: restraint on the
// hot path).
func (s *Shell) relatedArtistCard(key string, a *types.Artist) {
	k := &s.k
	b := ui.ButtonBase().Key(key).Group().Style(style.MinWidth(0), style.Padding(8), style.Radius(roundXL),
		style.Dynamic(bind(s, func() style.Attr { return style.Hover(style.Background(theme.WithAlpha(k.Secondary, 0.4))) }))).Label(a.Name)
	// Warm the entity and the hero during hover so the destination
	// artist page paints instantly, as the album cards do.
	b.OnHover(func(in bool) {
		if !in {
			return
		}
		id := a.ID
		_, _, _ = load(s, "artist:"+id, func(bk Backend) (*types.Artist, error) { return bk.GetArtist(id) })
		s.art.get(artURL(a.Images, "large"))
	})
	b.OnClick(s.act(func() {
		s.hintArtist(a)
		s.navArtist(a.ID)
	}))
	s.onRightClick(b, func(at ui.Point) { s.openArtistMenu(at, a) })
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Stretch)).Children(func() {
			avatar := ui.Box().Key("avatar").Style(style.AspectRatio(1), style.Radius(roundFull), style.Overflow(style.Clip),
				style.Background(s.color(func() style.Color { return k.Secondary })), relatedShadow)
			avatar.Children(func() {
				s.pageArt(midArt(a.Images), bind(s, s.cardArtSide), style.Of(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)))
			})
			textSM.on(ui.Text(a.Name)).Style(style.TextColor(s.heroInk(1)), style.TextAlign(style.Center), style.SingleLine(true), style.MinWidth(0), style.Margin(12, 0, 0, 0), style.GroupHover(style.Underline(true)))
		})
	})
}

// relatedShadow is a related artist's avatar's shadow, deeper while the
// card is hovered.
var relatedShadow = style.Of(
	style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 15, Spread: -3, Color: style.RGBA(0, 0, 0, 0.1)}, style.BoxShadow{X: 0, Y: 4, Blur: 6, Spread: -4, Color: style.RGBA(0, 0, 0, 0.1)}),
	style.GroupHover(style.Shadow(style.BoxShadow{X: 0, Y: 20, Blur: 25, Spread: -5, Color: style.RGBA(0, 0, 0, 0.1)}, style.BoxShadow{X: 0, Y: 8, Blur: 10, Spread: -6, Color: style.RGBA(0, 0, 0, 0.1)})),
)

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
