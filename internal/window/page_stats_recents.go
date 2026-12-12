package window

import (
	"errors"
	"fmt"
	"strings"
	"time"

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

// statsFeed is what the Recents tab keeps between frames.
type statsFeed struct {
	// text is the filter field, typedAt when it last changed, and sent the
	// text the feed in hand was asked for.
	text    string
	typedAt time.Time
	sent    string
	// until is where the feed begins: the plays before this instant, unix
	// milliseconds. Zero is now.
	until int64
	// pages is how many pages are asked for: one more each time the list
	// nears its end.
	pages int
	// rows are the last rows built, which stay up while the feed is read
	// again from its top.
	rows []statsRow
	list ui.ListState
	box  ui.Handle
}

// statsRow is one row of the feed: a day's heading, or a play.
type statsRow struct {
	day  string        // YYYY-MM-DD, on a heading
	sum  history.Stat  // the day's counted plays
	play *history.Play // nil on a heading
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
	f.text, f.sent, f.until, f.pages = "", "", until, 1
	f.rows = nil
	f.list.ScrollTo(0, ui.Start)
	_ = s
}

func (s *Shell) statsRecents(c *ui.Context, st *statsState, w float32) {
	f := &st.recents
	px := libraryPadX(w)
	now := c.Now()
	loc := now.Location()
	if f.pages < 1 {
		f.pages = 1
	}
	// The search waits out the typing, as Search does.
	if text := strings.TrimSpace(f.text); text != f.sent {
		if wait := searchDebounce - now.Sub(f.typedAt); wait > 0 {
			c.After(wait)
		} else {
			f.sent, f.pages = text, 1
			f.list.ScrollTo(0, ui.Start)
		}
	}

	// The pages in hand, in order: each is asked for where the one before
	// it ended.
	var (
		plays   []history.Play
		days    = map[string]history.Stat{}
		at      history.Cursor
		more    bool
		loading bool
		failed  error
	)
	for range f.pages {
		q := history.Query{
			Filter: history.Filter{ToMs: f.until, MinMsPlayed: history.CountedMs},
			Text:   f.sent, Limit: statsFeedPage, After: at,
		}
		key := st.asks(fmt.Sprintf("stats:recents:%d:%d:%d:%s", f.until, at.Ms, at.ID, f.sent))
		page, done, err := load(s, key, func(b Backend) (*history.RecentsPage, error) { return b.StatsRecents(q, loc) })
		if !done {
			loading = true
			break
		}
		if err != nil || page == nil {
			failed = err
			break
		}
		plays = append(plays, page.Plays...)
		for day, sum := range page.Days {
			days[day] = sum
		}
		if more = page.More; !more {
			break
		}
		at = page.Next
	}
	// While the first page is on its way the rows before it stay up.
	if !loading || len(plays) > 0 {
		f.rows = statsRows(plays, days, loc)
	}
	rows := f.rows
	if _, last := f.list.Visible(); more && !loading && failed == nil && last >= len(rows)-statsFeedAhead {
		f.pages++
		c.Invalidate()
	}

	// The header is the page's, above the list; the list's own first row
	// is nothing.
	head := func() { ui.Box(c.Key("stats-recents-head")) }
	tail := func() {
		ui.Column(c.Key("stats-recents-tail")).Padding(24, 0, 0, 0).Children(func() {
			switch {
			case failed != nil:
				s.emptyState(c, "stats-error", thinIcon("chart-no-axes-column", 1.25), 40,
					"Couldn't read your listening history", formatError(failed, "Could not read the history"), nil)
			case loading && len(rows) == 0:
				s.skeletonRows(c, 8)
			case loading || more:
				s.skeletonRows(c, 2)
			case len(rows) == 0 && f.sent != "":
				s.emptyState(c, "stats-no-match", thinIcon("search-x", 1.25), 40, "Nothing matches "+quoted(f.sent)+".", "", nil)
			case len(rows) == 0:
				s.emptyState(c, "stats-empty", thinIcon("chart-no-axes-column", 1.25), 40,
					"Nothing here yet.", "Play a song and it appears when it ends.", nil)
			default:
				textXS.on(ui.Text(c, "Right-click any row to remove it from your history.")).TextColor(s.k.MutedForeground)
			}
		})
	}
	key := func(i int) string {
		if r := rows[i]; r.play != nil {
			return "play-" + itoa(int(r.play.ID))
		}
		return "day-" + rows[i].day
	}
	remove := func(id int64) {
		s.removeFromHistory(id, func() {
			pages := st.recents.pages
			st.refresh(s)
			// The feed is read again as far as it had been read.
			st.recents.pages = pages
		})
	}
	s.statsFrame(c, st, w, nil, func() {
		s.statsFilter(c, f, w)
		s.statsJump(c, f, now)
	}, func() {
		s.headedList(c, &f.list, len(rows), key, head, func(i int) {
			if r := rows[i]; r.play != nil {
				s.statsPlayRow(c, rows, i, now, w, remove)
			} else {
				s.statsDayRow(c, r, i > 0, now)
			}
		}, tail).Grow(1).MinHeight(0).Padding(statsBodyTop-listGap, px+scrollGutter, 48, px).Gap(listGap)
	})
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
func (s *Shell) statsFilter(c *ui.Context, f *statsFeed, w float32) {
	before := f.text
	var cleared bool
	field := func() {
		cleared, _ = s.filterField(c, w, "stats-filter", "history-filter", "Filter history", &f.text, &f.box)
	}
	if w < bpSM {
		// Under the tabs the field is as wide as the page, as the
		// Library's is.
		ui.Column(c.Key("stats-filter-wide")).Grow(1).MinWidth(0).Children(field)
	} else {
		field()
	}
	switch {
	case cleared:
		f.typedAt = time.Time{}
	case f.text != before:
		f.typedAt = c.Now()
	}
}

// jump makes the feed begin with day's newest play and read back from it;
// a zero day is now. The filter stays as it is: the two work together.
func (f *statsFeed) jump(day time.Time) {
	f.until = 0
	if !day.IsZero() {
		f.until = dayEnd(day)
	}
	f.pages = 1
	f.list.ScrollTo(0, ui.Start)
}

// statsJump is the feed's way to a date (aria.fm-wl67.18): "Jump to a
// date" opens the calendar, and a day chosen there is where the list
// begins. The button then says where, "From Dec 5", and has beside it the
// way back to now.
func (s *Shell) statsJump(c *ui.Context, f *statsFeed, now time.Time) {
	k := &s.k
	open := s.datesOpenFor("stats-jump")
	var day time.Time
	label := "Jump to a date"
	if f.until != 0 {
		// The day that ends where the feed begins.
		day = dayNoon(time.UnixMilli(f.until - 1).In(now.Location()))
		label = "From " + dayWords(day, now)
	}
	ui.Row(c.Key("stats-jump")).Shrink(0).Height(statsControl).Radius(roundFull).BorderWidth(1).BorderColor(k.Border).
		AlignItems(ui.Stretch).Children(func() {
		b := ui.ButtonBase(c.Key("stats-jump-open")).Shrink(0).Padding(0, 14, 0, 14).Radius(roundFull).
			Justify(ui.Center).AlignItems(ui.Center).Label(label)
		ink := k.MutedForeground
		if b.Hovered() || open || !day.IsZero() {
			ink = k.Foreground
		}
		b.Children(func() { textXS.on(ui.Text(c, label)).FontFeatures("tnum").TextColor(ink).NoWrap() })
		if b.Clicked() {
			s.openDates(b, "stats-jump", false, day, day, func(day, _ time.Time) { f.jump(day) })
		}
		if day.IsZero() {
			return
		}
		// Back to now, a button of its own beside the date.
		x := ui.ButtonBase(c.Key("stats-jump-now")).Shrink(0).Width(statsControl - 4).Radius(roundFull).
			Justify(ui.Center).AlignItems(ui.Center).Label("Back to now").Tooltip("Back to now")
		ink = k.MutedForeground
		if x.Hovered() {
			ink = k.Foreground
		}
		x.Children(func() { ui.Icon(c, icon("x")).FontSize(14).TextColor(ink) })
		if x.Clicked() {
			f.jump(time.Time{})
		}
	})
}

// statsDayRow is a day's heading: its name, and what it came to.
func (s *Shell) statsDayRow(c *ui.Context, r statsRow, spaced bool, now time.Time) {
	k := &s.k
	top := float32(0)
	if spaced {
		top = 30
	}
	ui.Row(c).Margin(top, 0, 6-listGap, 0).Padding(0, 8, 8, 8).Gap(14).AlignItems(ui.Baseline).
		BorderWidth(0, 0, 1, 0).BorderColor(k.Border).Children(func() {
		textLG.on(ui.Text(c, statsDayName(r.day, now)))
		text10.on(ui.Text(c, strings.ToUpper(plural(r.sum.Count, "play")+" · "+statsListened(r.sum.Ms)))).
			LetterSpacing(0.1 * text10.px).Font(fontMono).FontFeatures("tnum").TextColor(k.MutedForeground)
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

// statsPlayRow is one play: when it began, the track, and where it was
// played from. A click plays it and what the feed shows after it, as a
// click on any track row does; its title and artists are links of their
// own; a right-click offers to remove it.
func (s *Shell) statsPlayRow(c *ui.Context, rows []statsRow, i int, now time.Time, w float32, remove func(id int64)) {
	k := &s.k
	p := rows[i].play
	t := playTrack(s, p)
	row := ui.ButtonBase(c.Key("row")).Padding(8).Radius(roundSM).Label(p.TrackName).Cursor(ui.CursorPointer)
	if row.Hovered() {
		row.Background(theme.WithAlpha(k.Secondary, 0.4))
	}
	if row.Clicked() {
		s.playTrackList(statsFeedURIs(rows, i), p.TrackRef)
	}
	// The row's menu, at the row or at one of its links.
	menu := func(el ui.Element) {
		id, tc := p.ID, *t
		s.openMenu(el, func() []menuItem {
			return append(s.trackMenu(&tc), menuSep(), menuItem{
				label: "Remove from history", icon: "trash-2", danger: true,
				onSelect: func() { remove(id) },
			})
		})
	}
	if row.RightClicked() {
		menu(row)
	}
	row.Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(14).AlignItems(ui.Center).Children(func() {
			text11.on(ui.Text(c, time.UnixMilli(p.PlayedAtMs).In(now.Location()).Format("3:04 PM"))).Width(64).Shrink(0).
				Font(fontMono).FontFeatures("tnum").TextColor(k.MutedForeground)
			lead := ui.Box(c).Size(36, 36).Shrink(0)
			lead.Children(func() {
				bmp := s.art.get(artURL(t.Album.Images, "small"))
				fade := imgFade(c, lead, bmp != nil)
				if bmp != nil {
					ui.Image(c, bmp).Size(36, 36).Fit(ui.Cover).Radius(roundSM).Opacity(fade)
				} else {
					ui.Box(c).Size(36, 36).Radius(roundSM).Background(k.Secondary)
				}
			})
			// The title and each artist are links of their own, as on every
			// other track row: the title to its album, on the track, and
			// each artist to theirs. The row around them plays
			// (aria.fm-0hrx.31).
			ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(2).Children(func() {
				if t.Album.ID == "" {
					s.rowTitle(c, p.TrackName, trackRowOpts{}, k.Foreground, false)
				} else {
					// Sized to its text, so the space beside a short title
					// still plays the row; a button keeps its size by
					// default, and this one shrinks with its cell.
					b := ui.ButtonBase(c.Key("title")).AlignSelf(ui.Start).Justify(ui.Start).MinWidth(0).Shrink(1).
						MaxWidthPercent(100).Label(p.TrackName).Tooltip(p.TrackName)
					if b.Clicked() {
						s.hintAlbum(&t.Album)
						s.hintFocusTrack(t.Album.ID, t.URI)
						s.navAlbum(t.Album.ID)
					}
					if b.RightClicked() {
						menu(b)
					}
					if b.Hovered() {
						s.warmAlbum(t.Album.ID)
					}
					b.Children(func() { s.rowTitle(c, p.TrackName, trackRowOpts{}, k.Foreground, b.Hovered()) })
				}
				s.artistLinks(c, "artists", t.Artists, k.MutedForeground, "",
					func(el ui.Element, _ *types.Artist) { menu(el) })
			})
			// Where it was played from ends the row, from sm.
			if w >= bpSM {
				textXS.on(ui.Text(c, s.statsFrom(p))).Grow(2).Basis(0).MinWidth(0).SingleLine().
					TextAlign(ui.End).TextColor(k.MutedForeground)
			}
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
