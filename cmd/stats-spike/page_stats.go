package main

import (
	"context"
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

// The Stats page's Overview, ported to mygo 1.0 (aria.fm-gt8g.1) from
// internal/window/page_stats.go. The Recents and Recap tabs, the genres,
// the custom period's calendar, navigation, playback and artwork are left
// out: their controls stand where the page has them and do nothing.

// statsView is the period and the order the Stats pages show: signals in
// 1.0, which the header's choices set and the Overview's query reads.
type statsView struct {
	span *ui.Signal[history.Span]
	by   *ui.Signal[history.Order]
	// custom is that the period is the listener's own, from and to its
	// first and last days at noon (aria.fm-wl67.18). The spike never sets
	// it: the calendar overlay is out of scope.
	custom   bool
	from, to time.Time
}

// statsKey is what the Overview is asked for by.
type statsKey struct {
	span   history.Span
	by     history.Order
	custom bool
	from   time.Time
	to     time.Time
}

// statsResult is an Overview with the key it answers. The page keeps the
// last Overview up while the next loads (stale-while-revalidate), so what
// it says of the period ("vs the 4 weeks before") must come from the
// answer, not from the signals, or the words change a moment before the
// numbers do (aria.fm-gt8g.1).
type statsResult struct {
	key statsKey
	o   *history.Overview
	cur history.Range
}

// ranges are the key's period, the one it is compared with when there is
// one.
func (k statsKey) ranges(today time.Time) (cur, prev history.Range, hasPrev bool) {
	if k.custom {
		cur = history.Range{FromMs: dayStart(k.from), ToMs: dayEnd(k.to)}
		prev, hasPrev = cur.Before()
		return cur, prev, hasPrev
	}
	return history.SpanRange(k.span, today, today.Location())
}

// statsOverviewOf asks the log, on the async value's goroutine.
func (s *Shell) statsOverviewOf(k statsKey, today time.Time) (*statsResult, error) {
	cur, prev, hasPrev := k.ranges(today)
	q := history.OverviewQuery{
		Range: cur, Prev: prev, HasPrev: hasPrev, By: k.by, Loc: today.Location(),
		Artists: statsCards, Tracks: statsTopTracks, Albums: statsCards,
	}
	o, err := s.store.Overview(q)
	if err != nil {
		return nil, err
	}
	return &statsResult{key: k, o: &o, cur: cur}, nil
}

// statsSpans are the period choices, in order.
var statsSpans = []struct {
	span   history.Span
	label  string
	before string // what the totals are compared with
	quiet  string // the range named in "Nothing played …"
}{
	{history.SpanFourWeeks, "4 weeks", "vs the 4 weeks before", "in these 4 weeks"},
	{history.SpanSixMonths, "6 months", "vs the 6 months before", "in these 6 months"},
	{history.SpanThisYear, "This year", "vs this time last year", "this year"},
	{history.SpanAllTime, "All time", "", ""},
}

const (
	// statsTopTracks is how many top tracks the page asks for: the ten it
	// lists, and the rest of the fifty its Play button plays.
	statsTopTracks = 50
	statsTrackRows = 10
	// statsCards is how many artists and albums the page asks for: as
	// many cards as a row of the narrowest stands in at 3840 wide.
	statsCards = 24
	// statsBars is the height of a bar chart's tallest bar.
	statsBars = 120
)

// Sizes the canvas uses between Tailwind's steps.
var (
	text11 = textPx(11)
	text13 = textPx(13)
	text15 = textPx(15)
)

// statsTotalMin is the narrowest a card of the totals is in a row of five:
// room for 12,345 at full size.
const statsTotalMin = 160

// scrollGutter is the room the page keeps at its right for the scroll
// bar (component_chrome.go).
const scrollGutter = 10

// statsColumns is how many artist or album cards stand in a row: as many
// as fit with each card least wide or more, 20 apart, and two at the
// least. A card is then between least and about least·(n+1)/n wide
// (aria.fm-gt8g.1: six at most made each card some 375 wide at 2410).
func statsColumns(w, least float32) int {
	const gap = 20
	return max(2, int((statsInner(w)+gap)/(least+gap)))
}

// The narrowest a card may be, which ']' and '[' change in steps while the
// spike runs, within these limits.
const (
	statsCardMin                  = 210
	statsCardLeast, statsCardMost = 120, 320
	statsCardStep                 = 10
)

// statsCardMinOf is the narrowest a card may be as STATS_SPIKE_CARD_MIN
// says, within the limits, or statsCardMin.
func statsCardMinOf(env string) float32 {
	v, err := strconv.ParseFloat(strings.TrimSpace(env), 32)
	if err != nil {
		return statsCardMin
	}
	return min(max(float32(v), statsCardLeast), statsCardMost)
}

// statsCardKeys are ']' and '[', which widen and narrow the cards'
// least width while the spike runs, and the readout of it in the header.
func (s *Shell) statsCardKeys() {
	step := func(by float32) func() {
		return func() {
			s.cardMin.Update(func(v float32) float32 { return min(max(v+by, statsCardLeast), statsCardMost) })
		}
	}
	ui.Shortcut(0, ui.KeyBracketRight, step(statsCardStep))
	ui.Shortcut(0, ui.KeyBracketLeft, step(-statsCardStep))
}

func (s *Shell) statsCardReadout() {
	text11.on(ui.Text(func() string { return "card ≥ " + itoa(int(s.cardMin.Get())) + " px" })).Key("stats-card-min").
		Style(style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(theme.WithAlpha(s.k.MutedForeground, 0.6)), style.NoWrap(true), style.AlignSelf(style.Center))
}

// The page's layout follows the window's width. Only the page's frame is
// made anew, at sm (statsPage); every step below sm's is a binding of the
// element it changes, so a quick drag back and forth across a breakpoint
// makes nothing anew (aria.fm-gt8g.1, mygo's churn rule).

// statsBandNarrow is that the band of totals stands in rows of two and
// three: five cards would be narrower than statsTotalMin.
func statsBandNarrow(w float32) bool {
	const gap = 12
	return statsInner(w) < 5*statsTotalMin+4*gap
}

// statsCalFull is that the calendar's days have room for their month and
// the weekdays for their names.
func statsCalFull(w float32) bool {
	across := statsInner(w)
	if w >= bpMD {
		across = statsCalPx(w)
	}
	width := across - 2*statsCardPad - 2
	return (width-6*6)/7 >= statsCalFullDay
}

// statsCalPx is the calendar card's width beside the bar charts: 40% of
// the content, within its limits. It follows the window pixel by pixel, so
// it is a binding on the card, never part of the layout key: in the key it
// made the whole page anew on each step of a resize.
func statsCalPx(w float32) float32 {
	return float32(math.Round(float64(min(max(statsInner(w)*0.4, statsCalMin), statsCalMax))))
}

// statsInner is the width the page's content has.
func statsInner(w float32) float32 { return w - 2*libraryPadX(w) - scrollGutter }

func (s *Shell) statsPage() {
	c := ui.Current()
	size := c.Size()
	today := s.today
	// The Overview is an async value keyed by the period and the order:
	// asked again as either changes, the last answer kept up meanwhile.
	// It replaces the window package's load() cache, cache keys and the
	// gen/recorded counters that told the page to read the log again.
	res := ui.NewAsync(func() statsKey {
		k := statsKey{span: s.span.Get(), by: s.by.Get(), custom: s.custom, from: s.from, to: s.to}
		s.wanted = k
		return k
	}, func(_ context.Context, k statsKey) (*statsResult, error) {
		return s.statsOverviewOf(k, today)
	})
	scroll := ui.NewScrollState()
	// What the user looks at stays where it is as the window resizes
	// (scroll_anchor.go); the Overview marks its candidates.
	s.anchor = newScrollAnchor(scroll)
	s.statsCardKeys()
	// The page as a whole is made anew only where its frame changes, at
	// sm (padding, the period's custom choice). Below it every step of the
	// layout is a binding, so a breakpoint remakes nothing (aria.fm-gt8g.1).
	ui.DynamicOn(func() bool { return size.Get().Width >= bpSM }, func(bool) {
		s.layouts++
		w := size.Peek().Width
		px := libraryPadX(w)
		s.statsFrame(w, func() {
			ui.Row().Key("stats-side").Style(style.Gap(16), style.Align(style.Center)).Children(func() {
				s.statsCardReadout()
				s.statsPlayButton(res)
			})
		}, func() {
			s.statsChoices(w, today)
		}, func() {
			view := ui.ScrollView().Key("stats-scroll").TrackScroll(scroll).Style(style.Grow(1), style.MinHeight(0), style.Padding(statsBodyTop, px+scrollGutter, 48, px))
			view.Children(func() {
				content := ui.Column().Key("stats").Style(style.Gap(40)).Children(func() {
					ui.Errored(func(err error, _ func()) {
						s.emptyState("stats-error", thinIcon("chart-no-axes-column", 1.25), 40,
							"Couldn't read your listening history", err.Error(), nil)
					}, func() {
						ui.Loading(func() { s.skeletonRows(8, w) }, func() {
							// The Overview under the header is made anew for
							// each answer: what it shows is the answer's
							// throughout, as each frame's was.
							ui.Dynamic(func() {
								r := res.Get()
								o := r.o
								s.drawn = r.key
								switch {
								case o.Held == 0:
									s.emptyState("stats-empty", thinIcon("chart-no-axes-column", 1.25), 40,
										"Nothing here yet.", "Play a song and it appears when it ends.", nil)
								case o.Totals.Count == 0:
									s.emptyState("stats-quiet", thinIcon("chart-no-axes-column", 1.25), 40,
										"Nothing played "+r.quiet(today)+".", "A longer period has more.", nil)
								default:
									s.statsOverview(r, today, w, size)
								}
							})
						})
					})
				})
				s.anchor.Bind(view, content, statsBodyTop)
			})
		})
	})
}

// statsChoices are the period's choices and the order's. Which is on is a
// binding of each choice; a click sets the signal.
func (s *Shell) statsChoices(w float32, today time.Time) {
	s.statsGroup("period", func() {
		for _, sp := range statsSpans {
			s.statsChoice(w, "span-"+itoa(int(sp.span)), sp.label, func() bool { return s.span.Get() == sp.span }, func() { s.span.Set(sp.span) })
		}
		if w >= bpSM {
			s.statsCustom(w, today)
		}
	})
	if w < bpSM {
		s.statsGroup("period-own", func() { s.statsCustom(w, today) })
	}
	s.statsGroup("rank-by", func() {
		s.statsChoice(w, "by-plays", "Plays", func() bool { return s.by.Get() == history.ByCount }, func() { s.by.Set(history.ByCount) })
		s.statsChoice(w, "by-time", "Time", func() bool { return s.by.Get() == history.ByTime }, func() { s.by.Set(history.ByTime) })
	})
}

// statsCustom is the period group's last choice. The spike has no
// calendar overlay to open: it stands where the page has it.
func (s *Shell) statsCustom(w float32, today time.Time) {
	k := &s.k
	label := "Custom"
	if s.custom {
		label = periodWords(s.from, s.to, today)
	}
	pad := float32(12)
	if w < bpSM {
		pad = 8
	}
	ui.ButtonBase().Key("stats-span-custom").Group().Style(style.NoShrink(true), style.Padding(0, pad, 0, pad), style.Radius(roundSM), style.Justify(style.Center), style.Align(style.Center)).Label(label).Children(func() {
		text13.on(ui.Text(label)).Style(style.FontFeatures("tnum"), style.NoWrap(true),
			style.TextColor(k.MutedForeground), style.GroupHover(style.TextColor(k.Foreground)))
	})
}

// quiet is the period as "Nothing played …" names it, and before what its
// totals are compared with: of the answer's key.
func (r *statsResult) quiet(today time.Time) string {
	k := r.key
	switch {
	case !k.custom:
		return statsSpans[k.span].quiet
	case k.from.Equal(k.to):
		return "on " + dayWords(k.from, today)
	}
	return "from " + dayWords(k.from, today) + " to " + dayWords(k.to, today)
}

func (r *statsResult) before() string {
	k := r.key
	if !k.custom {
		return statsSpans[k.span].before
	}
	if k.from.Equal(k.to) {
		return "vs the day before"
	}
	return "vs the " + plural(statsDaysBetween(k.from, k.to)+1, "day") + " before"
}

// statsBodyTop is the room between the header and what scrolls under it.
const statsBodyTop = 8

// statsControl is the height of every control in the header.
const statsControl = 36

// statsFrame is the page every tab draws into: the Library's header
// (aria.fm-wl67.21), then body, which scrolls. The tabs are static in the
// spike: Overview is the one in front.
func (s *Shell) statsFrame(w float32, side, controls, body func()) {
	k := &s.k
	px := libraryPadX(w)
	ui.Column().Key("stats-page").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		ui.Column().Key("stats-header").Style(style.NoShrink(true), style.Padding(24, px+scrollGutter, 16, px), style.Background(k.Background)).Children(func() {
			ui.Row().Key("stats-title").Style(style.Height(statsControl), style.Margin(0, 0, 24, 0), style.Align(style.Start), style.Justify(style.SpaceBetween), style.Gap(16)).Children(func() {
				text2XL.on(ui.Text("Stats")).Style(style.FontWeight(300))
				if side != nil {
					side()
				}
			})
			tabs := func() {
				row := ui.Row().Key("stats-tabs").Style(style.NoShrink(true), style.Gap(4), style.Align(style.Center))
				if w >= bpSM {
					// Beside controls of any height, the tabs are level.
					row = row.Style(style.Height(statsControl))
				}
				row.Children(func() {
					s.tabPill("stats-tab-overview", "Overview", true, w)
					s.tabPill("stats-tab-recents", "Recents", false, w)
					s.tabPill("stats-tab-recap", "Recap", false, w)
				})
			}
			if w < bpSM {
				ui.Column().Key("stats-controls").Style(style.Gap(8)).Children(func() {
					tabs()
					ui.Row().Key("stats-own").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(controls)
				})
				return
			}
			ui.Row().Key("stats-controls").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
				tabs()
				ui.Spacer()
				ui.Row().Key("stats-own").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(controls)
			})
		})
		body()
	})
}

// statsGroup is a bordered set of choices of which one is on.
func (s *Shell) statsGroup(key string, choices func()) {
	ui.Row().Key("stats-"+key).Style(style.NoShrink(true), style.Height(statsControl), style.Padding(3), style.Gap(2), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(s.k.Border), style.Align(style.Stretch)).Children(choices)
}

// statsChoice is one choice in a statsGroup: lit while on, and choose run
// on a click. The old choice returned its click and drew its ink by
// Hovered(); here on is a binding (s.When) and the ink a group state.
func (s *Shell) statsChoice(w float32, key, label string, on func() bool, choose func()) {
	k := &s.k
	pad := float32(12)
	if w < bpSM {
		pad = 8
	}
	b := ui.ButtonBase().Key("stats-"+key).Group().Style(style.NoShrink(true), style.Padding(0, pad, 0, pad), style.Radius(roundSM), style.Justify(style.Center), style.Align(style.Center),
		style.When(on, style.Background(k.Accent))).Label(label)
	b.OnClick(func() {
		if !ui.Untrack(on) {
			choose()
		}
	})
	b.Children(func() {
		text13.on(ui.Text(label)).Style(style.NoWrap(true), style.TextColor(k.MutedForeground), style.GroupHover(style.TextColor(k.Foreground)),
			style.When(on, style.TextColor(k.Foreground)))
	})
}

// statsPlayButton plays the period's top tracks. It is as wide for 5
// tracks as for 50, and a period with none keeps its place empty
// (aria.fm-wl67.20). Its label follows the answer.
func (s *Shell) statsPlayButton(res *ui.Async[*statsResult]) {
	label := func() string {
		if n := len(res.Get().o.Tracks); n > 0 {
			return "Play top " + itoa(n)
		}
		return ""
	}
	s.statsPlay("stats-play", label, "Play top 00")
}

// statsPlay is the Stats pages' play button, as wide as widest needs
// whatever label reads. No label draws nothing and keeps the button's
// room. The spike plays nothing.
func (s *Shell) statsPlay(key string, label func() string, widest string) {
	k := &s.k
	const padL, padR, glyph, gap, high = statsPlayPadL, statsPlayPadR, statsPlayGlyph, statsPlayGap, statsControl
	words := statsPlayWords(widest)
	width := statsPlayWidth(widest)
	ui.Show(func() bool { return label() != "" }, func() {
		ui.ButtonBase().Key(key).Style(style.NoShrink(true), style.Width(width), style.Height(high), style.Padding(0, padR, 0, padL), style.Align(style.Center), style.Radius(roundFull),
			style.Background(k.Primary), style.Hover(style.Background(theme.WithAlpha(k.Primary, 0.9)))).Label(label).Children(func() {
			ui.Row().Style(style.Grow(1), style.Gap(gap), style.Align(style.Center)).Children(func() {
				ui.Icon(solidIcon("play")).Style(style.FontSize(glyph), style.TextColor(k.PrimaryFg))
				text13.on(ui.Text(label)).Style(style.Width(words), style.TextAlign(style.Center), style.FontFeatures("tnum"), style.TextColor(k.PrimaryFg), style.NoWrap(true))
			})
		})
	}, func() {
		ui.Box().Key(key+"-none").Style(style.Width(width), style.Height(high), style.NoShrink(true))
	})
}

// The play button's parts: its padding, its glyph and the room between
// the glyph and the words.
const (
	statsPlayPadL, statsPlayPadR = 14, 18
	statsPlayGlyph, statsPlayGap = 12, 8
)

// statsPlayWords is the room the play button gives its words, and
// statsPlayWidth the button's own width, for the longest it will read.
func statsPlayWords(widest string) float32 {
	return float32(math.Ceil(float64(measure(widest, text13.px, 0)))) + 2
}

func statsPlayWidth(widest string) float32 {
	return statsPlayPadL + statsPlayGlyph + statsPlayGap + statsPlayWords(widest) + statsPlayPadR
}

// statsStep is a square button with a chevron: a step to the month before
// or after. step runs on a click; an off step is disabled.
func (s *Shell) statsStep(key, label, glyph string, size float32, off bool, step func()) {
	k := &s.k
	b := ui.ButtonBase().Key("stats-"+key).Group().Style(style.NoShrink(true), style.Width(size), style.Height(size), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(k.Border), style.Justify(style.Center), style.Align(style.Center)).Label(label).Disabled(off)
	if !off {
		b.OnClick(step)
	}
	ink := style.Of(style.TextColor(k.MutedForeground), style.GroupHover(style.TextColor(k.Foreground)))
	if off {
		ink = style.TextColor(theme.WithAlpha(k.MutedForeground, 0.35))
	}
	b.Children(func() {
		ui.Icon(icon(glyph)).Style(style.FontSize(16), ink)
	})
}

// statsOverview is the page under its header: the totals, the three top
// lists, and when the listening happened. w is the page's width as it was
// made, for what goes by sm alone; what goes by the steps past sm follows
// size in bindings (aria.fm-gt8g.1).
func (s *Shell) statsOverview(r *statsResult, today time.Time, w float32, size ui.Reader[ui.Size]) {
	o, by := r.o, r.key.by
	width := func() float32 { return size.Get().Width }
	s.statsTotals(r, size)
	// The artists' and albums' rows hold every card they have; a step of
	// their column count shows or hides the cards at the end, and the rest
	// stay as they are (aria.fm-gt8g.1).
	cols := ui.NewMemo(func() int { return statsColumns(width(), s.cardMin.Get()) })
	if len(o.Artists) > 0 {
		s.statsSection(history.KindArtists, "Top artists", "", 16, o.Totals.Artists, func() int { return min(len(o.Artists), cols.Get()) }, func() {
			s.statsCardRow("stats-artists", cols, len(o.Artists), func(i int) { s.statsArtistCard(&o.Artists[i], i+1, by) })
		})
	}
	per := ui.NewMemo(func() int { return statsTracksPer(width()) })
	if n := min(len(o.Tracks), statsTrackRows); n > 0 {
		s.statsSection(history.KindTracks, "Top tracks", "", 10, o.Totals.Tracks, func() int { return n }, func() { s.statsTracks(o, by, n, per, w) })
	}
	if len(o.Albums) > 0 {
		s.statsSection(history.KindAlbums, "Top albums", "", 16, o.Totals.Albums, func() int { return min(len(o.Albums), cols.Get()) }, func() {
			s.statsCardRow("stats-albums", cols, len(o.Albums), func(i int) { s.statsAlbumCard(&o.Albums[i], i+1, by) })
		})
	}
	s.statsCharts(o, r.cur, today, size)
}

// statsSection is one of the Overview's top lists under its heading, with
// "Show all" where the ranking is longer than the list. The spike opens
// no ranking.
func (s *Shell) statsSection(kind history.TopKind, title, note string, gap float32, total int, shown func() int, body func()) {
	k := &s.k
	ui.Column().Key("stats-section-" + string(kind)).Style(style.Gap(gap)).Children(func() {
		s.anchor.Mark(ui.Row().Key("stats-heading")).Style(style.Height(textLG.line), style.Gap(16), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			if note == "" {
				textLG.on(ui.Text(title)).Style(style.SingleLine(true), style.MinWidth(0))
			} else {
				ui.Row().Key("stats-heading-words").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Align(style.Baseline)).Children(func() {
					textLG.on(ui.Text(title)).Style(style.NoWrap(true), style.NoShrink(true))
					text13.on(ui.Text(" · "+note)).Style(style.FontFeatures("tnum"), style.TextColor(k.MutedForeground), style.SingleLine(true), style.MinWidth(0))
				})
			}
			words := "Show all " + comma(total)
			ui.Show(func() bool { return total > shown() }, func() {
				ui.ButtonBase().Key("stats-all").Group().Style(style.NoShrink(true), style.Height(textLG.line), style.Justify(style.Center), style.Align(style.Center), style.Cursor(style.CursorPointer)).
					Label(words + " " + string(kind)).Children(func() {
					text13.on(ui.Text(words)).Style(style.FontFeatures("tnum"), style.TextColor(k.MutedForeground), style.GroupHover(style.TextColor(k.Foreground)), style.NoWrap(true))
				})
			})
		})
		body()
	})
}

// statsCardRow is one row of cards, a grid of cols equal columns: a row
// the period cannot fill keeps its columns' width, at the left. It holds
// all n cards and shows the first cols of them, so a change of cols shows
// or hides the ones at the end rather than making the row anew.
func (s *Shell) statsCardRow(key string, cols *ui.Memo[int], n int, card func(i int)) {
	s.anchor.Mark(ui.Column().Key(key)).Style(style.Columns(func() style.TrackList { return style.Repeat(cols.Get(), style.Fr(1)) }), style.Gap(20), style.Align(style.Start)).Children(func() {
		for i := range n {
			ui.Show(func() bool { return i < cols.Get() }, func() {
				ui.Column().Key(i).Style(style.MinWidth(0)).Children(func() { card(i) })
			})
		}
	})
}

// statsTotal is one card of a band of totals.
type statsTotal struct {
	label      string
	value      int64
	word, rest string
	// strong draws word in the foreground: a rise.
	strong bool
}

// statsTotals is the Overview's band of five numbers.
func (s *Shell) statsTotals(r *statsResult, size ui.Reader[ui.Size]) {
	o := r.o
	t, p := o.Totals, o.Previous
	before := " " + r.before()
	moved := func(label string, now, was int64) statsTotal {
		cell := statsTotal{label: label, value: now, rest: before}
		if change, ok := history.Change(now, was); ok && o.HasPrevious {
			cell.word = statsChange(change)
			cell.strong = change > 0
		}
		return cell
	}
	s.statsBand("stats-totals", size, []statsTotal{
		moved("Minutes", t.Ms/60_000, p.Ms/60_000),
		moved("Plays", int64(t.Count), int64(p.Count)),
		moved("Tracks", int64(t.Tracks), int64(p.Tracks)),
		moved("Artists", int64(t.Artists), int64(p.Artists)),
		moved("Albums", int64(t.Albums), int64(p.Albums)),
	}, 2)
}

// statsBand is a band of totals: one row where each card is statsTotalMin
// wide or more, and below that a row of the first lead cards and one of
// the rest, each complete (aria.fm-wl67.20).
//
// The old band measured the numbers on every frame against the width the
// window had. In 1.0 the band is one wrapping row whose cards' basis is a
// binding: none in one line, and in two lines a basis that leaves room for
// lead cards in the first and the rest in the second, which grow to fill
// each. The numbers' size is a memo of the window's width, which their
// FontSize and LineHeight follow; whether the line under a number is
// spelled out is a Show of another (aria.fm-gt8g.1).
func (s *Shell) statsBand(key string, size ui.Reader[ui.Size], cells []statsTotal, lead int) {
	k := &s.k
	const gap, padX = 12, 20
	narrow := ui.NewMemo(func() bool { return statsBandNarrow(size.Get().Width) })
	rest := len(cells) - lead
	room := func() float32 {
		across := float32(len(cells))
		if narrow.Get() {
			across = float32(max(lead, rest))
		}
		inner := statsInner(size.Get().Width)
		return (inner-gap*(across-1))/across - 2*padX - 2
	}
	// The numbers share one size: the largest at which the longest fits.
	// Their line is the one text-4xl is drawn on here, 44, whatever the
	// size.
	px := ui.NewMemo(func() float32 {
		room := room()
		return statsFit(room, func(px float32) float32 {
			var widest float32
			for _, ce := range cells {
				widest = max(widest, measure(comma(int(ce.value)), px, 300))
			}
			return widest
		})
	})
	spelled := ui.NewMemo(func() bool {
		room := room()
		for _, ce := range cells {
			if ce.word != "" && measure(ce.word+ce.rest, textXS.px, 0) > room {
				return false
			}
		}
		return true
	})
	// In two lines the lead cards' bases fill 80% of the first, which the
	// next card's does not fit beside, and the rest's fill 90% of the
	// second, which leaves their gaps room (12 is under a tenth of any
	// band; rest is less than 4.5, so 80% and one of 90/rest is over 100).
	basis := func(i int) func() style.Length {
		return func() style.Length {
			switch {
			case !narrow.Get():
				return 0
			case i < lead:
				return style.Percent(80 / float32(lead))
			}
			return style.Percent(90 / float32(rest))
		}
	}
	cell := func(i int, ce statsTotal) {
		s.anchor.Mark(ui.Column().Key(ce.label)).Style(style.Grow(1), style.Basis(basis(i)), style.MinWidth(0), style.Padding(18, padX, 18, padX), style.Gap(6), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(k.Border)).Children(func() {
			text10.on(ui.Text(strings.ToUpper(ce.label))).Style(style.LetterSpacing(0.1*text10.px), style.Font(fontMono), style.TextColor(k.MutedForeground))
			ui.Text(comma(int(ce.value))).Style(style.FontSize(px), style.LineHeight(func() float32 { return 44 / px.Get() }),
				style.FontWeight(300), style.FontFeatures("tnum"), style.SingleLine(true))
			ui.Row().Key("moved").Style(style.Height(textXS.line), style.MinWidth(0)).Children(func() {
				if ce.word == "" {
					return
				}
				ink := k.MutedForeground
				if ce.strong {
					ink = k.Foreground
				}
				line := func(words bool) {
					l := textXS.on(ui.RichText(func() {
						ui.Text(ce.word).Style(style.TextColor(ink))
						if words {
							ui.Text(ce.rest).Style(style.TextColor(k.MutedForeground))
						}
					})).Style(style.FontFeatures("tnum"), style.SingleLine(true), style.MinWidth(0))
					if !words {
						l.Tooltip(ce.word + ce.rest)
					}
				}
				ui.Show(spelled, func() { line(true) }, func() { line(false) })
			})
		})
	}
	ui.Row().Key(key).Style(style.Wrap(true), style.Gap(gap), style.Align(style.Stretch)).Children(func() {
		for i, ce := range cells {
			cell(i, ce)
		}
	})
}

// statsFit is the largest of the totals' sizes at which what is measured
// fits the room, and the smallest where none does.
func statsFit(room float32, measure func(px float32) float32) float32 {
	sizes := []float32{36, 30, 24, 20, 16}
	for _, px := range sizes {
		if measure(px) <= room {
			return px
		}
	}
	return sizes[len(sizes)-1]
}

// statsChange is a change as the page writes it: +18%, −6%, and nothing
// for a number that did not move by a whole percent.
func statsChange(fraction float64) string {
	pct := int(math.Round(fraction * 100))
	switch {
	case pct > 0:
		return "+" + comma(pct) + "%"
	case pct < 0:
		return "−" + comma(-pct) + "%"
	}
	return ""
}

// statsStat is an item's number under the page's ranking.
func statsStat(it *history.TopItem, by history.Order) string {
	if by == history.ByTime {
		return statsListened(it.Ms)
	}
	return plural(it.Count, "play")
}

// statsListened is a listening time in words: 48 min, 5 h 12 min.
func statsListened(ms int64) string {
	min := int(ms / 60_000)
	if min < 60 {
		return itoa(min) + " min"
	}
	return comma(min/60) + " h " + itoa(min%60) + " min"
}

// refID is the id at the end of a ref.
func refID(ref string) string {
	if i := strings.LastIndex(ref, ":"); i >= 0 {
		return ref[i+1:]
	}
	return ref
}

// statsCardLines are a card's two lines: the rank and the name, and under
// the name the plays.
func (s *Shell) statsCardLines(rank int, name, stat string) {
	k := &s.k
	ui.Row().Style(style.Margin(10, 0, 0, 0), style.Gap(8), style.Align(style.Baseline)).Children(func() {
		text11.on(ui.Text(itoa(rank))).Style(style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(k.MutedForeground), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			textSM.on(ui.Text(name)).Style(style.SingleLine(true), style.MinWidth(0))
			text11.on(ui.Text(stat)).Style(style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(k.MutedForeground), style.SingleLine(true), style.MinWidth(0))
		})
	})
}

// statsArtistCard is one of the top artists. No artist is fetched in the
// spike: the card shows the placeholder, and opens nothing.
func (s *Shell) statsArtistCard(it *history.TopItem, rank int, by history.Order) {
	k := &s.k
	id := refID(it.Ref)
	b := ui.ButtonBase().Key("stats-artist-" + itoa(rank)).Style(style.Justify(style.Start)).Label(it.Name).Disabled(id == "")
	if id != "" {
		b = b.Style(style.Cursor(style.CursorPointer))
	}
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			s.cardCover("", it.Name, roundFull, false, false, func() {
				ui.Icon(thinIcon("user", 1.25)).Style(style.FontSize(28), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.4)))
			})
			s.statsCardLines(rank, it.Name, statsStat(it, by))
		})
	})
}

// statsAlbumCard is one of the top albums.
func (s *Shell) statsAlbumCard(it *history.TopItem, rank int, by history.Order) {
	k := &s.k
	id := refID(it.Ref)
	b := ui.ButtonBase().Key("stats-album-" + itoa(rank)).Style(style.Justify(style.Start)).Label(it.Name).Disabled(id == "")
	if id != "" {
		b = b.Style(style.Cursor(style.CursorPointer))
	}
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			s.cardCover("", it.Name, roundSM, false, false, func() {
				ui.Icon(thinIcon("disc-3", 1.25)).Style(style.FontSize(28), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.4)))
			})
			s.statsCardLines(rank, it.Name, statsStat(it, by))
		})
	})
}

// statsTracks is the top ten as track rows, two to a line from lg, ranked
// row by row (1 2 / 3 4). The tracks are a grid whose columns, and the
// room between them, are bindings of per: a step across lg moves the rows,
// and makes none anew (aria.fm-gt8g.1: the lines made anew at each step
// were 148 nodes, three times in a quick drag).
func (s *Shell) statsTracks(o *history.Overview, by history.Order, n int, per *ui.Memo[int], w float32) {
	ui.Column().Key("stats-tracks").Style(
		style.Columns(func() style.TrackList { return style.Repeat(per.Get(), style.Fr(1)) }),
		style.GapX(func() float32 {
			if per.Get() > 1 {
				return 40
			}
			return 0
		}), style.GapY(2), style.Align(style.Center)).Children(func() {
		for i := range n {
			s.statsTrackItem(o.Tracks[:n], i, by, w)
		}
	})
}

// statsTracksPer is how many ranked tracks stand in a line.
func statsTracksPer(w float32) int {
	if w < bpLG {
		return 1
	}
	return 2
}

// statsTrackItem is one track of a ranking. Nothing plays in the spike,
// so no row is the current one.
func (s *Shell) statsTrackItem(items []history.TopItem, i int, by history.Order, w float32) {
	k := &s.k
	rank := float32(18)
	if len(items) > 99 {
		rank = 24
	}
	it := &items[i]
	t := statsTrack(it)
	s.anchor.Mark(ui.Row().Key(i)).Style(style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
		text11.on(ui.Text(itoa(i+1))).Style(style.Width(rank), style.TextAlign(style.End), style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(k.MutedForeground), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			s.trackRow("stats-track-"+itoa(i), t, trackRowOpts{
				hideAlbum: true,
				trailing:  statsStat(it, by),
				onPlay:    func(string) {},
			}, w)
		})
	})
}

// statsTrack is a top track as the track row takes one.
func statsTrack(it *history.TopItem) *types.Track {
	t := &types.Track{ID: refID(it.Ref), URI: it.Ref, Name: it.Name, DurationMs: int(it.DurationMs)}
	for _, a := range it.Artists {
		t.Artists = append(t.Artists, types.Artist{ID: refID(a.Ref), URI: a.Ref, Name: a.Name})
	}
	t.Album = types.Album{ID: refID(it.AlbumRef), URI: it.AlbumRef, Name: it.AlbumName}
	return t
}

// statsCharts are the three cards on when the listening happened: one
// above the other, and from md the two bar charts beside the calendar.
// Which is a binding of the cards' row, its direction and the calendar's
// width, so a step across md moves the cards and makes none anew
// (aria.fm-gt8g.1: 148 nodes at each step of a quick drag).
func (s *Shell) statsCharts(o *history.Overview, cur history.Range, today time.Time, size ui.Reader[ui.Size]) {
	md := ui.NewMemo(func() bool { return size.Get().Width >= bpMD })
	full := ui.NewMemo(func() bool { return statsCalFull(size.Get().Width) })
	hours := make([]int, 24)
	for h := range hours {
		hours[h] = o.Dates.Hours[h].Count
	}
	week := make([]int, 7)
	for i := range week {
		week[i] = o.Dates.Weekdays[(i+1)%7].Count
	}
	days := statsSpanOf(o, cur, today)
	card := func(key, title, note string, chart func()) ui.Element {
		return s.statsChartCard(key, title, note, chart)
	}
	byHour := func() ui.Element {
		return card("hours", "Time of day", "most at "+statsHour(statsPeak(hours)), func() {
			s.statsBars("Plays by hour of day", hours, 3, statsHour)
			s.statsAxis(style.SpaceBetween, "12 AM", "6 AM", "12 PM", "6 PM", "11 PM")
		})
	}
	byWeekday := func() ui.Element {
		return card("weekdays", "Day of week", "most on "+statsWeekday(statsPeak(week)), func() {
			s.statsBars("Plays by weekday", week, 10, statsWeekday)
			s.statsAxis(style.SpaceAround, "MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN")
		})
	}
	byDay := func() ui.Element {
		return card("days", "Each day", statsMinutes(int64(o.PerDay.AverageMs))+" on average", func() {
			s.statsCalendar(days, full.Get)
			textXS.on(ui.Text("Choose a day to see what you played.")).Style(style.TextColor(s.k.MutedForeground))
		})
	}
	ui.Row().Key("stats-charts").Style(style.Direction(func() style.Axis {
		if md.Get() {
			return style.Horizontal
		}
		return style.Vertical
	}), style.Gap(12), style.Align(style.Stretch)).Children(func() {
		ui.Column().Key("stats-bars").Style(style.Grow(func() float32 {
			if md.Get() {
				return 1
			}
			return 0
		}), style.Basis(func() style.Length {
			if md.Get() {
				return 0
			}
			return style.Auto
		}), style.MinWidth(0), style.Gap(12)).Children(func() {
			byHour().Style(style.Grow(1))
			byWeekday().Style(style.Grow(1))
		})
		byDay().Style(style.Width(func() style.Length {
			if md.Get() {
				return style.Px(statsCalPx(size.Get().Width))
			}
			return style.Auto
		}), style.NoShrink(true))
	})
}

// statsCardPad and statsCardGap are a chart card's padding and the room
// between its parts.
const (
	statsCardPad = 20
	statsCardGap = 14
)

// statsChartCard is a bordered card: its title, what stands out, a chart.
func (s *Shell) statsChartCard(key, title, note string, chart func()) ui.Element {
	k := &s.k
	return s.anchor.Mark(ui.Column().Key("stats-chart-"+key)).Style(style.MinWidth(0), style.Padding(statsCardPad), style.Gap(statsCardGap), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(k.Border)).Children(func() {
		text15.on(ui.RichText(func() {
			ui.Text(title).Style(style.TextColor(k.Foreground))
			ui.Text(" · " + note).Style(style.TextColor(k.MutedForeground))
		})).Style(style.FontFeatures("tnum"))
		chart()
	})
}

// statsBars is a bar chart of plays: the tallest bar in the foreground,
// the rest behind it, and each bar's own number in its tooltip.
func (s *Shell) statsBars(label string, counts []int, gap float32, name func(i int) string) {
	s.statsBarsOf(label, counts, gap, func(i int) string { return name(i) + " · " + plural(counts[i], "play") })
}

// statsBarsOf is a bar chart of any counts, each bar saying tip.
func (s *Shell) statsBarsOf(label string, counts []int, gap float32, tip func(i int) string) {
	k := &s.k
	top := counts[statsPeak(counts)]
	ui.Row().Style(style.Height(statsBars), style.Gap(gap), style.Align(style.End)).Label(label).Children(func() {
		for i, n := range counts {
			high := float32(2)
			ink := theme.WithAlpha(k.Foreground, 0.45)
			if top > 0 {
				high = max(2, float32(math.Round(float64(n)/float64(top)*statsBars)))
			}
			if n == top && top > 0 {
				ink = k.Foreground
			}
			ui.Box().Key(i).Style(style.Grow(1), style.Basis(0), style.Height(high), style.Radius(2), style.Background(ink)).Tooltip(tip(i))
		}
	})
}

// statsAxis is the row of labels under a bar chart.
func (s *Shell) statsAxis(justify style.Alignment, labels ...string) {
	ui.Row().Style(style.Justify(justify)).Children(func() {
		for _, l := range labels {
			text10.on(ui.Text(l)).Style(style.Font(fontMono), style.TextColor(s.k.MutedForeground))
		}
	})
}

// statsPeak is the index of the largest count, the earliest of equals.
func statsPeak(counts []int) int {
	at := 0
	for i, n := range counts {
		if n > counts[at] {
			at = i
		}
	}
	return at
}

// statsHour is an hour of the day as the charts name it: 9 pm.
func statsHour(h int) string {
	switch {
	case h == 0:
		return "12 am"
	case h < 12:
		return itoa(h) + " am"
	case h == 12:
		return "12 pm"
	}
	return itoa(h-12) + " pm"
}

// statsWeekday names a day of the Monday-first week.
func statsWeekday(i int) string { return time.Weekday((i + 1) % 7).String() }

// statsMinutes is a listening time in minutes: 87 min.
func statsMinutes(ms int64) string { return comma(int(ms/60_000)) + " min" }
