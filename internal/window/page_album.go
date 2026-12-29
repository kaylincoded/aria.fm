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

// detailPhase is a detail page's state as a whole: nothing in hand yet,
// a fetch that failed with nothing in hand, or something to show. A page
// is made anew for each, and what it shows inside the last follows its
// values (aria.fm-gt8g).
type detailPhase int

const (
	detailLoading detailPhase = iota
	detailFailed
	detailLoaded
)

// detailRow is one row of a detail page's windowed list: the header, a
// track, or what closes the list. i is the track's place, -1 for the
// others. ver is what the row shows that can change under its key, a
// comparable value: when it changes the list makes the row again, which is
// how a row follows the playback, the window's breakpoint or the data
// landing, as v0.11 built every row on every frame (aria.fm-gt8g).
type detailRow struct {
	key string
	i   int
	ver any
}

// detailTrack is a track row's ver.
type detailTrack struct {
	t                         *types.Track
	current, playing, pending bool
	plays                     string
}

// trackVer is what a track row shows of the playback and of the listener's
// plays.
func (s *Shell) trackVer(t *types.Track, plays string) detailTrack {
	cur := ""
	if s.st.track != nil {
		cur = s.st.track.URI
	}
	return detailTrack{t: t, current: cur == t.URI, playing: cur == t.URI && s.st.playing, pending: s.pendingPlayURI == t.URI, plays: plays}
}

// detailList is the windowed list of the album, playlist and station
// pages, as headedList (component_tracklist.go) is: the page's header is
// its first row, the tracks follow, and whatever closes the page (the
// skeletons, "Loading…", an empty line) is its last. rows is read in a
// binding; build makes a row once, when it shows or its ver changes. The
// list keeps its scroll in st.
//
// A track row is 56 high: estimated at that, a list that has measured no
// row yet builds the rows that show and not twice as many, each asking for
// its cover (what firstRows did in v0.11, aria.fm-i24e.24).
//
// label, when set, makes it a track list of that name, its rows of i >= 0
// tracks a row's opts take their place in through at.track (aria.fm-q8sq).
func (s *Shell) detailList(st *ui.ScrollState, label string, rows func() []detailRow, build func(r detailRow, at rowAt)) *ui.ListElement[detailRow, string] {
	var to *trackOptions
	l := ui.List(rows, func(r detailRow) string { return r.key }, func(r detailRow, lr ui.ListRow) {
		// Each of a detail page's rows is something its scroll can be held
		// by (scrollanchor.go, aria.fm-gt8g.2).
		s.anchorable("detail:"+r.key, lr.Element())
		if label != "" && r.i < 0 {
			// The header and the tail are no option of a track list.
			lr.Element().Role(ui.RoleGroup)
		}
		build(r, rowAt{to: to, key: r.key, lr: lr})
	}).EstimatedRowHeight(56)
	l.TrackScroll(st)
	if label != "" {
		to = selectTracks(s, l, label, func() []string {
			rs := rows()
			ks := make([]string, len(rs))
			for i, r := range rs {
				ks[i] = r.key
			}
			return ks
		}, func(key string) bool {
			for _, r := range rows() {
				if r.key == key {
					return r.i >= 0
				}
			}
			return false
		})
	}
	return l
}

// rowAt is where a list's row is: the track list it is an option of, if
// any, under its key.
type rowAt struct {
	to  *trackOptions
	key string
	lr  ui.ListRow
}

// track makes o the options of the row of track t in its list, the
// option named for the song.
func (at rowAt) track(t *types.Track, o trackRowOpts) trackRowOpts {
	if at.to != nil {
		at.lr.Element().Label(t.Name)
		o.list, o.listKey = at.to, at.key
	}
	return o
}

// detailPadX is a detail page's px-4 sm:px-6, at the window's width.
func (s *Shell) detailPadX() style.Edges {
	px := libraryPadX(s.winW)
	return style.Pad(24, px+scrollGutter, 24, px)
}

// detailHead is the header row's ver on the album and playlist pages.
type detailHead struct {
	entity          any
	hinted, waiting bool
	// name, desc and public are a playlist's details as they stand: Edit
	// details changes them in place, under the same pointer, and the
	// header is made again for the new ones (aria.fm-gt8g).
	name, desc     string
	public         bool
	count, totalMs int
	own            *history.Own
	sm             bool
	room           int
	released       string
}

// albumState is AlbumPage's per-route state: where the list is scrolled,
// the focus-track hint it consumes, the row it still has to center, and
// the primary artist's photo the hero backdrop is drawn from.
type albumState struct {
	// scroll is the page's place among its rows, which outlives the list.
	scroll   *ui.ScrollState
	focusURI string
	// own is the page's hold on the listener's plays of the album.
	own ownPlays
	// didScroll is didScrollRef: the list is aimed once per visit, so
	// playback advancing doesn't yank it.
	didScroll bool
	heroURL   string
	// frostView is the list's last known box, which the frost is placed by.
	frostView ui.Rect
	// rowsAt is when the rows came in over the skeleton the page showed
	// while the album was fetched (sawSkeleton): they and the header's
	// counts enter on the sections' beat as they are made, for as long as
	// that beat lasts from then, where they replaced it in one frame
	// (aria.fm-z7px). Zero for rows in hand as the page opens.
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

// entering reports whether what is made now enters on the sections' beat
// begun at since: a section made while its entrance would still be
// playing plays it, as v0.11's clock had it play from since.
func entering(since time.Time) bool {
	return !since.IsZero() && ui.Current().Now().Sub(since) < sectionInDur+4*60*time.Millisecond
}

// albumData is what the album page shows as of a revision.
type albumData struct {
	a              *types.Album
	hinted, done   bool
	err            error
	tracks         []types.Track
	paging         bool
	restErr        error
	totalMs, count int
	own            *history.Own
	plays          map[string]int
	by             *types.Artist
	shown          []types.Album
	more, closes   bool
	heads          []int
	waiting        bool
	heroURL        string
	focusTarget    string
}

// albumPage is AlbumPage.tsx: the cover and its hero, then every track of
// the album in a panel over the backdrop.
func (s *Shell) albumPage(r route) {
	st := pageState(s, r, func() *albumState { return &albumState{} })
	if st.scroll == nil {
		st.scroll = ui.NewScrollState()
	}
	// The hint is consumed on arrival, as takeFocusTrack does on mount; a
	// fresh one re-aims a page that has been visited before.
	ui.Watch(bind(s, func() string {
		if s.focus.albumID == r.id {
			return s.focus.uri
		}
		return ""
	}), func(uri, _ string) {
		if uri == "" {
			return
		}
		s.takeFocusTrack(r.id)
		st.focusURI, st.didScroll = uri, false
		s.touch()
	})
	// What the page shows, read once a revision: every binding below reads
	// it, and each would read it again (aria.fm-gt8g).
	dm := ui.NewMemoFunc(bind(s, func() *albumData { return s.albumData(r, st) }), func(a, b *albumData) bool { return false })
	data := dm.Get
	// The album's artists come back without images, so the backdrop photo
	// needs the full artist. Its hero is what HeroBackdrop and the frost
	// behind the rows both read (aria.fm-epux.3, aria.fm-epux.6). Sharing
	// the artist's hero keeps the backdrop still across artist <-> album
	// navigation (useRegisterHeroBackdrop).
	ui.Watch(func() string { return data().heroURL }, func(url, _ string) {
		st.heroURL = url
		s.art.get(url)
		s.registerHero(r.key(), url)
		s.touch()
	})
	// The rest's failure, toasted once.
	ui.Watch(func() bool { return data().restErr != nil }, func(failed, _ bool) {
		if failed && !st.restSaid {
			st.restSaid = true
			s.toast(formatError(dm.Peek().restErr, ""), toastError, "")
			s.touch()
		}
	})
	ui.DynamicOn(func() detailPhase {
		d := data()
		switch {
		case d.a != nil:
			return detailLoaded
		case d.done:
			return detailFailed
		}
		return detailLoading
	}, func(ph detailPhase) {
		// Only the full skeleton when there is nothing at all: the entity
		// cache usually has the album the moment the page opens.
		switch ph {
		case detailLoading:
			ui.ScrollView().Style(style.Grow(1), style.Padding(bind(s, s.detailPadX))).Children(s.detailSkeleton)
		case detailFailed:
			ui.ScrollView().Style(style.Grow(1), style.Padding(bind(s, s.detailPadX))).Children(func() {
				s.pageFault(dm.Peek().err, s.act(func() { s.forget("album:" + r.id); s.forget("album-rest:" + r.id) }))
			})
		default:
			s.albumBody(st, dm)
		}
	})
}

// albumData reads what the album page shows: the album, the rest of its
// tracks, the artist's photo and other releases, and the listener's plays.
func (s *Shell) albumData(r route, st *albumState) *albumData {
	defer s.asking(r.slot())()
	d := &albumData{}
	a, done, err := load(s, "album:"+r.id, func(b Backend) (*types.Album, error) { return b.GetAlbum(r.id) })
	d.done, d.err = done, err
	// peekAlbum(id) ?? peekAlbumHint(id): while the fetch is out, the hint
	// the previous page stashed paints the hero, and the rows wait as
	// skeletons (aria.fm-i24e.19.24). The tracks are the fetch's alone: the
	// TSX seeds them from the resolved entity, never from the hint.
	if a == nil && !done {
		if h := s.peekHintAlbum(r.id); h != nil {
			a, d.hinted = h, true
		}
	}
	d.a = a
	if a == nil {
		return d
	}
	// A list or search response leaves tracks out altogether; only
	// GetAlbum's detail fetch fills them in.
	if a.Tracks != nil && !d.hinted {
		d.tracks = a.Tracks.Items
	}
	// Albums over one page: the rest comes in one call, which fetches the
	// remaining pages concurrently.
	if a.Tracks != nil && !d.hinted && len(d.tracks) < a.Tracks.Total {
		have := len(d.tracks)
		rest, restDone, restErr := load(s, "album-rest:"+r.id, func(b Backend) ([]types.Track, error) {
			return b.GetAlbumTracksAll(r.id, have)
		})
		d.paging = !restDone
		switch {
		case restErr != nil:
			d.restErr = restErr
		case restDone:
			d.tracks = append(append([]types.Track{}, d.tracks...), rest...)
		}
	}
	if len(a.Artists) > 0 {
		id := a.Artists[0].ID
		if ar, _, _ := load(s, "artist:"+id, func(b Backend) (*types.Artist, error) { return b.GetArtist(id) }); ar != nil {
			d.heroURL = artURL(ar.Images, "large")
		}
	}
	for i := range d.tracks {
		d.totalMs += d.tracks[i].DurationMs
	}
	if a.Tracks != nil {
		d.count = a.Tracks.Total
	}
	if d.count == 0 {
		d.count = len(d.tracks)
	}
	// The listener's own plays of the album and of each of its tracks
	// (aria.fm-wl67.8).
	d.own, d.plays = s.ownOf(&st.own, s.now, "", a.URI, d.tracks)
	n := len(d.tracks)
	d.waiting = n == 0 && !done
	// The last track closes the panel unless a tail does, and "More by"
	// stands under the closed panel (aria.fm-0hrx.16).
	d.closes = !d.waiting && !d.paging && n > 0
	if d.closes && len(a.Artists) > 0 {
		d.by = &a.Artists[0]
		all, moreDone, _ := load(s, "artist:albums:"+d.by.ID, artistAlbums(d.by.ID))
		switch {
		case !moreDone:
			st.moreWaited = true
		case st.moreWaited && st.moreAt.IsZero():
			st.moreAt = ui.Current().Now()
		}
		d.shown, d.more = moreBy(all, a, s.pageColumns())
	}
	// Where each disc of an album of several begins.
	d.heads = discHeads(d.tracks)
	if d.waiting {
		st.sawSkeleton = true
	} else if st.sawSkeleton && st.rowsAt.IsZero() {
		// Not s.now, which stands still between the listener's actions: a
		// slow album's rows were taken for ones long in (aria.fm-2g5d).
		st.rowsAt = ui.Current().Now()
	}
	// The row to center once a visit: the focus hint's, or the one playing.
	d.focusTarget = st.focusURI
	if d.focusTarget == "" && s.st.track != nil {
		d.focusTarget = s.st.track.URI
	}
	return d
}

// albumTail is the album list's last row's ver: the skeleton, "Loading…",
// an empty card, or "More by".
type albumTail struct {
	kind  string
	empty bool
	cols  int
	ids   string
	more  bool
}

// albumTrackVer is an album track row's ver: the track's, and the panel's
// slice it is (albumPanel).
type albumTrackVer struct {
	detailTrack
	first, last bool
	heroURL     string
}

// albumBody is the loaded album page: one windowed list, the hero, a row
// for each track, and what closes it (component_tracklist.go,
// aria.fm-i24e.19.9). The rows sit on FrostPanel's translucent card, so
// track text never sits directly on the hero backdrop; a list has no
// element around its rows to be that card, so each row draws its slice of
// it, the frosted copy of the artist's hero included (AlbumPage.tsx:301,
// aria.fm-i24e.19.48).
func (s *Shell) albumBody(st *albumState, dm *ui.Memo[*albumData]) {
	c := ui.Current()
	data := dm.Get
	k := &s.k
	room := playsRoom()
	var list *ui.ListElement[detailRow, string]
	stage := func() ui.Rect {
		// The frost keeps the last box known: a list not laid out yet has
		// none (aria.fm-6hos).
		if b := list.Bounds(); b.W > 0 {
			st.frostView = b
		}
		return st.frostView
	}
	rows := func() []detailRow {
		d := data()
		n := len(d.tracks)
		out := make([]detailRow, 0, n+2)
		out = append(out, detailRow{key: "head", i: -1, ver: detailHead{
			entity: d.a, hinted: d.hinted, waiting: d.waiting, count: d.count, totalMs: d.totalMs, own: d.own,
			sm: s.winW >= bpSM, room: int(s.albumOwnRoom()), released: releaseNote(d.a.ReleaseDate, d.a.ReleaseDatePrecision, s.now),
		}})
		for i := range d.tracks {
			t := &d.tracks[i]
			out = append(out, detailRow{key: albumRowKey(t), i: i, ver: albumTrackVer{
				detailTrack: s.trackVer(t, playsOf(d.plays, t.URI)),
				first:       i == 0, last: i == n-1 && d.closes, heroURL: st.heroURL,
			}})
		}
		switch {
		case d.waiting:
			out = append(out, detailRow{key: "tail", i: -1, ver: albumTail{kind: "skeleton"}})
		case d.paging:
			out = append(out, detailRow{key: "tail", i: -1, ver: albumTail{kind: "loading", empty: n == 0}})
		case n == 0:
			// An album with no tracks keeps its empty card.
			out = append(out, detailRow{key: "tail", i: -1, ver: albumTail{kind: "empty"}})
		case d.closes && len(d.shown) > 0:
			ids := make([]string, len(d.shown))
			for i := range d.shown {
				ids[i] = d.shown[i].ID
			}
			out = append(out, detailRow{key: "tail", i: -1, ver: albumTail{kind: "more", cols: s.pageColumns(), ids: strings.Join(ids, ","), more: d.more}})
		}
		return out
	}
	list = s.detailList(st.scroll, albumListLabel, bind(s, rows), func(row detailRow, at rowAt) {
		d := dm.Peek()
		switch {
		case row.key == "head":
			s.albumHero(d.a, d.totalMs, d.count, d.own, func(meta ui.Element) {
				// The counts wait for the album, as the rows do: the hint
				// knows the tracks' number but not their length, and its
				// line changed under the eye as the rows came in.
				switch {
				case d.waiting:
					meta.Style(ui.LiveOpacity(float32(0)))
				case entering(st.rowsAt):
					meta.Style(sectionIn(0))
				}
			})
		case row.i >= 0:
			i := row.i
			t := &d.tracks[i]
			num := t.TrackNumber
			if num == 0 {
				num = i + 1
			}
			v := row.ver.(albumTrackVer)
			heads, a := d.heads, d.a
			s.albumPanel(st, stage, v.first, v.last, func() {
				if heads != nil && heads[i] > 0 {
					s.discHeading(heads[i], i == 0)
				}
				ui.Column().Key("track").Children(func() {
					s.trackRow("row", t, at.track(t, trackRowOpts{
						trackNumber:  num,
						hideArtists:  singleArtistAlbum(a, t),
						hideAlbum:    true,
						wrapTitle:    true,
						current:      fixed(v.current),
						playing:      fixed(v.playing),
						pending:      fixed(v.pending),
						onPlay:       func(uri string) { s.playInContext(a.URI, uri) },
						onAddToQueue: s.addToQueue,
						playsRoom:    room,
						plays:        fixed(v.plays),
					}))
				})
			})
		default:
			switch v := row.ver.(albumTail); v.kind {
			case "skeleton":
				s.albumPanel(st, stage, true, true, func() { s.skeletonList(8) })
			case "loading":
				s.albumPanel(st, stage, v.empty, true, func() {
					textXS.on(ui.Text("Loading…")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })), style.TextAlign(style.Center), style.Padding(12, 0, 12, 0), style.AlignSelf(style.Stretch))
				})
			case "empty":
				s.albumPanel(st, stage, true, true, func() {})
			case "more":
				s.moreByShelf(st, d.by, d.shown, d.more)
			}
		}
	})
	list.Style(style.Grow(1), style.Padding(bind(s, s.detailPadX)))
	// The row waiting to be centered, once a visit, so playback advancing
	// doesn't yank the list: the list glides to it and lands on it as rows
	// come and go on the way, which listAim did by hand in v0.11
	// (aria.fm-gt8g).
	ui.Watch(func() int {
		d := data()
		if st.didScroll || d.focusTarget == "" {
			return -1
		}
		return slices.IndexFunc(d.tracks, func(t types.Track) bool { return t.URI == d.focusTarget })
	}, func(i, _ int) {
		if i < 0 || st.didScroll {
			return
		}
		st.didScroll = true
		// Once the list holds the rows and has laid out what shows. Asked
		// in the revision the tracks came in, the list still held the hero
		// and the skeleton, and a glide measures the rows above its target
		// by the heights it last knew at each place: row 1 was the
		// skeleton, 470 tall, so a row near the top was aimed at 484 down
		// and the page landed scrolled (aria.fm-gt8g). A row the list has
		// laid out is centered by the boxes as they now are, at once,
		// which leaves the list at its top when the row is already above
		// the middle, as v0.11's aim (listAim) did; one further down is
		// glided to after a few frames, the list correcting its estimate
		// as it goes.
		tries := 0
		var aim func()
		aim = func() {
			first, last := list.Visible()
			shown := first <= 1+i && 1+i <= last
			if tries++; !shown && tries < 4 {
				c.After(16*time.Millisecond, aim)
				return
			}
			if shown || reduceMotion() {
				list.ScrollTo(1+i, style.Center)
				return
			}
			list.ScrollTo(1+i, style.Center, ui.Smooth)
		}
		c.After(16*time.Millisecond, aim)
	})
}

// albumOwnRoom is the room beside the cover the listener's plays have
// (ownRow): the page's width less its padding, the cover and the gap.
func (s *Shell) albumOwnRoom() float32 {
	gap, cover := float32(16), float32(112)
	if s.winW >= bpSM {
		gap, cover = 24, 192
	}
	return s.pageWidth() - 2*libraryPadX(s.winW) - scrollGutter - cover - gap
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
	k := &s.k
	text10.on(ui.Text("DISC "+itoa(disc)).Key("disc")).Style(style.Padding(top, 12, 6, 12), style.LetterSpacing(1), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })))
}

// moreByShelf is the row under an album's tracks: the artist's other
// albums as the artist page's cards, and "Show all" opening that page. It
// fades in when the releases came after the page opened.
func (s *Shell) moreByShelf(st *albumState, by *types.Artist, shown []types.Album, more bool) {
	fade := style.Of()
	if entering(st.moreAt) {
		fade = sectionFade(0)
	}
	cols := s.pageColumns()
	ui.Column().Key("more-by").Style(fade, style.Padding(40, 0, 0, 0), style.Gap(16)).Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			textLG.on(ui.Text("More by "+by.Name)).Style(style.FontWeight(300), style.SingleLine(true), style.Grow(1), style.Basis(0), style.MinWidth(0))
			if more {
				s.outlinePill("more-by-all", "Show all").Style(style.AlignSelf(style.Center), style.NoShrink(true)).OnClick(s.act(func() {
					s.hintArtist(by)
					s.navArtist(by.ID)
				}))
			}
		})
		ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(cardGap)).Children(func() {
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
// so the slices meet without a seam. stage is the list's box.
func (s *Shell) albumPanel(st *albumState, stage func() ui.Rect, first, last bool, fn func()) {
	// Rows arriving over the skeleton enter on the sections' beat
	// (rowsAt): what the panel holds, not the panel, which stays as the
	// skeleton had it, its fill and frost whole.
	in := style.Of()
	if entering(st.rowsAt) {
		in = sectionIn(0)
	}
	s.panelSlice(st.heroURL, stage, first, last, in, fn)
}

// panelSlice is albumPanel over any page's hero; in is how what it holds
// enters.
func (s *Shell) panelSlice(heroURL string, stage func() ui.Rect, first, last bool, in style.Attr, fn func()) {
	k := &s.k
	var top, bottom, topEdge, bottomEdge, topRound, bottomRound float32
	bottom = listGap
	if first {
		top, topEdge, topRound = 8, 1, rounded
	}
	if last {
		bottom, bottomEdge, bottomRound = 8, 1, rounded
	}
	panel := ui.Column().Key("panel").Style(style.Padding(top, 8, bottom, 8), style.Overflow(style.Clip),
		style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Card, 0.4) })),
		style.BorderColor(s.color(func() style.Color { return theme.WithAlpha(k.Border, 0.5) })),
		style.BorderWidth(topEdge, 1, bottomEdge, 1), style.Radius(topRound, topRound, bottomRound, bottomRound))
	s.frostSlice(panel, heroURL, stage, topRound, bottomRound)
	panel.Children(func() {
		ui.Column().Key("in").Style(in).Children(fn)
	})
}

// frostSlice paints, under one slice of the album's panel, the frosted
// hero as frostPanel paints it under a panel that is one element
// (frost.go): the hero layer's own box seen through the slice, so the
// slices of a panel show one picture and it stays put as they scroll
// across it. stage is the list's box, which the hero layer is aligned to,
// read as the slice paints; top and bottom are the slice's corner radii.
func (s *Shell) frostSlice(slice ui.Element, heroURL string, stage func() ui.Rect, top, bottom float32) {
	size := ui.Current().Size()
	// A slice made after the frost has loaded shows it at once (imgFade):
	// a row scrolled into view doesn't fade in again. The fade follows the
	// bitmap alone, so a frost in hand, as coming from the album's artist,
	// starts whole rather than fading in again behind a first frame with no
	// list box to place it by (aria.fm-nkch).
	fade := imgFade(bind(s, func() bool { return s.art.frost(heroURL) != nil }))
	// The painting reads the fade and the bitmap: each step of the fade
	// paints the slice again.
	ui.Watch(fade.Get, func(float32, float32) { slice.Repaint() })
	// Placed from the painter, as frostPanel's: under the page's cross-fade
	// the slices paint in a layer whose painter has moved them, and the
	// frost drew off until it ended (aria.fm-nkch); with no list box yet,
	// on the page's first frames, it went missing (aria.fm-6hos).
	slice.Draw(func(p *ui.Painter, r ui.Rect) {
		bmp := s.art.frost(heroURL)
		if bmp == nil {
			return
		}
		win := size.Peek()
		at, ok := frostPlacer(bmp, stage(), win.Width, win.Height)(p)
		if !ok {
			return
		}
		tint := style.RGBA(255, 255, 255, frostOpacity*fade.Peek())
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

// pageArt shows the artwork at url, sized for a box side DIPs a side and
// filling it as fill says, once it is in hand, and none, if given, until
// then: the artwork's arrival is a revision, which brings it in
// (aria.fm-gt8g).
func (s *Shell) pageArt(url string, side func() float32, fill style.Attr, none ...func()) {
	s.art.onScreen(url)
	bmp := bind(s, func() *ui.Bitmap { return s.art.sized(url, side()) })
	ui.Show(func() bool { return bmp() != nil }, func() {
		ui.Image(func() ui.ImageSource {
			if b := bmp(); b != nil {
				return b
			}
			return nil
		}).Fit(ui.Cover).Style(fill)
	}, none...)
}

// albumHero is AlbumPage's header: the cover, the type, the name, the
// artists, the counts and Play. A right-click anywhere on it opens the
// album's menu. It is made for the window's breakpoint and the album's
// values as they stand; the list makes it again when they change.
func (s *Shell) albumHero(a *types.Album, totalMs, count int, own *history.Own, meta func(ui.Element)) {
	k := &s.k
	sm := s.winW >= bpSM
	gap, cover := float32(16), float32(112)
	if sm {
		gap, cover = 24, 192
	}
	header := ui.Row().Key("header").Style(style.Margin(0, 0, 32, 0), style.Gap(gap), style.Align(style.Stretch))
	// The header's onContextMenu, which a right-click on the artist links
	// and on Play bubbles to as well (aria.fm-i24e.19.48).
	menu := func(at ui.Point) { s.openMenu(at, func() []menuItem { return s.albumPageMenu(a) }) }
	s.onRightClick(header, menu)
	header.Children(func() {
		ui.Box().Style(style.Width(cover), style.Height(cover), style.NoShrink(true), style.Radius(rounded), style.Overflow(style.Clip),
			style.Background(s.color(func() style.Color { return k.Secondary })),
			style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Children(func() {
			s.pageArt(artURL(a.Images, "large"), func() float32 { return cover }, style.Of(style.Width(cover), style.Height(cover)))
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
			if note := releaseNote(a.ReleaseDate, a.ReleaseDatePrecision, s.now); note != "" {
				kind += " · " + note
			}
			text10.on(ui.Text(strings.ToUpper(kind))).Style(style.LetterSpacing(1), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.55) })))
			size := text2XL
			lines := style.MaxLines(2)
			if sm {
				size, lines = text4XL, style.SingleLine(true)
			}
			size.on(ui.Text(a.Name)).Style(style.FontWeight(300), style.LineHeight(1.25), style.MinWidth(0), lines)
			s.heroArtists(a.Artists, menu)
			meta(textXS.on(ui.Text(strings.Join(nonEmpty(
				formatReleaseDate(a.ReleaseDate, a.ReleaseDatePrecision),
				plural(count, "track"),
				fmtDetailDuration(totalMs),
			), " · "))).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.65) })), style.FontFeatures("tnum")))
			// The listener's own plays of the album, in the room beside
			// the cover (aria.fm-wl67.8).
			s.ownRow(fixed(own), a.Name, bind(s, s.albumOwnRoom))
			ui.Row().Style(style.Margin(12, 0, 0, 0), style.Gap(8), style.Align(style.Center)).Children(func() {
				play := s.playButton(a.URI)
				s.onRightClick(play, menu)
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
func (s *Shell) heroArtists(as []types.Artist, menu func(at ui.Point)) {
	k := &s.k
	// Baseline-aligned, the comma's space a margin: see artistLinks. A name
	// and the comma after it are one item, so a line never starts with a
	// comma.
	space := spaceWidth(textSM.px)
	ui.Row().Key("hero-artists").Style(style.MinWidth(0), style.Wrap(true), style.Align(style.Baseline)).Children(func() {
		for i := range as {
			a := &as[i]
			ui.Row().Key(i).Style(style.MaxWidth(style.Percent(100)), style.Align(style.Baseline)).Children(func() {
				b := ui.ButtonBase().Key("link").Group().Style(style.MinWidth(0), style.Shrink(1)).Label(a.Name)
				b.OnClick(s.act(func() {
					s.hintArtist(a)
					s.navArtist(a.ID)
				}))
				s.onRightClick(b, menu)
				// Under the pointer the link warms the artist's page, once
				// as it comes (warm.go).
				b.OnHover(func(in bool) {
					if in {
						s.warmArtist(a.ID)
					}
				})
				b.Children(func() {
					// The ink and the underline under the pointer are states
					// of the label's style, following the link as its group.
					textSM.on(ui.Text(a.Name)).Style(style.SingleLine(true), style.MinWidth(0),
						style.Dynamic(bind(s, func() style.Attr {
							return style.Of(style.TextColor(theme.WithAlpha(k.Foreground, 0.85)), style.GroupHover(style.TextColor(k.Foreground), style.Underline(true)))
						})))
				})
				if i < len(as)-1 {
					textSM.on(ui.Text(",")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.85) })), style.NoShrink(true), style.Margin(0, space, 0, 0))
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
	return ui.ButtonBase().Key("play-context").Style(style.Padding(8, 16, 8, 16), style.Radius(roundFull),
		s.libFill(func() style.Color { return k.Primary }, func() style.Color { return theme.WithAlpha(k.Primary, 0.9) })).
		Label("Play").
		OnClick(s.act(func() { s.playInContext(contextURI, "") })).
		Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Show(s.when(func() bool { return s.pendingPlayURI == contextURI }), func() {
					loaderSpin(14, k.PrimaryFg)
				}, func() {
					ui.Icon(solidIcon("play")).Style(style.FontSize(14), style.TextColor(s.color(func() style.Color { return k.PrimaryFg })))
				})
				textSM.on(ui.Text("Play")).Style(style.TextColor(s.color(func() style.Color { return k.PrimaryFg })))
			})
		})
}

// detailSkeleton is the hero and rows a detail page shows while it has
// nothing at all: AlbumPage's and PlaylistPage's placeholder, which are
// the same markup.
func (s *Shell) detailSkeleton() {
	k := &s.k
	sm := s.when(func() bool { return s.winW >= bpSM })
	cover := func() float32 {
		if sm() {
			return 192
		}
		return 112
	}
	full := s.color(func() style.Color { return k.Secondary })
	soft := s.color(func() style.Color { return theme.WithAlpha(k.Secondary, 0.6) })
	ui.Row().Style(style.Margin(0, 0, 32, 0), style.Gap(func() float32 {
		if sm() {
			return 24
		}
		return 16
	})).Children(func() {
		ui.Box().Style(style.Width(cover), style.Height(cover), style.NoShrink(true), style.Radius(rounded), style.Background(full))
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(12), style.Justify(style.End)).Children(func() {
			ui.Box().Style(style.Width(80), style.Height(12), style.Radius(rounded), style.Background(soft))
			ui.Box().Style(style.Height(32), style.Width(style.Percent(66)), style.Radius(rounded), style.Background(full))
			ui.Box().Style(style.Height(12), style.Width(style.Percent(33)), style.Radius(rounded), style.Background(soft))
		})
	})
	s.skeletonRows(10)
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
