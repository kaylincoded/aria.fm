package window

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerPage("album", (*Shell).albumPage) }

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// albumState is AlbumPage's per-route state: where the list is scrolled,
// the focus-track hint it consumes, the row it still has to center, and
// the primary artist's photo the hero backdrop is drawn from.
type albumState struct {
	// list is the page's place among its rows, and scroll its offset.
	list     ui.ListState
	scroll   ui.ScrollState
	focusURI string
	// own is the page's hold on the listener's plays of the album.
	own ownPlays
	// didScroll is didScrollRef: the list is aimed once per visit, so
	// playback advancing doesn't yank it; center is the URI still waiting
	// to be centered, and aim the way there (listAim).
	didScroll bool
	center    string
	aim       listAim
	heroURL   string
	// frostView is the list's last known box, which the frost is placed by.
	frostView ui.Rect
	// rowsAt is when the rows came in over the skeleton the page showed
	// while the album was fetched (sawSkeleton): they and the header's
	// counts enter on the sections' beat from then, where they replaced it
	// in one frame (aria.fm-z7px). Zero for rows in hand as the page opens.
	sawSkeleton bool
	rowsAt      time.Time
	// restSaid keeps the second fetch's failure to one toast, as the
	// effect that toasts it runs once.
	restSaid bool
	// moreWaited is whether the page stood without the artist's other
	// releases, and moreAt when they came: "More by" fades in from then,
	// and is simply there when they were in hand as the page opened.
	moreWaited bool
	moreAt     time.Time
}

// albumPage is AlbumPage.tsx: the cover and its hero, then every track of
// the album in a panel over the backdrop.
func (s *Shell) albumPage(r route, w float32) {
	c := ui.Current()
	k := &s.k
	st := pageState(s, r, func() *albumState { return &albumState{} })
	// The hint is consumed on arrival, as takeFocusTrack does on mount; a
	// fresh one re-aims a page that has been visited before.
	if uri := s.takeFocusTrack(r.id); uri != "" {
		st.focusURI, st.didScroll = uri, false
	}
	a, done, err := load(s, "album:"+r.id, func(b Backend) (*types.Album, error) { return b.GetAlbum(r.id) })
	// peekAlbum(id) ?? peekAlbumHint(id): while the fetch is out, the hint
	// the previous page stashed paints the hero, and the rows wait as
	// skeletons (aria.fm-i24e.19.24). The tracks are the fetch's alone: the
	// TSX seeds them from the resolved entity, never from the hint.
	hinted := false
	if a == nil && !done {
		if h := s.peekHintAlbum(r.id); h != nil {
			a, hinted = h, true
		}
	}
	px := float32(16)
	if w >= bpSM {
		px = 24
	}
	// Only the full skeleton when there is nothing at all: the entity cache
	// usually has the album the moment the page opens.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a == nil {
		ui.ScrollView().Style(style.Grow(1), style.Padding(24, px+scrollGutter, 24, px)).Children(func() {
			if !done {
				s.detailSkeleton(w)
				return
			}
			s.pageFault(err, func() { s.forget("album:" + r.id); s.forget("album-rest:" + r.id) })
		})
		return
	}

	// A list or search response leaves tracks out altogether; only
	// GetAlbum's detail fetch fills them in.
	var tracks []types.Track
	if a.Tracks != nil && !hinted {
		tracks = a.Tracks.Items
	}
	// Albums over one page: the rest comes in one call, which fetches the
	// remaining pages concurrently.
	paging := false
	if a.Tracks != nil && !hinted && len(tracks) < a.Tracks.Total {
		have := len(tracks)
		rest, restDone, restErr := load(s, "album-rest:"+r.id, func(b Backend) ([]types.Track, error) {
			return b.GetAlbumTracksAll(r.id, have)
		})
		paging = !restDone
		switch {
		case restErr != nil && !st.restSaid:
			st.restSaid = true
			s.toast(formatError(restErr, ""), toastError, "")
		case restDone:
			tracks = append(append([]types.Track{}, tracks...), rest...)
		}
	}

	// The album's artists come back without images, so the backdrop photo
	// needs the full artist. Its hero is what HeroBackdrop and the frost
	// behind the rows both read (aria.fm-epux.3, aria.fm-epux.6).
	if len(a.Artists) > 0 {
		id := a.Artists[0].ID
		if ar, _, _ := load(s, "artist:"+id, func(b Backend) (*types.Artist, error) { return b.GetArtist(id) }); ar != nil {
			st.heroURL = artURL(ar.Images, "large")
			s.art.get(st.heroURL)
		}
	}
	// Sharing the artist's hero keeps the backdrop still across artist <->
	// album navigation (useRegisterHeroBackdrop).
	s.registerHero(r.key(), st.heroURL)

	cur := ""
	if s.st.track != nil {
		cur = s.st.track.URI
	}
	target := st.focusURI
	if target == "" {
		target = cur
	}
	if !st.didScroll && target != "" && slices.ContainsFunc(tracks, func(t types.Track) bool { return t.URI == target }) {
		st.didScroll, st.center = true, target
	}

	totalMs := 0
	for i := range tracks {
		totalMs += tracks[i].DurationMs
	}
	count := 0
	if a.Tracks != nil {
		count = a.Tracks.Total
	}
	if count == 0 {
		count = len(tracks)
	}

	// The row waiting to be centered, by its place among the tracks.
	st.aim.tick(st.scroll.Y)
	aimAt := -1
	if st.center != "" {
		aimAt = slices.IndexFunc(tracks, func(t types.Track) bool { return t.URI == st.center })
		if aimAt < 0 || st.aim.step(&st.scroll, &st.list, aimAt, 1, listGap) {
			st.center = ""
		}
	}

	// The page is one windowed list: the hero, a row for each track, and
	// what closes it (component_tracklist.go, aria.fm-i24e.19.9). The rows sit on
	// FrostPanel's translucent card, so track text never sits directly on
	// the hero backdrop; a list has no element around its rows to be that
	// card, so each row draws its slice of it, the frosted copy of the
	// artist's hero included (AlbumPage.tsx:301, aria.fm-i24e.19.48).
	// The listener's own plays of the album and of each of its tracks
	// (aria.fm-wl67.8).
	own, plays := s.ownOf(&st.own, c.Now(), "", a.URI, tracks)
	room := playsRoom()
	n := len(tracks)
	var tail func()
	waiting := n == 0 && !done
	if waiting {
		st.sawSkeleton = true
	} else if st.sawSkeleton && st.rowsAt.IsZero() {
		st.rowsAt = c.Now()
	}
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case waiting:
		tail = func() { s.albumPanel(st, true, true, func() { s.skeletonList(8) }) }
	case paging:
		tail = func() {
			s.albumPanel(st, n == 0, true, func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text("Loading…")).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)), style.TextAlign(style.Center), style.Padding(12, 0, 12, 0), style.AlignSelf(style.Stretch))
			})
		}
	case n == 0:
		// An album with no tracks keeps its empty card.
		tail = func() { s.albumPanel(st, true, true, func() {}) }
	}
	// The last track closes the panel unless one of those tails does, and
	// "More by" stands under the closed panel (aria.fm-0hrx.16).
	closes := tail == nil
	if closes && len(a.Artists) > 0 {
		by := &a.Artists[0]
		all, moreDone, _ := load(s, "artist:albums:"+by.ID, artistAlbums(by.ID))
		switch {
		case !moreDone:
			st.moreWaited = true
		case st.moreWaited && st.moreAt.IsZero():
			st.moreAt = c.Now()
		}
		if shown, more := moreBy(all, a, s.pageColumns(w)); len(shown) > 0 {
			tail = func() { s.moreByShelf(st, by, shown, more, w) }
		}
	}
	// Where each disc of an album of several begins.
	heads := discHeads(tracks)
	list := s.headedList(&st.list, n,
		func(i int) string { return albumRowKey(&tracks[i]) },
		func() {
			s.albumHero(a, totalMs, count, own, w, func(meta ui.Element) {
				// The counts wait for the album, as the rows do: the hint
				// knows the tracks' number but not their length, and its
				// line changed under the eye as the rows came in.
				if waiting {
					// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
					meta.Style(ui.LiveOpacity(0))
					return
				}
				sectionIn(meta, st.rowsAt, 0)
			})
		},
		func(i int) {
			t := &tracks[i]
			num := t.TrackNumber
			if num == 0 {
				num = i + 1
			}
			s.albumPanel(st, i == 0, i == n-1 && closes, func() {
				if heads != nil && heads[i] > 0 {
					s.discHeading(heads[i], i == 0)
				}
				row := ui.Column().Key("track")
				row.Children(func() {
					s.trackRow("row", t, trackRowOpts{
						trackNumber:  num,
						hideArtists:  singleArtistAlbum(a, t),
						hideAlbum:    true,
						wrapTitle:    true,
						current:      cur == t.URI,
						playing:      cur == t.URI && s.st.playing,
						pending:      s.pendingPlayURI == t.URI,
						onPlay:       func(uri string) { s.playInContext(a.URI, uri) },
						onAddToQueue: s.addToQueue,
						playsRoom:    room,
						plays:        playsOf(plays, t.URI),
					}, w)
				})
				st.aim.saw(i, aimAt, row.Bounds())
			})
		}, tail).TrackScroll(&st.scroll).Style(style.Grow(1), style.Padding(24, px+scrollGutter, 24, px))
	st.aim.view = list.Bounds()
	// The frost keeps the last box known: a page built again after a frame
	// without its list (covered, or new) has none for a frame (aria.fm-6hos).
	if st.aim.view.W > 0 {
		st.frostView = st.aim.view
	}
}

// discHeads says, for each track of an album of more than one disc, the
// disc that begins at it, and 0 where none does. An album of one disc has
// no headings, so it answers nil. A track that does not say its disc
// begins none.
func discHeads(tracks []types.Track) []int {
	if !slices.ContainsFunc(tracks, func(t types.Track) bool { return t.DiscNumber > 1 }) {
		return nil
	}
	heads := make([]int, len(tracks))
	on := 0
	for i := range tracks {
		if d := tracks[i].DiscNumber; d > 0 && d != on {
			heads[i], on = d, d
		}
	}
	return heads
}

// discHeading is the label over a disc's first track, inside that row's
// slice of the panel: the queue panel's heading, at the rows' own inset.
// The first stands under the panel's top; the others take a little air
// from the disc before.
func (s *Shell) discHeading(disc int, first bool) {
	top := float32(16)
	if first {
		top = 6
	}
	// TODO(mygo 1.0): .TextColor(theme.WithAlpha(s.k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	text10.on(ui.Text("DISC "+itoa(disc)).Key("disc")).Style(style.Padding(top, 12, 6, 12), style.LetterSpacing(1), style.TextColor(theme.WithAlpha(s.k.MutedForeground, 0.8)))
}

// moreBy is what "More by" shows of an artist's releases, which come
// newest first: one row of the albums other than a, or, of an artist with
// no other album, of the other releases. more is whether the artist's
// page has releases the row does not show. A release named as a is, under
// another id, is the same album in another market.
func moreBy(all []types.Album, a *types.Album, cols int) (shown []types.Album, more bool) {
	var albums, rest []types.Album
	for i := range all {
		o := &all[i]
		switch {
		case o.ID == a.ID || strings.EqualFold(o.Name, a.Name):
		case o.AlbumType == "single" || o.AlbumType == "compilation":
			rest = append(rest, *o)
		default:
			albums = append(albums, *o)
		}
	}
	others := len(albums) + len(rest)
	shown = albums
	if len(shown) == 0 {
		shown = rest
	}
	shown = shown[:min(len(shown), cols)]
	return shown, others > len(shown)
}

// moreByShelf is the row under an album's tracks: the artist's other
// albums as the artist page's cards, and "Show all" opening that page.
func (s *Shell) moreByShelf(st *albumState, by *types.Artist, shown []types.Album, more bool, w float32) {
	sectionFade(ui.Column().Key("more-by"), st.moreAt, 0).Style(style.Padding(40, 0, 0, 0), style.Gap(16)).Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			textLG.on(ui.Text("More by "+by.Name)).Style(style.FontWeight(300), style.SingleLine(true), style.Grow(1), style.Basis(0), style.MinWidth(0))
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if more && s.outlinePill("more-by-all", "Show all").Style(style.AlignSelf(style.Center), style.NoShrink(true)).Clicked() {
				s.hintArtist(by)
				s.navArtist(by.ID)
			}
		})
		// TODO(mygo 1.0): .Columns(s.pageColumns(w)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Columns(style.Repeat(s.pageColumns(w), style.Fr(1))), style.Gap(cardGap)).Children(func() {
			for i := range shown {
				s.artistAlbumCard("more-"+shown[i].ID, &shown[i])
			}
		})
	})
}

// albumPanel is one row's slice of the card the album's rows sit on:
// FrostPanel's p-2 panel, rounded, with its soft fill and hairline, and
// under them the part of the frosted hero that shows through this slice.
// first and last are the slices that carry its top and its bottom; the
// ones between carry gap-0.5 under their row. Fills snap to whole pixels,
// so the slices meet without a seam.
func (s *Shell) albumPanel(st *albumState, first, last bool, fn func()) {
	k := &s.k
	var top, bottom, topEdge, bottomEdge, topRound, bottomRound float32
	bottom = listGap
	if first {
		top, topEdge, topRound = 8, 1, rounded
	}
	if last {
		bottom, bottomEdge, bottomRound = 8, 1, rounded
	}
	// TODO(mygo 1.0): .Padding(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(topRound) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Card, 0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderWidth(topEdge) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(theme.WithAlpha(k.Border, 0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	panel := ui.Column().Key("panel").Style(style.Padding(top, 8, bottom, 8), style.Overflow(style.Clip), style.Background(theme.WithAlpha(k.Card, 0.4)), style.BorderColor(theme.WithAlpha(k.Border, 0.5)), style.BorderWidth(topEdge, 1, bottomEdge, 1), style.Radius(topRound, topRound, bottomRound, bottomRound))
	s.frostSlice(panel, st.heroURL, st.frostView, topRound, bottomRound)
	// Rows arriving over the skeleton enter on the sections' beat
	// (rowsAt): what the panel holds, not the panel, which stays as the
	// skeleton had it, its fill and frost whole.
	panel.Children(func() {
		sectionIn(ui.Column().Key("in"), st.rowsAt, 0).Children(fn)
	})
}

// frostSlice paints, under one slice of the album's panel, the frosted
// hero as frostPanel paints it under a panel that is one element
// (frost.go): the hero layer's own box seen through the slice, so the
// slices of a panel show one picture and it stays put as they scroll
// across it. stage is the list's box, which the hero layer is aligned to;
// top and bottom are the slice's corner radii.
func (s *Shell) frostSlice(slice ui.Element, heroURL string, stage ui.Rect, top, bottom float32) {
	c := ui.Current()
	bmp := s.art.frost(heroURL)
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	ww, wh := c.Size()
	// A slice built after the frost has loaded shows it at once (imgFade):
	// a row scrolled into view doesn't fade in again. The fade follows the
	// bitmap alone, so a frost in hand, as coming from the album's artist,
	// starts whole rather than fading in again behind a first frame with no
	// list box to place it by (aria.fm-nkch).
	fade := imgFade(slice, bmp != nil)
	if bmp == nil {
		return
	}
	// Placed from the painter, as frostPanel's: under the page's cross-fade
	// the slices paint in a layer whose painter has moved them, and the
	// frost drew off until it ended (aria.fm-nkch); with no list box yet,
	// on the page's first frames, it went missing (aria.fm-6hos).
	place := frostPlacer(bmp, stage, ww, wh)
	tint := style.RGBA(255, 255, 255, frostOpacity*fade)
	slice.Draw(func(p *ui.Painter, r ui.Rect) {
		at, ok := place(p)
		if !ok {
			return
		}
		// A clip has one radius for all four corners, so a slice round at
		// one end only is the slice's own rectangle and, inside it, a
		// rounded one that runs past its square end.
		shape := r
		switch {
		case top > 0 && bottom == 0:
			shape.H += top
		case bottom > 0 && top == 0:
			shape.Y -= bottom
			shape.H += bottom
		}
		p.Clip(r, 0, func() {
			p.Clip(shape, max(top, bottom), func() {
				p.ImageRegion(bmp, ui.Rect{}, at, ui.ImageOptions{Tint: tint})
			})
		})
	})
}

// albumHero is AlbumPage's header: the cover, the type, the name, the
// artists, the counts and Play. A right-click anywhere on it opens the
// album's menu.
func (s *Shell) albumHero(a *types.Album, totalMs, count int, own *history.Own, w float32, meta func(ui.Element)) {
	c := ui.Current()
	k := &s.k
	sm := w >= bpSM
	gap, cover := float32(16), float32(112)
	if sm {
		gap, cover = 24, 192
	}
	header := ui.Row().Key("header").Style(style.Margin(0, 0, 32, 0), style.Gap(gap), style.Align(style.Stretch))
	// The header's onContextMenu, which a right-click on the artist links
	// and on Play bubbles to as well (aria.fm-i24e.19.48).
	menu := func(el ui.Element) { s.openMenu(el, func() []menuItem { return s.albumPageMenu(a) }) }
	// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
	if header.RightClicked() {
		menu(header)
	}
	header.Children(func() {
		// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(cover), style.Height(cover), style.NoShrink(true), style.Radius(rounded), style.Overflow(style.Clip), style.Background(k.Secondary), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if bmp := s.art.sized(artURL(a.Images, "large"), cover); bmp != nil {
				ui.Image(bmp).Fit(ui.Cover).Style(style.Width(cover), style.Height(cover))
			}
		})
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8), style.Justify(style.End)).Children(func() {
			// Hero secondary text is foreground-alpha, not the muted token
			// (aria.fm-jwpx): muted-foreground is calibrated for the
			// near-black page and washes out over a light cover.
			kind := a.AlbumType
			if kind == "" {
				kind = "album"
			}
			// A release of this week, or with a birthday today, says so
			// here (aria.fm-0hrx.16).
			if note := releaseNote(a.ReleaseDate, a.ReleaseDatePrecision, c.Now()); note != "" {
				kind += " · " + note
			}
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			text10.on(ui.Text(strings.ToUpper(kind))).Style(style.LetterSpacing(1), style.TextColor(theme.WithAlpha(k.Foreground, 0.55)))
			size := text2XL
			if sm {
				size = text4XL
			}
			title := size.on(ui.Text(a.Name)).Style(style.FontWeight(300), style.LineHeight(1.25), style.MinWidth(0))
			if sm {
				// TODO(mygo 1.0): .SingleLine is an attribute now: put s.SingleLine(true) in the element's Style, given a signal or a function of the state
				title.SingleLine()
			} else {
				// TODO(mygo 1.0): .MaxLines is an attribute now: put s.MaxLines(…) in the element's Style, given a signal or a function of the state
				title.MaxLines(2)
			}
			s.heroArtists(a.Artists, w, menu)
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			meta(textXS.on(ui.Text(strings.Join(nonEmpty(
				formatReleaseDate(a.ReleaseDate, a.ReleaseDatePrecision),
				plural(count, "track"),
				fmtDetailDuration(totalMs),
			), " · "))).Style(style.TextColor(theme.WithAlpha(k.Foreground, 0.65)), style.FontFeatures("tnum")))
			// The listener's own plays of the album, in the room beside
			// the cover (aria.fm-wl67.8).
			s.ownRow(own, a.Name, s.pageWidth(w)-2*libraryPadX(w)-scrollGutter-cover-gap)
			ui.Row().Style(style.Margin(12, 0, 0, 0), style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
				if play := s.playButton(a.URI); play.RightClicked() {
					menu(play)
				}
			})
		})
	})
}

// heroArtists are a detail hero's artist links: text-sm, set in the
// foreground rather than the muted token, as the rest of the hero is. They
// wrap, as the div they are inline in does (AlbumPage.tsx:256-272): an
// album credited to several artists shows every one, on as many lines as
// it takes (aria.fm-i24e.19.39).
//
// menu opens the header's menu at a link, for a right-click on one.
func (s *Shell) heroArtists(as []types.Artist, w float32, menu func(el ui.Element)) {
	k := &s.k
	// Baseline-aligned, the comma's space a margin: see artistLinks. A name
	// and the comma after it are one item, so a line never starts with a
	// comma.
	space := spaceWidth(textSM.px)
	ui.Row().Key("hero-artists").Style(style.MinWidth(0), style.Wrap(true), style.Align(style.Baseline)).Children(func() {
		for i := range as {
			a := &as[i]
			ui.Row().Key(i).Style(style.MaxWidth(style.Percent(100)), style.Align(style.Baseline)).Children(func() {
				b := ui.ButtonBase().Key("link").Style(style.MinWidth(0), style.Shrink(1)).Label(a.Name)
				b.OnClick(func() {
					s.hintArtist(a)
					s.navArtist(a.ID)
				})
				// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
				if b.RightClicked() {
					menu(b)
				}
				ink := theme.WithAlpha(k.Foreground, 0.85)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if b.Hovered() {
					ink = k.Foreground
					s.warmArtist(a.ID)
				}
				b.Children(func() {
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					l := textSM.on(ui.Text(a.Name)).Style(style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if b.Hovered() {
						// TODO(mygo 1.0): .Underline is an attribute now: put s.Underline(true) in the element's Style, given a signal or a function of the state
						l.Underline()
					}
				})
				if i < len(as)-1 {
					// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.85)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textSM.on(ui.Text(",")).Style(style.TextColor(theme.WithAlpha(k.Foreground, 0.85)), style.NoShrink(true), style.Margin(0, space, 0, 0))
				}
			})
		}
	})
}

// playButton is the hero's Play: it starts the album or playlist in its
// own context, so the rest of it follows. It returns the button, whose
// right-click is the header's.
func (s *Shell) playButton(contextURI string) ui.Element {
	k := &s.k
	b := ui.ButtonBase().Key("play-context").Style(style.Padding(8, 16, 8, 16), style.Radius(roundFull)).
		Label("Play")
	bg := k.Primary
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		bg = theme.WithAlpha(k.Primary, 0.9)
	}
	b.OnClick(func() {
		s.playInContext(contextURI, "")
	})
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Background(bg).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if s.pendingPlayURI == contextURI {
				loaderSpin(14, k.PrimaryFg)
			} else {
				// TODO(mygo 1.0): .TextColor(k.PrimaryFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(solidIcon("play")).Style(style.FontSize(14), style.TextColor(k.PrimaryFg))
			}
			// TODO(mygo 1.0): .TextColor(k.PrimaryFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textSM.on(ui.Text("Play")).Style(style.TextColor(k.PrimaryFg))
		})
	})
	return b
}

// detailSkeleton is the hero and rows a detail page shows while it has
// nothing at all: AlbumPage's and PlaylistPage's placeholder, which are
// the same markup.
func (s *Shell) detailSkeleton(w float32) {
	k := &s.k
	gap, cover := float32(16), float32(112)
	if w >= bpSM {
		gap, cover = 24, 192
	}
	ui.Row().Style(style.Margin(0, 0, 32, 0), style.Gap(gap)).Children(func() {
		// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(cover), style.Height(cover), style.NoShrink(true), style.Radius(rounded), style.Background(k.Secondary))
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(12), style.Justify(style.End)).Children(func() {
			// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Secondary, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(80), style.Height(12), style.Radius(rounded), style.Background(theme.WithAlpha(k.Secondary, 0.6)))
			// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Height(32), style.Width(style.Percent(66)), style.Radius(rounded), style.Background(k.Secondary))
			// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Secondary, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Height(12), style.Width(style.Percent(33)), style.Radius(rounded), style.Background(theme.WithAlpha(k.Secondary, 0.6)))
		})
	})
	s.skeletonRows(10)
}

// albumRowKey is the key an album row is kept under: the track's id, or
// its URI where Spotify left the id out.
func albumRowKey(t *types.Track) string {
	if t.ID != "" {
		return "t-" + t.ID
	}
	return "u-" + t.URI
}

// singleArtistAlbum hides the artist sub-line on tracks whose artists
// exactly match the album's. Featuring artists on a single track still
// show — useful signal on a compilation.
func singleArtistAlbum(a *types.Album, t *types.Track) bool {
	if len(a.Artists) != len(t.Artists) {
		return false
	}
	ids := func(as []types.Artist) []string {
		out := make([]string, 0, len(as))
		for i := range as {
			out = append(out, as[i].ID)
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(ids(a.Artists), ids(t.Artists))
}

// fmtDetailDuration is AlbumPage's fmtAlbumDuration and PlaylistPage's
// fmtPlaylistDuration, which are the same: "1h 23m" / "42m 05s" / "48s",
// Spotify's detail-page convention rather than fmtTime's m:ss.
func fmtDetailDuration(ms int) string {
	total := max(ms, 0) / 1000
	h, m, sec := total/3600, (total%3600)/60, total%60
	switch {
	case h > 0:
		return itoa(h) + "h " + itoa(m) + "m"
	case m > 0:
		return itoa(m) + "m " + pad2(sec) + "s"
	}
	return itoa(sec) + "s"
}

func pad2(n int) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
}

// nonEmpty is the hero meta line's .filter(Boolean).
func nonEmpty(parts ...string) []string {
	out := parts[:0]
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// focusTrack is lib/hints.ts's: the row a navigation to an album means,
// which the album page centers once. The command palette's track rows set
// it (aria.fm-epux.4). It lives on contentView, not in a package var
// (aria.fm-supe.3).
type focusTrack struct{ albumID, uri string }

func (s *Shell) hintFocusTrack(albumID, uri string) { s.focus = focusTrack{albumID, uri} }

func (s *Shell) takeFocusTrack(albumID string) string {
	if s.focus.albumID == "" || s.focus.albumID != albumID {
		return ""
	}
	uri := s.focus.uri
	s.focus = focusTrack{}
	return uri
}
