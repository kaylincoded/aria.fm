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

// statsRecapState is what the Recap tab keeps while the page is up.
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

// statsRecapAnswer is what the Recap tab shows: the last Recap that
// arrived and the period it is of, the period asked for, and the failure
// while it has not come. It reads the Shell, so it is called in a binding
// or a handler, and it asks beside the main thread the first time.
func (s *Shell) statsRecapAnswer(st *statsState) (r *history.Recap, of, p history.Period, err error) {
	rs := &st.recap
	// The listener's calendar is the clock's own zone, and its weeks
	// begin on Monday, as the Overview's weekdays do.
	today := s.now
	p = history.PeriodAt(rs.kind, today, today.Location(), time.Monday)
	for range rs.back {
		p = p.Prev()
	}
	// The day is in the key: a page left open past midnight asks again.
	key := st.asks(fmt.Sprintf("stats:recap:%d:%d:%s", rs.kind, rs.back, today.Format(time.DateOnly)))
	q := history.RecapQuery{Period: p, Now: today, Tracks: statsTopTracks, New: statsCards}
	got, done, e := load(s, key, func(b Backend) (*history.Recap, error) { return b.StatsRecap(q) })
	if done && e == nil && got != nil {
		rs.shown, rs.of = got, p
	}
	if done {
		err = e
	}
	return rs.shown, rs.of, p, err
}

// statsRecapControls are the Recap tab's controls: the lengths a Recap
// can be of, and the stepper.
func (s *Shell) statsRecapControls(st *statsState) {
	rs := &st.recap
	ui.DynamicOn(s.statsSM(), func(sm bool) {
		s.statsGroup("recap-kind", func() {
			for _, kd := range statsKinds {
				s.statsChoice(sm, "kind-"+kd.one, kd.label, s.when(func() bool { return rs.kind == kd.kind }), func() {
					rs.kind, rs.back = kd.kind, 0
				})
			}
		})
	})
	s.statsStepper(st)
}

// statsRecapKey is what the Recap tab's body is made from: it is made
// anew when one of them changes.
type statsRecapKey struct {
	phase int
	r     *history.Recap
	of    history.Period
	words string
}

func (s *Shell) statsRecap(st *statsState) {
	rs := &st.recap
	key := bind(s, func() statsRecapKey {
		r, of, _, err := s.statsRecapAnswer(st)
		switch {
		case r == nil && err != nil:
			return statsRecapKey{phase: statsPhaseFailed, words: formatError(err, "Could not read the history")}
		case r == nil:
			return statsRecapKey{phase: statsPhaseLoading}
		case r.Held == 0:
			return statsRecapKey{phase: statsPhaseEmpty}
		case r.Totals.Count == 0:
			return statsRecapKey{phase: statsPhaseQuiet, r: r, of: of}
		}
		return statsRecapKey{phase: statsPhaseShown, r: r, of: of}
	})
	recapScroll := ui.NewScrollState()
	view := ui.ScrollView().Key("stats-recap-scroll").TrackScroll(recapScroll)
	s.holdAnchor(view, recapScroll)
	view.Style(style.Grow(1), style.MinHeight(0), style.Padding(s.statsPad(statsBodyTop, 48))).Children(func() {
		ui.Column().Key("stats").Style(style.Gap(40)).Children(func() {
			ui.DynamicOn(key, func(k statsRecapKey) {
				switch k.phase {
				case statsPhaseFailed:
					s.emptyState("stats-error", thinIcon("chart-no-axes-column", 1.25), 40,
						"Couldn't read your listening history", k.words, nil)
				case statsPhaseLoading:
					s.skeletonRows(8)
				case statsPhaseEmpty:
					s.emptyState("stats-empty", thinIcon("chart-no-axes-column", 1.25), 40,
						"Nothing here yet.", "Play a song and it appears when it ends.", nil)
				case statsPhaseQuiet:
					s.emptyState("stats-quiet", thinIcon("chart-no-axes-column", 1.25), 40,
						statsQuiet(k.r, k.of), "Earlier "+statsKinds[k.of.Kind].one+"s may have more.", nil)
				default:
					s.statsRecapBody(rs, k.r, k.of)
				}
			})
		})
	})
}

// statsStepper is the period shown, between the way to the one before it
// and the way to the one after. Nothing is after the running period, and
// nothing before the one the oldest play is in. The period's name has one
// width, so the two buttons stay where they are as it changes.
func (s *Shell) statsStepper(st *statsState) {
	rs := &st.recap
	first := s.when(func() bool {
		r, _, p, _ := s.statsRecapAnswer(st)
		return r == nil || r.Held == 0 || p.Start.UnixMilli() <= r.FirstMs
	})
	name := s.text(func() string {
		_, _, p, _ := s.statsRecapAnswer(st)
		return statsPeriodName(p, true)
	})
	ui.Row().Key("stats-stepper").Style(style.NoShrink(true), style.Gap(6), style.Align(style.Center)).Children(func() {
		s.statsStep("earlier", "Earlier", "chevron-left", statsControl, first, func() { rs.back++ })
		textLG.on(ui.Text(name)).Style(style.Width(200), style.NoShrink(true), style.TextAlign(style.Center), style.FontFeatures("tnum"), style.SingleLine(true))
		s.statsStep("later", "Later", "chevron-right", statsControl, s.when(func() bool { return rs.back == 0 }), func() { rs.back-- })
	})
}

// statsRecapBody is the tab under its header, of one Recap: a new Recap
// makes it anew.
func (s *Shell) statsRecapBody(rs *statsRecapState, r *history.Recap, p history.Period) {
	ui.DynamicOn(bind(s, func() bool { return s.winW < bpMD }), func(narrow bool) {
		lead := textSize{30, 39}
		if narrow {
			lead = textSize{22, 30}
		}
		lead.on(ui.Text(statsLead(r, p)).Key("stats-lead")).Style(style.FontWeight(300), style.MaxWidth(880), style.FontFeatures("tnum"))
	})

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
	s.statsBand("stats-recap-totals", []statsTotal{
		moved("Minutes", r.Totals.Ms/60_000, r.Previous.Ms/60_000),
		moved("Plays", int64(r.Totals.Count), int64(r.Previous.Count)),
		first("Tracks", r.Totals.Tracks, r.Firsts.Tracks),
		first("Artists", r.Totals.Artists, r.Firsts.Artists),
	}, []int{2, 2})

	s.statsTops(r)

	s.statsRecapChart(r, p)

	s.statsNewToYou(rs, r)
}

// statsNewToYou is the artists heard for the first time in the period: a
// row of them, and with more than a row "Show all", which opens the rest
// in place and turns to "Show less" (aria.fm-9y11). All of them are in
// one grid, and the ones past what is shown are hidden, so a resize or
// "Show all" makes none of them anew.
func (s *Shell) statsNewToYou(rs *statsRecapState, r *history.Recap) {
	k := &s.k
	if len(r.New) == 0 {
		return
	}
	cols := ui.NewMemo(bind(s, func() int {
		return max(s.statsColumns(), int((s.statsInner()+statsRowGap)/(statsNewMin+statsRowGap)))
	}))
	shown := bind(s, func() int {
		if rs.newAll {
			return len(r.New)
		}
		return min(len(r.New), cols.Get())
	})
	ui.Column().Key("stats-section-new").Style(style.Gap(14)).Children(func() {
		ui.Row().Key("stats-new-heading").Style(style.Gap(16), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			textLG.on(ui.RichText(func() {
				ui.Text("New to you").Style(style.TextColor(s.color(func() style.Color { return k.Foreground })))
				ui.Text(" · " + plural(r.Firsts.Artists, "artist") + " you had not played before").Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
			})).Style(style.FontFeatures("tnum"), style.MinWidth(0))
			words := s.text(func() string {
				if rs.newAll {
					return "Show less"
				}
				return "Show all " + comma(len(r.New))
			})
			label := s.text(func() string {
				if rs.newAll {
					return "Show less"
				}
				return "Show all " + comma(len(r.New)) + " new artists"
			})
			ui.Show(func() bool { return len(r.New) > cols.Get() }, func() {
				ui.ButtonBase().Key("stats-new-all").Group().Style(style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(label).
					OnClick(s.act(func() { rs.newAll = !rs.newAll })).
					Children(func() {
						text13.on(ui.Text(words)).Style(style.FontFeatures("tnum"), style.TextColor(s.color(func() style.Color { return k.MutedForeground })),
							s.statsHover(func(k *theme.Tokens) style.Attr { return style.GroupHover(style.TextColor(k.Foreground)) }), style.NoWrap(true))
					})
			})
		})
		ui.Column().Key("stats-new-rows").Style(style.Columns(func() style.TrackList { return style.Repeat(cols.Get(), style.Fr(1)) }), style.Gap(statsRowGap), style.Align(style.Start)).Children(func() {
			for i := range r.New {
				ui.Show(func() bool { return i < shown() }, func() {
					ui.Column().Key(i).Style(style.MinWidth(0)).Children(func() {
						it := &r.New[i]
						s.statsArtist("stats-new-"+itoa(i), it, func() {
							textSM.on(ui.Text(it.Name)).Style(style.Margin(10, 0, 0, 0), style.SingleLine(true), style.MinWidth(0))
						})
					})
				})
			}
		})
	})
}

// statsTopsFit is how the tops are laid out: abreast or under each other,
// and how wide their pictures are.
type statsTopsFit struct {
	abreast bool
	side    float32
}

// statsTops are the period's first artist, track and album, each with its
// picture, its plays and how long they lasted. The artist opens its page
// in Stats (aria.fm-zb1b) and the album its own; the track plays, and the
// period's top tracks after it. They stand abreast where each has
// statsTopMin, and under each other below.
func (s *Shell) statsTops(r *history.Recap) {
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
	fit := bind(s, func() statsTopsFit {
		side := float32(96)
		if s.winW < bpSM {
			side = 64
		}
		n := float32(len(tops))
		return statsTopsFit{abreast: s.statsInner() >= n*statsTopMin+(n-1)*gap, side: side}
	})
	ui.DynamicOn(fit, func(f statsTopsFit) {
		if f.abreast {
			ui.Row().Key("stats-tops").Style(style.Gap(gap), style.Align(style.Stretch)).Children(func() {
				for _, t := range tops {
					ui.Column().Key(t.label).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() { t.draw(t.label, t.it, f.side) })
				}
			})
			return
		}
		ui.Column().Key("stats-tops").Style(style.Gap(gap)).Children(func() {
			for _, t := range tops {
				t.draw(t.label, t.it, f.side)
			}
		})
	})
}

// statsTop is one of the tops: a bordered button with the picture to the
// left of the label, the name and the note.
func (s *Shell) statsTop(label string, it *history.TopItem, off bool, side float32, cover func()) ui.Element {
	k := &s.k
	muted := s.color(func() style.Color { return k.MutedForeground })
	b := ui.ButtonBase().Key("stats-top-"+label).Style(style.Grow(1), style.Justify(style.Start), style.Align(style.Center), style.Padding(20), style.Gap(18), style.Radius(roundMD), style.BorderWidth(1),
		style.BorderColor(s.color(func() style.Color { return k.Border }))).Label(label + ": " + it.Name).Disabled(off).DimDisabled(false)
	if !off {
		b.Style(style.Cursor(style.CursorPointer), s.statsHover(func(k *theme.Tokens) style.Attr {
			return style.Hover(style.Background(theme.WithAlpha(k.Foreground, 0.03)))
		}))
	}
	b.Children(func() {
		ui.Column().Style(style.Width(side), style.NoShrink(true)).Children(cover)
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(6)).Children(func() {
			text10.on(ui.Text(strings.ToUpper(label))).Style(style.LetterSpacing(0.1*text10.px), style.Font(fontMono), style.TextColor(muted))
			textXL.on(ui.Text(it.Name)).Style(style.SingleLine(true), style.MinWidth(0))
			textXS.on(ui.Text(plural(it.Count, "play")+" · "+statsListened(it.Ms))).
				Style(style.FontFeatures("tnum"), style.TextColor(muted), style.SingleLine(true), style.MinWidth(0))
		})
	})
	return b
}

func (s *Shell) statsTopArtist(label string, it *history.TopItem, side float32) {
	id := refID(it.Ref)
	b := s.statsTop(label, it, id == "", side, func() {
		s.statsCover(func() string {
			if ar := s.statsArtistOf(id); ar != nil {
				return artURL(ar.Images, "large")
			}
			return ""
		}, it.Name, roundFull, "user")
	})
	if id == "" {
		return
	}
	b.OnClick(s.act(func() { s.navStatsArtist(it.Ref) }))
	s.onRightClick(b, func(at ui.Point) {
		if ar := s.statsArtistOf(id); ar != nil {
			s.openStatsArtistMenu(at, ar)
		}
	})
}

func (s *Shell) statsTopAlbum(label string, it *history.TopItem, side float32) {
	id := refID(it.Ref)
	b := s.statsTop(label, it, id == "", side, func() { s.statsAlbumCover(id, it.Name) })
	if id == "" {
		return
	}
	b.OnClick(s.act(func() {
		if al := s.statsAlbum(id); al != nil {
			s.hintAlbum(al)
		}
		s.navAlbum(id)
	}))
	s.onRightClick(b, func(at ui.Point) {
		if al := s.statsAlbum(id); al != nil {
			s.openAlbumMenu(at, al)
		}
	})
}

// statsTopTrack wears its album's cover.
func (s *Shell) statsTopTrack(label string, it *history.TopItem, tracks []history.TopItem, side float32) {
	b := s.statsTop(label, it, false, side, func() { s.statsAlbumCover(refID(it.AlbumRef), it.Name) })
	b.OnClick(s.act(func() {
		s.playTrackList(statsTrackURIs(tracks), it.Ref)
	}))
	s.onRightClick(b, func(at ui.Point) {
		t := statsTrack(s, it)
		s.openMenu(at, func() []menuItem { return s.trackMenu(t) })
	})
}

// statsAlbum is the album of an id, once it has been read; nil until then
// and for no id. It reads the Shell, so it is called in a binding or a
// handler.
func (s *Shell) statsAlbum(id string) *types.Album {
	if id == "" {
		return nil
	}
	al, _, _ := load(s, "album:"+id, func(b Backend) (*types.Album, error) { return b.GetAlbum(id) })
	return al
}

// statsAlbumCover is the cover of the album of an id, the disc glyph until
// the album is read.
func (s *Shell) statsAlbumCover(id, alt string) {
	s.statsCover(func() string {
		if al := s.statsAlbum(id); al != nil {
			return artURL(al.Images, "large")
		}
		return ""
	}, alt, roundSM, "disc-3")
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
