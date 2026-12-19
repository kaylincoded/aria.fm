package window

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// The Stats page's Recap tab (aria.fm-wl67.9), after the Recap frame of the
// canvas approved on 2026-12-11: one week, month or year in a sentence, its
// totals, what was on top of it, how it went day by day, and the artists
// that were new in it.
//
// One card of that frame is not here. "Only aria.fm knows" (how many songs
// were finished, what was skipped fastest, the longest sitting, where plays
// came from) was cut by the owner on 2026-12-11, with the two columns of
// Recents that said how a play ended; the chart has the row to itself.

// statsRecapState is what the Recap tab keeps between frames.
type statsRecapState struct {
	kind history.PeriodKind
	// back is how many periods before the running one is shown.
	back int
	// shown is the last Recap that arrived and of the period it is of: it
	// stays up, under its own period's words, while the next one loads.
	shown *history.Recap
	of    history.Period
	// newAll is whether New to you shows every new artist, not a row.
	newAll bool
}

// statsKinds are the lengths a Recap can be of, in order.
var statsKinds = []struct {
	kind  history.PeriodKind
	label string
	// one is the period as a noun, and quiet what an empty one says.
	one string
}{
	{history.Week, "Week", "week"},
	{history.Month, "Month", "month"},
	{history.Year, "Year", "year"},
}

// statsTopMin is the narrowest a card of the three tops is beside the
// others: its picture and a name.
const statsTopMin = 260

// statsNewMin is the narrowest a picture of New to you is: smaller than a
// card, so a wide window holds a row of them and their names in its
// height (aria.fm-9y11; a page column each made them 240 across at 1689).
const statsNewMin = 140

func (s *Shell) statsRecap(st *statsState, w float32) {
	c := ui.Current()
	rs := &st.recap
	px := libraryPadX(w)
	// The listener's calendar is the clock's own zone, and its weeks
	// begin on Monday, as the Overview's weekdays do.
	today := c.Now()
	p := history.PeriodAt(rs.kind, today, today.Location(), time.Monday)
	for range rs.back {
		p = p.Prev()
	}
	// The day is in the key: a page left open past midnight asks again.
	key := st.asks(fmt.Sprintf("stats:recap:%d:%d:%s", rs.kind, rs.back, today.Format(time.DateOnly)))
	q := history.RecapQuery{Period: p, Now: today, Tracks: statsTopTracks, New: statsCards}
	got, done, err := load(s, key, func(b Backend) (*history.Recap, error) { return b.StatsRecap(q) })
	if done && err == nil && got != nil {
		rs.shown, rs.of = got, p
	}
	r, of := rs.shown, rs.of

	var tracks []history.TopItem
	if r != nil {
		tracks = r.Tracks
	}
	s.statsFrame(st, w, func() { s.statsPlayButton(tracks) }, func() {
		s.statsGroup("recap-kind", func() {
			for _, kd := range statsKinds {
				if s.statsChoice(w, "kind-"+kd.one, kd.label, rs.kind == kd.kind) {
					rs.kind, rs.back = kd.kind, 0
				}
			}
		})
		s.statsStepper(rs, p, r)
	}, func() {
		ui.ScrollView().Key("stats-recap-scroll").Style(style.Grow(1), style.MinHeight(0), style.Padding(statsBodyTop, px+scrollGutter, 48, px)).Children(func() {
			ui.Column().Key("stats").Style(style.Gap(40)).Children(func() {
				switch {
				case r == nil && done && err != nil:
					s.emptyState("stats-error", thinIcon("chart-no-axes-column", 1.25), 40,
						"Couldn't read your listening history", formatError(err, "Could not read the history"), nil)
				case r == nil:
					s.skeletonRows(8)
				case r.Held == 0:
					s.emptyState("stats-empty", thinIcon("chart-no-axes-column", 1.25), 40,
						"Nothing here yet.", "Play a song and it appears when it ends.", nil)
				case r.Totals.Count == 0:
					s.emptyState("stats-quiet", thinIcon("chart-no-axes-column", 1.25), 40,
						statsQuiet(r, of), "Earlier "+statsKinds[of.Kind].one+"s may have more.", nil)
				default:
					s.statsRecapBody(rs, r, of, w)
				}
			})
		})
	})
}

// statsStepper is the period shown, between the way to the one before it
// and the way to the one after. Nothing is after the running period, and
// nothing before the one the oldest play is in. The period's name has one
// width, so the two buttons stay where they are as it changes.
func (s *Shell) statsStepper(rs *statsRecapState, p history.Period, r *history.Recap) {
	step := func(key, label, glyph string, off bool) bool {
		return s.statsStep(key, label, glyph, statsControl, off)
	}
	ui.Row().Key("stats-stepper").Style(style.NoShrink(true), style.Gap(6), style.Align(style.Center)).Children(func() {
		first := r == nil || r.Held == 0 || p.Start.UnixMilli() <= r.FirstMs
		if step("earlier", "Earlier", "chevron-left", first) {
			rs.back++
		}
		textLG.on(ui.Text(statsPeriodName(p, true))).Style(style.Width(200), style.NoShrink(true), style.TextAlign(style.Center), style.FontFeatures("tnum"), style.SingleLine(true))
		if step("later", "Later", "chevron-right", rs.back == 0) {
			rs.back--
		}
	})
}

// statsRecapBody is the tab under its header.
func (s *Shell) statsRecapBody(rs *statsRecapState, r *history.Recap, p history.Period, w float32) {
	lead := textSize{30, 39}
	if w < bpMD {
		lead = textSize{22, 30}
	}
	lead.on(ui.Text(statsLead(r, p)).Key("stats-lead")).Style(style.FontWeight(300), style.MaxWidth(880), style.FontFeatures("tnum"))

	before := statsBefore(r, p)
	moved := func(label string, now, was int64) statsTotal {
		cell := statsTotal{label: label, value: now, rest: before}
		if change, ok := history.Change(now, was); ok {
			cell.word = statsChange(change)
			cell.strong = change > 0
		}
		return cell
	}
	first := func(label string, now, n int) statsTotal {
		cell := statsTotal{label: label, value: int64(now), rest: " for the first time"}
		if n > 0 {
			cell.word = comma(n)
		}
		return cell
	}
	s.statsBand("stats-recap-totals", w, []statsTotal{
		moved("Minutes", r.Totals.Ms/60_000, r.Previous.Ms/60_000),
		moved("Plays", int64(r.Totals.Count), int64(r.Previous.Count)),
		first("Tracks", r.Totals.Tracks, r.Firsts.Tracks),
		first("Artists", r.Totals.Artists, r.Firsts.Artists),
	}, []int{2, 2})

	s.statsTops(r, w)

	s.statsRecapChart(r, p)

	s.statsNewToYou(rs, r, w)
}

// statsNewToYou is the artists heard for the first time in the period: a
// row of them, and with more than a row "Show all", which opens the rest
// in place and turns to "Show less" (aria.fm-9y11).
func (s *Shell) statsNewToYou(rs *statsRecapState, r *history.Recap, w float32) {
	k := &s.k
	if len(r.New) == 0 {
		return
	}
	room := s.pageWidth(w) - 2*libraryPadX(w) - scrollGutter
	cols := max(s.statsColumns(w), int((room+statsRowGap)/(statsNewMin+statsRowGap)))
	shown := min(len(r.New), cols)
	if rs.newAll {
		shown = len(r.New)
	}
	ui.Column().Key("stats-section-new").Style(style.Gap(14)).Children(func() {
		ui.Row().Key("stats-new-heading").Style(style.Gap(16), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			textLG.on(ui.RichText(func() {
				ui.Text("New to you").Style(style.TextColor(k.Foreground))
				ui.Text(" · " + plural(r.Firsts.Artists, "artist") + " you had not played before").Style(style.TextColor(k.MutedForeground))
			})).Style(style.FontFeatures("tnum"), style.MinWidth(0))
			if len(r.New) <= cols {
				return
			}
			words, label := "Show all "+comma(len(r.New)), "Show all "+comma(len(r.New))+" new artists"
			if rs.newAll {
				words, label = "Show less", "Show less"
			}
			b := ui.ButtonBase().Key("stats-new-all").Style(style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(label)
			ink := k.MutedForeground
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() {
				ink = k.Foreground
			}
			// TODO(mygo 1.0): this handler changes rs.newAll, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			b.OnClick(func() {
				rs.newAll = !rs.newAll
			})
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				text13.on(ui.Text(words)).Style(style.FontFeatures("tnum"), style.TextColor(ink), style.NoWrap(true))
			})
		})
		ui.Column().Key("stats-new-rows").Style(style.Gap(statsRowGap)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for row := 0; row*cols < shown; row++ {
				from := row * cols
				s.statsCardRow("stats-new-"+itoa(row), cols, min(cols, shown-from), func(i int) {
					it := &r.New[from+i]
					s.statsArtist("stats-new-"+itoa(from+i), it, func() {
						textSM.on(ui.Text(it.Name)).Style(style.Margin(10, 0, 0, 0), style.SingleLine(true), style.MinWidth(0))
					})
				})
			}
		})
	})
}

// statsTops are the period's first artist, track and album, each with its
// picture, its plays and how long they lasted. The artist and the album
// open their pages; the track plays, and the period's top tracks after it.
// They stand abreast where each has statsTopMin, and under each other below.
func (s *Shell) statsTops(r *history.Recap, w float32) {
	const gap = 12
	type top struct {
		label string
		it    *history.TopItem
		draw  func(label string, it *history.TopItem, side float32)
	}
	var tops []top
	if len(r.Artists) > 0 {
		tops = append(tops, top{"Top artist", &r.Artists[0], s.statsTopArtist})
	}
	if len(r.Tracks) > 0 {
		tracks := r.Tracks
		tops = append(tops, top{"Top track", &r.Tracks[0], func(label string, it *history.TopItem, side float32) {
			s.statsTopTrack(label, it, tracks, side)
		}})
	}
	if len(r.Albums) > 0 {
		tops = append(tops, top{"Top album", &r.Albums[0], s.statsTopAlbum})
	}
	if len(tops) == 0 {
		return
	}
	inner := s.pageWidth(w) - 2*libraryPadX(w) - scrollGutter
	side := float32(96)
	if w < bpSM {
		side = 64
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if n := float32(len(tops)); inner >= n*statsTopMin+(n-1)*gap {
		ui.Row().Key("stats-tops").Style(style.Gap(gap), style.Align(style.Stretch)).Children(func() {
			for _, t := range tops {
				ui.Column().Key(t.label).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() { t.draw(t.label, t.it, side) })
			}
		})
		return
	}
	ui.Column().Key("stats-tops").Style(style.Gap(gap)).Children(func() {
		for _, t := range tops {
			t.draw(t.label, t.it, side)
		}
	})
}

// statsTop is one of the tops: a bordered button with the picture to the
// left of the label, the name and the note.
func (s *Shell) statsTop(label string, it *history.TopItem, off bool, side float32, cover func()) ui.Element {
	k := &s.k
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key("stats-top-"+label).Style(style.Grow(1), style.Justify(style.Start), style.Align(style.Center), style.Padding(20), style.Gap(18), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(k.Border)).Label(label + ": " + it.Name).Disabled(off)
	if !off {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		b.Cursor(style.CursorPointer)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(theme.WithAlpha(k.Foreground, 0.03))
		}
	}
	b.Children(func() {
		ui.Column().Style(style.Width(side), style.NoShrink(true)).Children(cover)
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(6)).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			text10.on(ui.Text(strings.ToUpper(label))).Style(style.LetterSpacing(0.1*text10.px), style.Font(fontMono), style.TextColor(k.MutedForeground))
			textXL.on(ui.Text(it.Name)).Style(style.SingleLine(true), style.MinWidth(0))
			// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text(plural(it.Count, "play")+" · "+statsListened(it.Ms))).
				Style(style.FontFeatures("tnum"), style.TextColor(k.MutedForeground), style.SingleLine(true), style.MinWidth(0))
		})
	})
	return b
}

func (s *Shell) statsTopArtist(label string, it *history.TopItem, side float32) {
	k := &s.k
	id := refID(it.Ref)
	var ar *types.Artist
	if id != "" {
		ar, _, _ = load(s, "artist:"+id, func(b Backend) (*types.Artist, error) { return b.GetArtist(id) })
	}
	url := ""
	if ar != nil {
		url = artURL(ar.Images, "large")
	}
	b := s.statsTop(label, it, id == "", side, func() {
		s.cardCover(url, it.Name, roundFull, false, false, func() {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(thinIcon("user", 1.25)).Style(style.FontSize(28), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.4)))
		})
	})
	if id == "" {
		return
	}
	b.OnClick(func() {
		if ar != nil {
			s.hintArtist(ar)
		}
		s.navArtist(id)
	})
	// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
	if ar != nil && b.RightClicked() {
		s.openArtistMenu(b, ar)
	}
}

func (s *Shell) statsTopAlbum(label string, it *history.TopItem, side float32) {
	id := refID(it.Ref)
	al := s.statsAlbum(id)
	b := s.statsTop(label, it, id == "", side, func() { s.statsAlbumCover(al, it.Name) })
	if id == "" {
		return
	}
	b.OnClick(func() {
		if al != nil {
			s.hintAlbum(al)
		}
		s.navAlbum(id)
	})
	// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
	if al != nil && b.RightClicked() {
		s.openAlbumMenu(b, al)
	}
}

// statsTopTrack wears its album's cover.
func (s *Shell) statsTopTrack(label string, it *history.TopItem, tracks []history.TopItem, side float32) {
	al := s.statsAlbum(refID(it.AlbumRef))
	b := s.statsTop(label, it, false, side, func() { s.statsAlbumCover(al, it.Name) })
	b.OnClick(func() {
		s.playTrackList(statsTrackURIs(tracks), it.Ref)
	})
	// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
	if b.RightClicked() {
		t := statsTrack(s, it)
		s.openMenu(b, func() []menuItem { return s.trackMenu(t) })
	}
}

// statsAlbum is the album of an id, once it has been read; nil until then
// and for no id.
func (s *Shell) statsAlbum(id string) *types.Album {
	if id == "" {
		return nil
	}
	al, _, _ := load(s, "album:"+id, func(b Backend) (*types.Album, error) { return b.GetAlbum(id) })
	return al
}

func (s *Shell) statsAlbumCover(al *types.Album, alt string) {
	url := ""
	if al != nil {
		url = artURL(al.Images, "large")
	}
	s.cardCover(url, alt, roundSM, false, false, func() {
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(s.k.MutedForeground, 0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(thinIcon("disc-3", 1.25)).Style(style.FontSize(28), style.TextColor(theme.WithAlpha(s.k.MutedForeground, 0.4)))
	})
}

// statsRecapChart is the listening time of each day of a week or a month,
// or of each month of a year, the longest in the foreground.
func (s *Shell) statsRecapChart(r *history.Recap, p history.Period) {
	loc := p.Start.Location()
	var ms []int64
	var names []string
	title, most, gap := "Day by day", "most on ", float32(3)
	var axis []string
	justify := style.SpaceBetween
	if p.Kind == history.Year {
		title, most, gap = "Month by month", "most in ", 8
		for m, st := range r.Dates.Months {
			ms = append(ms, st.Ms)
			names = append(names, time.Month(m+1).String())
		}
		axis = []string{"JAN", "DEC"}
	} else {
		for _, d := range r.Days {
			ms = append(ms, d.Ms)
			day, _ := time.ParseInLocation(time.DateOnly, d.Date, loc)
			names = append(names, day.Format("Mon, Jan 2"))
		}
		last := p.End.Add(-12 * time.Hour)
		axis = []string{strings.ToUpper(p.Start.Format("Jan 2")), strings.ToUpper(last.Format("Jan 2"))}
		if p.Kind == history.Week {
			gap, justify = 10, style.SpaceAround
			axis = axis[:0]
			for i := range 7 {
				axis = append(axis, strings.ToUpper(p.Start.AddDate(0, 0, i).Add(12*time.Hour).Format("Mon")))
			}
		}
	}
	// Bars are drawn to the second: a day of under a minute is not none.
	secs := make([]int, len(ms))
	for i, v := range ms {
		secs[i] = int(v / 1000)
	}
	s.statsChartCard("recap", title, most+names[statsPeak(secs)], func() {
		s.statsBarsOf("Listening time across the period", secs, gap, func(i int) string {
			return names[i] + " · " + statsMinutes(ms[i])
		})
		s.statsAxis(justify, axis...)
	})
}

// statsPeriodName is a period as the page writes it: "Nov 30 – Dec 6,
// 2026", "November 2026", "2026"; without its year, "Nov 30 – Dec 6" and
// "November". A year is its year either way.
func statsPeriodName(p history.Period, year bool) string {
	switch p.Kind {
	case history.Year:
		return p.Start.Format("2006")
	case history.Month:
		if year {
			return p.Start.Format("January 2006")
		}
		return p.Start.Format("January")
	}
	from, to := p.Start, p.End.Add(-12*time.Hour)
	last := to.Format("Jan 2")
	if from.Month() == to.Month() {
		last = to.Format("2")
	}
	switch {
	case !year:
		return from.Format("Jan 2") + " – " + last
	case from.Year() != to.Year():
		return from.Format("Jan 2, 2006") + " – " + to.Format("Jan 2, 2006")
	}
	return from.Format("Jan 2") + " – " + last + to.Format(", 2006")
}

// statsBefore is what a Recap's change is a change against, as it follows
// the figure: " on October" for a month that is over, " vs this point in
// November" for the one still running, which is set against as much of
// the month before.
func statsBefore(r *history.Recap, p history.Period) string {
	prev := statsPeriodName(p.Prev(), false)
	if r.Running {
		if p.Kind == history.Week {
			return " vs this point last week"
		}
		return " vs this point in " + prev
	}
	if p.Kind == history.Week {
		return " on the week before"
	}
	return " on " + prev
}

// statsQuiet is what a period with nothing played in it says.
func statsQuiet(r *history.Recap, p history.Period) string {
	switch {
	case p.Kind != history.Week:
		return "Nothing played in " + statsPeriodName(p, true) + "."
	case r.Running:
		return "Nothing played this week."
	}
	return "Nothing played that week."
}

// statsLead is the period in a sentence, made only of what was counted:
//
//	This week so far: 9 hours 42 minutes across 143 tracks, the most on Saturday, and Dayseeker again on top.
//	November was heavier than October: 41 hours across 418 tracks, the most on Saturdays, and Sleep Token on top.
//
// A period that is over is called heavier or lighter than the one before
// when its listening time differs by a tenth or more, and by its own name
// otherwise; one still running is not, as it is not over. The day is the
// weekday with the most listening time, left out when two share it. The
// artist is "again" on top when the compared range had the same one.
func statsLead(r *history.Recap, p history.Period) string {
	name, prev := statsPeriodName(p, false), statsPeriodName(p.Prev(), false)
	head := name
	switch {
	case r.Running && p.Kind == history.Week:
		head = "This week so far"
	case r.Running:
		head = name + " so far"
	default:
		change, ok := history.Change(r.Totals.Ms, r.Previous.Ms)
		if !ok || math.Abs(change) < 0.1 {
			break
		}
		word := "heavier"
		if change < 0 {
			word = "lighter"
		}
		head = name + " was " + word + " than " + prev
		if p.Kind == history.Week {
			head = "A " + word + " week than the one before"
		}
	}
	out := head + ": " + statsSpoken(r.Totals.Ms) + " across " + plural(r.Totals.Tracks, "track")
	if day, ok := statsBusiest(r.Dates.Weekdays); ok {
		out += ", the most on " + day.String()
		if p.Kind != history.Week {
			out += "s"
		}
	}
	if len(r.Artists) > 0 {
		top := &r.Artists[0]
		out += ", and " + top.Name
		if len(r.PreviousArtists) > 0 {
			was := &r.PreviousArtists[0]
			if (top.Ref != "" && top.Ref == was.Ref) || (top.Ref == "" && was.Ref == "" && top.Name == was.Name) {
				out += " again"
			}
		}
		out += " on top"
	}
	return out + "."
}

// statsBusiest is the weekday with the most listening time. ok is false
// when nothing was played or two days share the most.
func statsBusiest(days [7]history.Stat) (day time.Weekday, ok bool) {
	var most int64
	for i, d := range days {
		switch {
		case d.Ms > most:
			most, day, ok = d.Ms, time.Weekday(i), true
		case d.Ms == most:
			ok = false
		}
	}
	return day, ok && most > 0
}

// statsSpoken is a listening time in a sentence: 42 minutes, 9 hours
// 42 minutes, and from ten hours the hours alone, 41 hours.
func statsSpoken(ms int64) string {
	min := int(ms / 60_000)
	switch {
	case min < 1:
		return "less than a minute"
	case min < 60:
		return plural(min, "minute")
	case min < 600 && min%60 == 0:
		return plural(min/60, "hour")
	case min < 600:
		return plural(min/60, "hour") + " " + plural(min%60, "minute")
	}
	return plural(int(math.Round(float64(min)/60)), "hour")
}
