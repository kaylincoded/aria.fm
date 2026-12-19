package window

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/history"
	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// The Stats page's Recents tab (aria.fm-wl67.7), from the Recents frame of
// the canvas approved on 2026-12-11: the plays themselves, newest first,
// under their days, each with where it was played from.
//
// The frame also gave each row how the play ended ("Skipped at 0:12",
// "Outside aria.fm") and the time heard over the track's length. The owner
// cut both on 2026-12-11: a row says what was played and when, and how
// plays end belongs to the Recap's totals. With nothing on a row to say
// why it would not count, the feed lists the plays that count, thirty
// seconds or more, so a day's rows are the plays its heading counts.

// statsFeed is what the Recents tab keeps for as long as the page does.
type statsFeed struct {
	// text is the filter field, and sent the text the feed in hand was
	// asked for. immediate is that the next change of text is the page's
	// own, or a clearing, which is read at once; wait cancels the pause
	// that waits out the typing.
	text      string
	immediate bool
	wait      func()
	sent      string
	// until is where the feed begins: the plays before this instant, unix
	// milliseconds. Zero is now.
	until int64
	// pages is how many pages are asked for: one more each time the list
	// nears its end.
	pages int
	// rows are the last rows built, which stay up while the feed is read
	// again from its top, and seen the pages they were built from.
	rows []statsRow
	seen []*history.RecentsPage
	// scroll is where the list is scrolled, kept across the tab's mounts
	// (TrackScroll); box is the filter's input, kept with .Ref.
	scroll *ui.ScrollState
	box    ui.Element
}

// mount makes the feed's signals, on the main thread, once.
func (f *statsFeed) mount() {
	if f.scroll == nil {
		f.scroll = ui.NewScrollState()
	}
}

// setText puts text in the filter as the page's own change, which the
// feed reads at once.
func (f *statsFeed) setText(text string) {
	if f.text != text {
		f.immediate = true
		f.text = text
	}
}

// statsRow is one row of the feed: a day's heading, or a play.
type statsRow struct {
	day  string        // YYYY-MM-DD, on a heading
	sum  history.Stat  // the day's counted plays
	play *history.Play // nil on a heading
}

// statsFeedItem is one item of a feed's list: a row, or the list's tail.
type statsFeedItem struct {
	row  statsRow
	tail bool
}

// key names a feed item in its list.
func (it statsFeedItem) key() string {
	switch {
	case it.tail:
		return "tail"
	case it.row.play != nil:
		return "play-" + itoa(int(it.row.play.ID))
	}
	return "day-" + it.row.day
}

// statsFeedItems are rows and the tail after them, as a list shows them.
func statsFeedItems(rows []statsRow) []statsFeedItem {
	items := make([]statsFeedItem, 0, len(rows)+1)
	for _, r := range rows {
		items = append(items, statsFeedItem{row: r})
	}
	return append(items, statsFeedItem{tail: true})
}

const (
	statsFeedPage = 50
	// statsFeedAhead is how many rows from the end the list asks for more.
	statsFeedAhead = 20
	// statsFeedList is the most tracks a row hands the player: itself and
	// what the feed shows after it.
	statsFeedList = 50
)

// openRecents brings the Recents tab to the front, its feed beginning
// before until (zero: now) and its search cleared.
func (st *statsState) openRecents(s *Shell, until int64) {
	st.tab = statsTabRecents
	f := &st.recents
	f.mount()
	f.setText("")
	f.sent, f.until, f.pages = "", until, 1
	f.rows, f.seen = nil, nil
	f.scroll.ScrollTo(0, 0)
}

// statsFeedRead is the feed as far as it has been read: its rows, whether
// there is more of it, whether a page is on its way, and whether it failed.
type statsFeedRead struct {
	rows    []statsRow
	more    bool
	loading bool
	failed  error
}

// feed reads the feed's pages, beside the main thread the first time each
// is asked for. It reads the Shell, so it is called in a binding or a
// handler.
func (st *statsState) feed(s *Shell) statsFeedRead {
	f := &st.recents
	loc := s.now.Location()
	// The pages in hand, in order: each is asked for where the one before
	// it ended.
	var (
		rd    statsFeedRead
		plays []history.Play
		got   []*history.RecentsPage
		days  = map[string]history.Stat{}
		at    history.Cursor
	)
	for range max(f.pages, 1) {
		q := history.Query{
			Filter: history.Filter{ToMs: f.until, MinMsPlayed: history.CountedMs},
			Text:   f.sent, Limit: statsFeedPage, After: at,
		}
		key := st.asks(fmt.Sprintf("stats:recents:%d:%d:%d:%s", f.until, at.Ms, at.ID, f.sent))
		page, done, err := load(s, key, func(b Backend) (*history.RecentsPage, error) { return b.StatsRecents(q, loc) })
		if !done {
			rd.loading = true
			break
		}
		if err != nil || page == nil {
			rd.failed = err
			break
		}
		got = append(got, page)
		plays = append(plays, page.Plays...)
		for day, sum := range page.Days {
			days[day] = sum
		}
		if rd.more = page.More; !rd.more {
			break
		}
		at = page.Next
	}
	// While the first page is on its way the rows before it stay up. The
	// rows are built again only from pages they were not built from, so a
	// row stays the row it was.
	if (!rd.loading || len(plays) > 0) && !slices.Equal(got, f.seen) {
		f.seen, f.rows = got, statsRows(plays, days, loc)
	}
	rd.rows = f.rows
	return rd
}

// statsRecentsControls are the Recents tab's controls: its filter and its
// way to a date.
func (s *Shell) statsRecentsControls(st *statsState) {
	s.statsFilter(&st.recents)
	s.statsJump(&st.recents)
}

func (s *Shell) statsRecents(st *statsState) {
	f := &st.recents
	f.mount()
	// The search waits out the typing, as Search does; the page's own
	// change and a cleared field are read at once.
	first := true
	ui.Watch(bind(s, func() string { return strings.TrimSpace(f.text) }), func(text, _ string) {
		defer func() { first = false }()
		if f.wait != nil {
			f.wait()
			f.wait = nil
		}
		send := func() {
			f.sent, f.pages = text, 1
			f.scroll.ScrollTo(0, 0)
		}
		switch {
		case text == f.sent:
			f.immediate = false
		case f.immediate:
			f.immediate = false
			send()
			if !first {
				s.touch()
			}
		default:
			f.wait = ui.Current().After(searchDebounce, s.act(func() {
				f.wait = nil
				if strings.TrimSpace(f.text) == text {
					send()
				}
			}))
		}
	})
	ui.OnCleanup(func() {
		if f.wait != nil {
			f.wait()
			f.wait = nil
		}
	})
	k := &s.k
	now := ui.Untrack(func() time.Time { return s.now })
	items := bind(s, func() []statsFeedItem { return statsFeedItems(st.feed(s).rows) })
	const (
		tailNone = iota
		tailFailed
		tailLoading
		tailMore
		tailNoMatch
		tailEmpty
		tailHint
	)
	type tail struct {
		phase int
		words string
	}
	tailKey := bind(s, func() tail {
		rd := st.feed(s)
		switch {
		case rd.failed != nil:
			return tail{tailFailed, formatError(rd.failed, "Could not read the history")}
		case rd.loading && len(rd.rows) == 0:
			return tail{phase: tailLoading}
		case rd.loading || rd.more:
			return tail{phase: tailMore}
		case len(rd.rows) == 0 && f.sent != "":
			return tail{tailNoMatch, f.sent}
		case len(rd.rows) == 0:
			return tail{phase: tailEmpty}
		}
		return tail{phase: tailHint}
	})
	remove := func(id int64) {
		s.removeFromHistory(id, func() {
			pages := f.pages
			st.refresh(s)
			// The feed is read again as far as it had been read.
			f.pages = pages
		})
	}
	rows := func() []statsRow { return f.rows }
	list := ui.List(items, statsFeedItem.key, func(it statsFeedItem, lr ui.ListRow) {
		switch {
		case it.tail:
			ui.Column().Key("stats-recents-tail").Style(style.Padding(24, 0, 0, 0)).Children(func() {
				ui.DynamicOn(tailKey, func(t tail) {
					switch t.phase {
					case tailFailed:
						s.emptyState("stats-error", thinIcon("chart-no-axes-column", 1.25), 40,
							"Couldn't read your listening history", t.words, nil)
					case tailLoading:
						s.skeletonRows(8)
					case tailMore:
						s.skeletonRows(2)
					case tailNoMatch:
						s.emptyState("stats-no-match", thinIcon("search-x", 1.25), 40, "Nothing matches "+quoted(t.words)+".", "", nil)
					case tailEmpty:
						s.emptyState("stats-empty", thinIcon("chart-no-axes-column", 1.25), 40,
							"Nothing here yet.", "Play a song and it appears when it ends.", nil)
					case tailHint:
						textXS.on(ui.Text("Right-click any row to remove it from your history.")).Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
					}
				})
			})
		case it.row.play != nil:
			s.statsPlayRow(rows, lr, it.row.play, now, remove)
		default:
			s.statsDayRow(it.row, func() bool { return lr.Index() > 0 }, now)
		}
	})
	statsReadOn(s, list, f.scroll, statsFeedAhead, func() bool {
		rd := st.feed(s)
		return rd.more && !rd.loading && rd.failed == nil
	}, func() { f.pages++ })
	// The header is the page's, above the list.
	list.Style(style.Grow(1), style.MinHeight(0), style.Padding(s.statsPad(statsBodyTop, 48)), style.Gap(listGap))
	list.KeepOffset(statsAtTop(f.scroll))
	list.TrackScroll(f.scroll)
}

// statsRows lays plays, newest first, under a heading for each day they
// began on.
func statsRows(plays []history.Play, days map[string]history.Stat, loc *time.Location) []statsRow {
	rows := make([]statsRow, 0, len(plays)+len(days))
	day := ""
	for i := range plays {
		if d := time.UnixMilli(plays[i].PlayedAtMs).In(loc).Format(time.DateOnly); d != day {
			day = d
			rows = append(rows, statsRow{day: d, sum: days[d]})
		}
		rows = append(rows, statsRow{day: day, play: &plays[i]})
	}
	return rows
}

// statsFilter is the tab's filter: the Library's field, asking the
// history for a song, artist or album (aria.fm-wl67.21). The feed waits
// out the typing; a cleared field is read at once.
func (s *Shell) statsFilter(f *statsFeed) {
	cleared := s.act(func() {
		if f.wait != nil {
			f.wait()
			f.wait = nil
		}
		// The field has cleared the text by now: the change the feed
		// reads next is the clearing, at once.
		f.immediate = true
		if f.sent != "" {
			f.sent, f.pages = "", 1
			f.scroll.ScrollTo(0, 0)
		}
	})
	field := func() {
		s.filterField("stats-filter", "history-filter", "Filter history", &f.text, &f.box, cleared, nil)
	}
	ui.DynamicOn(s.statsSM(), func(sm bool) {
		if !sm {
			// Under the tabs the field is as wide as the page, as the
			// Library's is.
			ui.Column().Key("stats-filter-wide").Style(style.Grow(1), style.MinWidth(0)).Children(field)
			return
		}
		field()
	})
}

// jump makes the feed begin with day's newest play and read back from it;
// a zero day is now. The filter stays as it is: the two work together.
func (f *statsFeed) jump(day time.Time) {
	f.until = 0
	if !day.IsZero() {
		f.until = dayEnd(day)
	}
	f.pages = 1
	f.scroll.ScrollTo(0, 0)
}

// statsJump is the feed's way to a date (aria.fm-wl67.18): "Jump to a
// date" opens the calendar, and a day chosen there is where the list
// begins. The button then says where, "From Dec 5", and has beside it the
// way back to now.
func (s *Shell) statsJump(f *statsFeed) {
	k := &s.k
	// The day that ends where the feed begins.
	day := func() time.Time {
		if f.until == 0 {
			return time.Time{}
		}
		return dayNoon(time.UnixMilli(f.until - 1).In(s.now.Location()))
	}
	label := s.text(func() string {
		if d := day(); !d.IsZero() {
			return "From " + dayWords(d, s.now)
		}
		return "Jump to a date"
	})
	muted := s.color(func() style.Color { return k.MutedForeground })
	ui.Row().Key("stats-jump").Style(style.NoShrink(true), style.Height(statsControl), style.Radius(roundFull), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })), style.Align(style.Stretch)).Children(func() {
		var b ui.Element
		b = ui.ButtonBase().Key("stats-jump-open").Group().Style(style.NoShrink(true), style.Padding(0, 14, 0, 14), style.Radius(roundFull), style.Justify(style.Center), style.Align(style.Center)).Label(label).
			OnClick(s.act(func() {
				d := day()
				s.openDates(b, "stats-jump", false, d, d, func(day, _ time.Time) { s.act(func() { f.jump(day) })() })
			}))
		b.Children(func() {
			textXS.on(ui.Text(label)).Style(style.FontFeatures("tnum"), style.NoWrap(true),
				style.TextColor(s.color(func() style.Color {
					if s.datesOpenFor("stats-jump") || !day().IsZero() {
						return k.Foreground
					}
					return k.MutedForeground
				})),
				s.statsHover(func(k *theme.Tokens) style.Attr { return style.GroupHover(style.TextColor(k.Foreground)) }))
		})
		// Back to now, a button of its own beside the date.
		ui.Show(s.when(func() bool { return !day().IsZero() }), func() {
			ui.ButtonBase().Key("stats-jump-now").Style(style.NoShrink(true), style.Width(statsControl-4), style.Radius(roundFull), style.Justify(style.Center), style.Align(style.Center),
				style.TextColor(muted), s.statsHover(func(k *theme.Tokens) style.Attr { return style.Hover(style.TextColor(k.Foreground)) })).
				Label("Back to now").Tooltip("Back to now").
				OnClick(s.act(func() { f.jump(time.Time{}) })).
				Children(func() {
					ui.Icon(icon("x")).Style(style.FontSize(14))
				})
		})
	})
}

// statsDayRow is a day's heading: its name, and what it came to. spaced,
// a binding, is that a row stands above it.
func (s *Shell) statsDayRow(r statsRow, spaced func() bool, now time.Time) {
	k := &s.k
	ui.Row().Style(style.Margin(func() style.Edges {
		top := float32(0)
		if spaced() {
			top = 30
		}
		return style.Pad(top, 0, 6-listGap, 0)
	}), style.Padding(0, 8, 8, 8), style.Gap(14), style.Align(style.Baseline), style.BorderColor(s.color(func() style.Color { return k.Border })), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		textLG.on(ui.Text(statsDayName(r.day, now)))
		text10.on(ui.Text(strings.ToUpper(plural(r.sum.Count, "play")+" · "+statsListened(r.sum.Ms)))).
			Style(style.LetterSpacing(0.1*text10.px), style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
	})
}

// statsDayName names a day as the feed's headings do: Today, Yesterday,
// the weekday and date within the year, and the year too beyond it.
func statsDayName(day string, now time.Time) string {
	d, err := time.ParseInLocation(time.DateOnly, day, now.Location())
	if err != nil {
		return day
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch {
	case d.Equal(today):
		return "Today"
	case d.Equal(today.AddDate(0, 0, -1)):
		return "Yesterday"
	case d.Year() == now.Year():
		return d.Format("Mon, Jan 2")
	}
	return d.Format("Jan 2, 2006")
}

// statsPlayRow is one play, p, the row lr of a list of rows: when it
// began, the track, and where it was played from. A click plays it and
// what the feed shows after it, as a click on any track row does; its
// title and artists are links of their own; a right-click offers to
// remove it.
func (s *Shell) statsPlayRow(rows func() []statsRow, lr ui.ListRow, p *history.Play, now time.Time, remove func(id int64)) {
	k := &s.k
	muted := s.color(func() style.Color { return k.MutedForeground })
	track := func() *types.Track { return playTrack(s, p) }
	// The row's menu, at the row or at one of its links.
	menu := func(at ui.Point) {
		id, tc := p.ID, *track()
		s.openMenu(at, func() []menuItem {
			return append(s.trackMenu(&tc), menuSep(), menuItem{
				label: "Remove from history", icon: "trash-2", danger: true,
				onSelect: func() { remove(id) },
			})
		})
	}
	row := ui.ButtonBase().Key("row").Style(style.Padding(8), style.Radius(roundSM), style.Cursor(style.CursorPointer),
		s.statsHover(func(k *theme.Tokens) style.Attr {
			return style.Hover(style.Background(theme.WithAlpha(k.Secondary, 0.4)))
		})).
		Label(p.TrackName).
		OnClick(s.act(func() {
			s.playTrackList(statsFeedURIs(rows(), lr.Index()), p.TrackRef)
		}))
	s.onRightClick(row, menu)
	albumID := track().Album.ID
	row.Children(func() {
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(14), style.Align(style.Center)).Children(func() {
			text11.on(ui.Text(time.UnixMilli(p.PlayedAtMs).In(now.Location()).Format("3:04 PM"))).Style(style.Width(64), style.NoShrink(true), style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(muted))
			ui.Box().Style(style.Width(36), style.Height(36), style.NoShrink(true)).Children(func() {
				cover := s.text(func() string { return artURL(track().Album.Images, "small") })
				s.art.onScreenAt(cover)
				bmp := bind(s, func() *ui.Bitmap { return s.art.get(cover()) })
				ready := func() bool { return bmp() != nil }
				fade := imgFade(ready)
				ui.Show(ready, func() {
					ui.Image(func() ui.ImageSource {
						if b := bmp(); b != nil {
							return b
						}
						return nil
					}).Fit(ui.Cover).Style(style.Width(36), style.Height(36), style.Radius(roundSM), ui.LiveOpacity(fade))
				}, func() {
					ui.Box().Style(style.Width(36), style.Height(36), style.Radius(roundSM), style.Background(s.color(func() style.Color { return k.Secondary })))
				})
			})
			// The title and each artist are links of their own, as on every
			// other track row: the title to its album, on the track, and
			// each artist to theirs. The row around them plays
			// (aria.fm-0hrx.31).
			ui.Column().Style(style.Grow(3), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
				if albumID == "" {
					s.rowTitle(p.TrackName, trackRowOpts{}, s.tokenOf(&k.Foreground), false)
				} else {
					// Sized to its text, so the space beside a short title
					// still plays the row; a button keeps its size by
					// default, and this one shrinks with its cell.
					hovered := ui.NewSignal(false)
					var b ui.Element
					b = ui.ButtonBase().Key("title").Style(style.AlignSelf(style.Start), style.Justify(style.Start), style.MinWidth(0), style.NoShrink(false), style.Shrink(1), style.MaxWidth(style.Percent(
						100))).Label(p.TrackName).Tooltip(p.TrackName).
						OnClick(s.act(func() {
							t := track()
							s.hintAlbum(&t.Album)
							s.hintFocusTrack(t.Album.ID, t.URI)
							s.navAlbum(t.Album.ID)
						})).
						OnHover(func(in bool) {
							hovered.Set(in)
							if in {
								s.act(func() { s.warmAlbum(albumID) })()
							}
						})
					s.onRightClick(b, menu)
					b.Children(func() {
						ui.DynamicOn(hovered.Get, func(hover bool) {
							s.rowTitle(p.TrackName, trackRowOpts{}, s.tokenOf(&k.Foreground), hover)
						})
					})
				}
				s.artistLinks("artists", track().Artists, s.tokenOf(&k.MutedForeground), "",
					func(at ui.Point, _ *types.Artist) { menu(at) })
			})
			// Where it was played from ends the row, from sm.
			ui.Show(s.statsSM(), func() {
				textXS.on(ui.Text(s.text(func() string { return s.statsFrom(p) }))).Style(style.Grow(2), style.Basis(0), style.MinWidth(0), style.SingleLine(true), style.TextAlign(style.End), style.TextColor(muted))
			})
		})
	})
}

// playTrack is a play's track as the menus and the player take one. Its
// cover is its album's, which the album page's cache has or fetches.
func playTrack(s *Shell, p *history.Play) *types.Track {
	return statsTrack(s, &history.TopItem{
		Ref: p.TrackRef, Name: p.TrackName, Artists: p.Artists,
		AlbumRef: p.AlbumRef, AlbumName: p.AlbumName, DurationMs: p.DurationMs,
	})
}

// statsFeedURIs are the tracks a click on row i plays: its own and those
// of the rows after it, each once, up to statsFeedList.
func statsFeedURIs(rows []statsRow, i int) []string {
	var uris []string
	seen := map[string]bool{}
	for _, r := range rows[i:] {
		if r.play == nil || seen[r.play.TrackRef] {
			continue
		}
		seen[r.play.TrackRef] = true
		if uris = append(uris, r.play.TrackRef); len(uris) == statsFeedList {
			break
		}
	}
	return uris
}

// statsFrom is where a play was played from: its album, a playlist, an
// artist, the liked songs. A name the play does not carry is read from
// what the pages have already fetched, and asked for once when they have
// not; until it lands the kind stands alone.
func (s *Shell) statsFrom(p *history.Play) string {
	id := refID(p.ContextRef)
	named := func(kind, name string) string {
		if name == "" {
			return kind
		}
		return kind + " · " + name
	}
	switch p.ContextKind {
	case "album":
		if p.ContextRef == p.AlbumRef {
			return named("Album", p.AlbumName)
		}
		al, _, _ := load(s, "album:"+id, func(b Backend) (*types.Album, error) { return b.GetAlbum(id) })
		if al != nil {
			return named("Album", al.Name)
		}
		return "Album"
	case "playlist":
		pl, _, _ := load(s, "playlist:"+id, func(b Backend) (*types.Playlist, error) { return b.GetPlaylist(id) })
		if pl != nil {
			return named("Playlist", pl.Name)
		}
		return "Playlist"
	case "artist":
		for _, a := range p.Artists {
			if a.Ref == p.ContextRef {
				return named("Artist", a.Name)
			}
		}
		ar, _, _ := load(s, "artist:"+id, func(b Backend) (*types.Artist, error) { return b.GetArtist(id) })
		if ar != nil {
			return named("Artist", ar.Name)
		}
		return "Artist"
	case "collection":
		return "Liked Songs"
	}
	return ""
}

// removeFromHistory takes one play out of aria.fm's copy of the history,
// and reads the page again when it has gone. A play already gone is gone:
// the page is read again all the same, and nothing is said.
func (s *Shell) removeFromHistory(id int64, after func()) {
	epoch := s.epoch
	background(func() {
		err := s.b.RemoveFromHistory(id)
		s.update(func() {
			if s.epoch != epoch {
				return
			}
			switch {
			case err == nil:
				s.toast("Removed from your history", toastInfo, "")
			case !errors.Is(err, app.ErrNoSuchPlay):
				logQuiet("history-remove", err)
				s.toast(formatError(err, "Could not remove the play"), toastError, "")
				return
			}
			after()
		})
	})
}
