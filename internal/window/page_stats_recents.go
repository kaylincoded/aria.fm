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
	// text is the Find field, typedAt when it last changed, and sent the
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

	head := func() {
		ui.Column(c.Key("stats-recents-head")).Padding(0, 0, 36-listGap, 0).Children(func() {
			s.statsHeader(c, st, func() { s.statsFind(c, f) })
		})
	}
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
	s.headedList(c, &f.list, len(rows), key, head, func(i int) {
		if r := rows[i]; r.play != nil {
			s.statsPlayRow(c, st, rows, i, now, w)
		} else {
			s.statsDayRow(c, r, i > 0, now)
		}
	}, tail).Grow(1).MinHeight(0).Padding(24, px+scrollGutter, 48, px).Gap(listGap)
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

// statsFind is the tab's search field.
func (s *Shell) statsFind(c *ui.Context, f *statsFeed) {
	k := &s.k
	border := k.Border
	if f.box.Focused(c) {
		border = theme.WithAlpha(k.MutedForeground, 0.4)
	}
	ui.Row(c.Key("stats-find")).Shrink(0).Height(40).PaddingX(14).Gap(10).Radius(roundMD).BorderWidth(1).
		BorderColor(border).AlignItems(ui.Center).Children(func() {
		text13.on(ui.Text(c, "Find")).TextColor(k.MutedForeground)
		before := f.text
		in := text13.on(ui.TextInput(c.Key("find"), &f.text).Placeholder("a song, artist or album").Label("Find in your history")).
			Width(220).Background(ui.Color{}).BorderWidth(0).Padding(0).Bind(&f.box)
		if f.text != before {
			f.typedAt = c.Now()
		}
		if in.Shortcut(0, ui.KeyEscape) && f.text != "" {
			f.text, f.typedAt = "", time.Time{}
		}
		if f.text != "" && s.glyphPad(c, "clear-find", "x", "Clear", 13, 0, k.MutedForeground).Clicked() {
			f.text, f.typedAt = "", time.Time{}
			f.box.Focus(c)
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
// played from. A click plays it and
// what the feed shows after it; a right-click offers to remove it.
func (s *Shell) statsPlayRow(c *ui.Context, st *statsState, rows []statsRow, i int, now time.Time, w float32) {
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
	if row.RightClicked() {
		id, tc := p.ID, *t
		s.openMenu(row, func() []menuItem {
			return append(s.trackMenu(&tc), menuSep(), menuItem{
				label: "Remove from history", icon: "trash-2", danger: true,
				onSelect: func() { s.removeFromHistory(st, id) },
			})
		})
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
			ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(2).Children(func() {
				textSM.on(ui.Text(c, p.TrackName)).SingleLine().MinWidth(0)
				textXS.on(ui.Text(c, artistNames(t.Artists))).TextColor(k.MutedForeground).SingleLine().MinWidth(0)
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
func (s *Shell) removeFromHistory(st *statsState, id int64) {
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
			pages := st.recents.pages
			st.refresh(s)
			// The feed is read again as far as it had been read.
			st.recents.pages = pages
		})
	})
}
