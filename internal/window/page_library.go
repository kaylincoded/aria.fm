package window

import (
	"math/rand/v2"
	"strings"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerPage("library", (*Shell).libraryPage) }

// libraryTabs draw the Library's tabs past Songs: albums, artists and
// playlists, which their track registers (aria.fm-epux.5).
var libraryTabs = map[string]func(s *Shell, c *ui.Context, w float32, q string){}

// libraryPage is LibraryPage.tsx: the header and tab strip stay put; only
// the content below scrolls.
func (s *Shell) libraryPage(c *ui.Context, _ route, w float32) {
	k := &s.k
	px := libraryPadX(w)
	s.libraryShown()
	s.retrySavedTracksOnConnect()
	s.sweepUnsaved()
	if s.songs.loaded {
		// Warm the other tabs' caches only after the first Songs page
		// settles, so their fan-out doesn't share a rate window with the
		// visible request.
		s.warmLibraryTabs()
	}
	q := s.filterQuery(c)
	s.matchPools(q)
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Shrink(0).Padding(24, px+scrollGutter, 16, px).Background(k.Background).Children(func() {
			ui.Row(c).Margin(0, 0, 24, 0).AlignItems(ui.End).Justify(ui.SpaceBetween).Gap(16).Children(func() {
				ui.Column(c).Gap(4).Children(func() {
					text2XL.on(ui.Text(c, "Library")).FontWeight(300)
					caption := s.tabCaption()
					if q != "" {
						caption = s.filterCaption()
					}
					textXS.on(ui.Text(c, caption)).TextColor(theme.WithAlpha(k.MutedForeground, 0.8)).FontFeatures("tnum")
				})
				s.shuffleButton(c, q)
			})
			// One keyed element at every width, a row from sm and a column
			// below it, and the filter keyed inside it: the 0.8.x app
			// restacked the same elements with CSS, so the filter keeps the
			// keyboard when the window crosses 640px. By position the filter was
			// child 2 of a row above sm and child 1 of a column below, and
			// MyGo dropped its focus on the way (aria.fm-i24e.19.41).
			var tabsRow ui.Element
			if w < bpSM {
				tabsRow = ui.Column(c.Key("library-tabs")).Gap(8)
			} else {
				tabsRow = ui.Row(c.Key("library-tabs")).Gap(4).AlignItems(ui.Center)
			}
			tabsRow.Children(func() {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					for _, t := range [][2]string{{"songs", "Songs"}, {"albums", "Albums"}, {"artists", "Artists"}, {"playlists", "Playlists"}} {
						s.tabButton(c, t[0], t[1], w, q)
					}
				})
				if w >= bpSM {
					ui.Spacer(c)
				}
				s.libraryFilter(c, w)
			})
		})
		if s.tab == "songs" {
			s.songsTab(c, w, q)
		} else if fn := libraryTabs[s.tab]; fn != nil {
			fn(s, c, w, q)
		}
		// After the content: a list takes the focus only once it is built.
		s.takeListFocus(c)
	})
}

// libraryPadX is the page's px-4 sm:px-6, which the header and every tab's
// content share.
func libraryPadX(w float32) float32 {
	if w >= bpSM {
		return 24
	}
	return 16
}

// shuffleButton shuffles Liked Songs, or, while the filter is live, the
// matches — which have no context URI, so the list itself becomes the
// context.
func (s *Shell) shuffleButton(c *ui.Context, q string) {
	k := &s.k
	p := &s.songs
	if s.tab != "songs" {
		return
	}
	if q != "" && len(p.matches) == 0 || q == "" && len(p.tracks) == 0 {
		return
	}
	label := "Shuffle"
	if q != "" {
		label = "Shuffle matches"
	}
	b := ui.ButtonBase(c.Key("shuffle-library")).Shrink(0).PaddingX(16).PaddingY(8).Radius(roundFull).
		Label(label).Disabled(p.shuffling)
	bg := k.Primary
	if b.Hovered() {
		bg = theme.WithAlpha(k.Primary, 0.9)
	}
	if b.Clicked() {
		s.shuffleLibrary(q)
	}
	b.Background(bg).Opacity(dim(p.shuffling, 0.6)).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if p.shuffling {
				loaderSpin(c, 14, k.PrimaryFg)
			} else {
				ui.Icon(c, icon("shuffle")).FontSize(14).TextColor(k.PrimaryFg)
			}
			textSM.on(ui.Text(c, label)).TextColor(k.PrimaryFg)
		})
	})
}

// shuffleLibrary is LibraryPage's handleShuffle.
func (s *Shell) shuffleLibrary(q string) {
	p := &s.songs
	if p.shuffling {
		return
	}
	p.shuffling = true
	done := func() { s.update(func() { s.songs.shuffling = false }) }
	if q == "" {
		s.do("shuffle", "Could not shuffle", func() error {
			defer done()
			return s.b.ShuffleLibrary()
		})
		return
	}
	uris := make([]string, 0, len(p.matches))
	for _, t := range p.matches {
		uris = append(uris, t.URI)
	}
	rand.Shuffle(len(uris), func(i, j int) { uris[i], uris[j] = uris[j], uris[i] })
	// Capped at 100 URIs: /v1/me/player/play documents no max and large
	// lists fail unpredictably. Defensive until measured (aria.fm-vg8).
	uris = uris[:min(len(uris), 100)]
	if len(uris) == 0 {
		done()
		return
	}
	s.playURI(uris[0], func() error {
		defer done()
		return s.b.Play(types.PlayRequest{URIs: uris})
	})
}

// tabButton is one of the four tab labels. A tab the filter matches
// nothing in dims — the non-numeric cross-section cue; the only count
// shown is the header's, scoped to the active tab.
func (s *Shell) tabButton(c *ui.Context, id, label string, w float32, q string) {
	b := s.tabPill(c, "tab-"+id, label, s.tab == id, w)
	if q != "" && s.matchCount(id) == 0 {
		b.Opacity(0.4)
	}
	if b.Clicked() {
		s.selectTab(id)
	}
}

// tabPill is a tab's label as a page's header draws it: small capitals,
// and a ground behind the tab in front. The Library's tabs and the Stats
// page's are the same part (aria.fm-wl67.21).
func (s *Shell) tabPill(c *ui.Context, key, label string, on bool, w float32) ui.Element {
	k := &s.k
	b := ui.ButtonBase(c.Key(key)).Shrink(0).PaddingY(4).Radius(rounded).Label(label)
	spacing := float32(0.3) // tracking-wide
	if w >= bpSM {
		b.PaddingX(12)
		spacing = 1.2 // tracking-widest
	} else {
		b.PaddingX(8)
	}
	ink := theme.WithAlpha(k.MutedForeground, 0.8)
	switch {
	case on:
		b.Background(k.Secondary)
		ink = k.Foreground
	case b.Hovered():
		ink = theme.WithAlpha(k.Foreground, 0.9)
	}
	b.Children(func() { textXS.on(ui.Text(c, strings.ToUpper(label))).LetterSpacing(spacing).TextColor(ink) })
	return b
}

// selectTab changes tab and scrolls to the top: all four tabs share one
// scroller, as they did in the 0.8.x app, so the old offset is meaningless
// in the new list. Done on the click, not on the tab changing, to stay out of the
// nav's scroll restore (aria.fm-reop).
func (s *Shell) selectTab(next string) {
	if next == s.tab {
		return
	}
	s.tab = next
	switch next {
	case "songs":
		s.songs.list.ScrollTo(0, ui.Start)
		s.songs.filtered.ScrollTo(0, ui.Start)
	default:
		s.tabList(next).ScrollTo(0, ui.Start)
	}
}

// libraryFilter is the Library's quiet pill input, scoping the tabs.
// Search (the sidebar's) asks the catalog; this asks your shelves.
func (s *Shell) libraryFilter(c *ui.Context, w float32) {
	p := &s.songs
	cleared, left := s.filterField(c, w, "library-filter", "filter", "Filter library", &p.filter, &p.box)
	if cleared {
		s.clearFilter()
	}
	// Escape with nothing to clear hands the focus back to the list
	// under the field.
	if left {
		s.songs.focusList = true
	}
}

// filterField is the quiet pill input of a page's header, which narrows
// what the page lists: the Library's shelves, the Stats page's history
// (aria.fm-wl67.21). id keys the field and name its input. It reports
// that the text was cleared, by Escape or the field's own button, and
// that Escape was pressed with nothing in it.
func (s *Shell) filterField(c *ui.Context, w float32, id, name, hint string, text *string, at *ui.Handle) (cleared, left bool) {
	k := &s.k
	focused := at.Focused(c)
	// "/" focuses the filter while its page is the visible one. It
	// skips the field itself and anything else taking text, so the filter
	// never steals a keystroke from another input.
	slash := !focused && !s.textEntryOpen() && pressed(c, scFilter)
	if slash {
		at.Focus(c)
	}
	// py-1.5 around the input's own line: text-[13px] in the body's 1.5,
	// 19.5, which with the border is the 33.5 the field stands.
	box := ui.Row(c.Key(id)).PaddingY(6).Radius(roundFull).Background(k.Card).BorderWidth(1).
		PaddingX(12).Gap(8).AlignItems(ui.Center)
	border := k.Border
	if focused {
		border = theme.WithAlpha(k.MutedForeground, 0.4)
	}
	box.BorderColor(border)
	if w >= bpSM {
		box.Width(208)
	}
	box.Children(func() {
		ui.Icon(c, icon("search")).FontSize(13).TextColor(theme.WithAlpha(k.MutedForeground, 0.8))
		in := textPx(13).on(ui.TextInput(c.Key(name), text).Placeholder(hint).Label(hint)).
			Grow(1).Background(ui.Color{}).BorderWidth(0).Padding(0).Bind(at)
		if slash {
			// focus() then select(), as v0.8.2's handler: typing replaces
			// what the field held. The end is kept within the text.
			in.SetTextSelection(0, len(*text))
		}
		// Escape in the input is two-stage: the first press clears the
		// query (results snap back), the second is the caller's.
		if in.Shortcut(0, ui.KeyEscape) {
			if *text != "" {
				*text, cleared = "", true
			} else {
				left = true
			}
		}
		switch {
		case *text != "":
			if s.glyphPad(c, "clear-"+name, "x", "Clear filter", 13, 0, k.MutedForeground).Clicked() {
				*text, cleared = "", true
				at.Focus(c)
			}
		default:
			// The hint fades out the moment the field is focused: a hint
			// for a thing you're already doing is noise.
			s.keyCaps(c, name+"-caps", scFilter).Opacity(dim(focused, 0))
		}
	})
	return cleared, left
}

func (s *Shell) clearFilter() {
	p := &s.songs
	p.filter, p.filterQ, p.pending = "", "", ""
}

// takeListFocus hands the keyboard focus to the tab's list, which is where
// blurring the filter leaves it. It runs after the content, since a list
// takes the focus only once it has been built.
func (s *Shell) takeListFocus(c *ui.Context) {
	if !s.songs.focusList {
		return
	}
	var took bool
	switch {
	case s.tab != "songs":
		took = s.tabList(s.tab).Focus(c)
	case s.songs.filterQ != "":
		took = s.songs.filtered.Focus(c)
	default:
		took = s.songs.list.Focus(c)
	}
	if took {
		s.songs.focusList = false
	}
}

// textEntryOpen reports whether something over the page is taking text, so
// the filter's unchorded "/" stays out of it.
func (s *Shell) textEntryOpen() bool {
	return s.paletteOpen || s.preferencesOpen || s.newPlaylistOpen || s.confirmSignOut || s.creditsFor != nil || s.reportOpen()
}

// songsTab is the Songs tab: a TrackRow for each liked track, windowed, so
// a library of thousands of tracks costs only the rows in view.
func (s *Shell) songsTab(c *ui.Context, w float32, q string) {
	k := &s.k
	p := &s.songs
	if q != "" {
		s.trackList(c, &p.filtered, w, p.matches, p.filterQ, false, func() { s.noMatches(c) })
		return
	}
	rows := make([]*types.Track, len(p.tracks))
	for i := range p.tracks {
		rows[i] = &p.tracks[i]
	}
	// The list is asked for more when its end comes into view, as
	// Virtuoso's endReached is: on the edge, once, and again only when the
	// list or the cursor has moved under an end still in view (the next
	// page landed). Asked on every frame the end showed, a page that failed
	// was fetched again by the frame its own failure drew, without end, and
	// so was an empty page under a total the server never fills
	// (aria.fm-i24e.19.2). Leaving the end and coming back asks again.
	_, last := p.list.Visible()
	if len(rows) == 0 || last < len(rows)-1 {
		p.end = endMark{}
	} else if m := (endMark{rows: len(rows), offset: p.offset, at: true}); m != p.end {
		p.end = m
		s.loadMoreSavedTracks()
	}
	s.trackList(c, &p.list, w, rows, "", p.loading, func() {
		switch {
		case p.failed:
			ui.Column(c).PaddingY(64).Gap(12).AlignItems(ui.Center).Children(func() {
				textSM.on(ui.Text(c, "Couldn't load your library.")).TextColor(k.MutedForeground)
				msg := "Waiting for the connection — this will retry on its own."
				if s.acct.session == "connected" {
					msg = "Something went wrong fetching your saved tracks."
				}
				textXS.on(ui.Text(c, msg)).TextColor(theme.WithAlpha(k.MutedForeground, 0.7)).TextAlign(ui.Center)
				b := ui.ButtonBase(c.Key("retry")).PaddingX(16).PaddingY(8).Radius(roundFull).
					Label("Try again")
				bg := k.Secondary
				if b.Hovered() {
					bg = theme.WithAlpha(k.Secondary, 0.8)
				}
				if b.Clicked() {
					s.loadMoreSavedTracks()
				}
				b.Background(bg).Children(func() {
					textSM.on(ui.Text(c, "Try again")).TextColor(k.Foreground)
				})
			})
		case !p.loaded:
			// Inside the list's own padding already: the skeleton stands
			// where the rows will (aria.fm-i24e.19.48).
			s.skeletonRows(c, 8)
		default:
			s.emptyState(c, "empty", thinIcon("heart", 1.25), 40, "No saved tracks yet",
				"Tap the heart on any track and it'll show up here.", nil)
		}
	})
}

// trackList is the Songs tab's windowed list: the rows, the gap under each
// (pb-0.5), and the "Loading…" line under a list that is fetching another
// page.
func (s *Shell) trackList(c *ui.Context, st *ui.ListState, w float32, rows []*types.Track, highlight string, loading bool, empty func()) {
	k := &s.k
	px := libraryPadX(w)
	cur := ""
	if s.st.track != nil {
		cur = s.st.track.URI
	}
	n := len(rows)
	if loading && n > 0 {
		n++
	}
	st.Key = func(i int) any {
		if i < len(rows) {
			return trackKey(rows, i)
		}
		return "loading"
	}
	// The rows of a first frame ask for no cover (firstRows).
	ui.List(c, st, n, s.art.firstRows(st, func(i int) {
		if i >= len(rows) {
			textXS.on(ui.Text(c, "Loading…")).TextColor(theme.WithAlpha(k.MutedForeground, 0.8)).
				PaddingY(12).FillWidth().TextAlign(ui.Center)
			return
		}
		t := rows[i]
		s.trackRow(c, "row-"+t.URI, t, trackRowOpts{
			current:      cur == t.URI,
			playing:      cur == t.URI && s.st.playing,
			pending:      s.pendingPlayURI == t.URI,
			highlight:    highlight,
			onPlay:       func(uri string) { s.playURI(uri, func() error { return s.b.PlayFromLibrary(uri) }) },
			onAddToQueue: s.addToQueue,
		}, w)
	})).Grow(1).Padding(4, px+scrollGutter, 24, px).Gap(2).Children(func() {
		if n == 0 && empty != nil {
			empty()
		}
	})
}

// setLikedSongs takes the first page of Liked Songs into the pager, as its
// own first fetch would: every track on it is saved, which the library set
// learns once.
func (s *Shell) setLikedSongs(page *types.SavedTracksPage) {
	p := &s.songs
	p.tracks = p.tracks[:0]
	for _, it := range page.Items {
		p.tracks = append(p.tracks, it.Track)
	}
	p.offset, p.total = len(page.Items), page.Total
	p.loaded, p.started, p.inFlight = true, true, false
	// The seed is the first visit's fetch, already made.
	p.visible = true
	p.seq++
	p.rev++
	s.takeSavedPage(page.Items)
}

// trackKey is the key of row i in a windowed list of tracks: its URI, and,
// where a row shortly before it has the same URI, how many of those there
// are. The URI alone keeps a row its identity as the list changes around
// it. The count tells apart a track listed twice, or two with no URI at
// all, which would otherwise share one row's state: a hover lights both
// and a click fires both (aria.fm-i24e.19.48). Only rows built together
// need keys of their own, and a window never holds as many rows as this
// looks back over.
func trackKey(rows []*types.Track, i int) string {
	const lookBack = 128
	uri, n := rows[i].URI, 0
	for j := i - 1; j >= 0 && j >= i-lookBack; j-- {
		if rows[j].URI == uri {
			n++
		}
	}
	if n == 0 {
		return uri
	}
	return uri + "#" + itoa(n)
}

// skeletonRows is Skeleton.tsx's SkeletonRows: placeholder rows in the
// shape of a TrackRow while a list loads, 2 apart. Each is SkeletonRow's
// five boxes: the cover, a title bar half the text column wide over a
// third-width one at 60%, and at 40% the album bar (from md) and the
// duration bar (aria.fm-i24e.19.48).
func (s *Shell) skeletonRows(c *ui.Context, n int) {
	k := &s.k
	w, _ := c.Size()
	faint := theme.WithAlpha(k.Secondary, 0.4)
	ui.Column(c).Key("skeleton-rows").Gap(2).Children(func() {
		for i := range n {
			ui.Row(c).Key(i).PaddingX(8).PaddingY(6).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(40, 40).Shrink(0).Radius(roundSM).Background(k.Secondary)
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(6).Children(func() {
					ui.Box(c).Height(12).WidthPercent(50).Radius(roundFull).Background(k.Secondary)
					ui.Box(c).Height(10).WidthPercent(100.0 / 3).Radius(roundFull).Background(theme.WithAlpha(k.Secondary, 0.6))
				})
				if w >= bpMD {
					ui.Box(c).Size(128, 12).Shrink(0).Radius(roundFull).Background(faint)
				}
				ui.Box(c).Size(40, 12).Shrink(0).Radius(roundFull).Background(faint)
			})
		}
	})
}
