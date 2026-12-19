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

// The listener's own plays on the pages they already open: a line under an
// artist's or an album's name, and a count on the tracks it lists
// (aria.fm-wl67.8). All of it is blank for what was never played, and none
// of it moves anything when it arrives: the line and the counts have their
// room from the first frame.

// ownPlays is a page's hold on its listener's plays: when it last had them
// read again, as the nav's count of moves plus one.
type ownPlays struct {
	ownAt, tracksAt int
}

// ownRankShown is the lowest place this year a page still mentions.
const ownRankShown = 100

// ownOf is what the listener has played of an artist or an album, and how
// often each of tracks. Both are nil until read, and stay nil with no
// history to read. A page opened or come back to reads them again, the
// numbers it had standing until the new ones land.
func (s *Shell) ownOf(o *ownPlays, now time.Time, artistRef, albumRef string, tracks []types.Track) (*history.Own, map[string]int) {
	ref := artistRef + albumRef
	if ref == "" {
		return nil, nil
	}
	visit := s.nav.gen + 1
	year := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, now.Location())
	q := history.OwnQuery{ArtistRef: artistRef, AlbumRef: albumRef, YearFromMs: year.UnixMilli()}
	key := fmt.Sprintf("own:%s:%d", ref, now.Year())
	read := func(b Backend) (*history.Own, error) { return b.StatsOwn(q) }
	if o.ownAt != visit {
		o.ownAt = visit
		renew(s, key, read)
	}
	own, _, _ := load(s, key, read)
	if len(tracks) == 0 {
		return own, nil
	}
	refs := make([]string, len(tracks))
	for i := range tracks {
		refs[i] = tracks[i].URI
	}
	key = fmt.Sprintf("own:tracks:%s:%d", ref, len(refs))
	count := func(b Backend) (map[string]int, error) { return b.StatsTrackPlays(refs) }
	if o.tracksAt != visit {
		o.tracksAt = visit
		renew(s, key, count)
	}
	plays, _, _ := load(s, key, count)
	return own, plays
}

// ownWords are the parts of the line, the ones to keep longest first: the
// plays, the time they lasted, the place this year, and when the first was.
func ownWords(o *history.Own, loc *time.Location) []string {
	if o == nil || o.Count == 0 {
		return nil
	}
	words := []string{plural(o.Count, "play"), statsListened(o.Ms)}
	if o.Rank > 0 && o.Rank <= ownRankShown {
		words = append(words, "your #"+itoa(o.Rank)+" this year")
	}
	if o.FirstMs > 0 {
		words = append(words, "first played "+time.UnixMilli(o.FirstMs).In(loc).Format("Jan 2006"))
	}
	return words
}

// A stat is one figure of the artist header's strip: the number, and under
// it what it counts (aria.fm-0hrx.30).
type stat struct{ value, label string }

// ownStats are the strip's figures of the listener's own plays, in
// ownWords' order: the plays, the time they lasted, the place this year,
// and when the first was. A figure the history has nothing for is left
// out.
func ownStats(o *history.Own, loc *time.Location) []stat {
	if o == nil || o.Count == 0 {
		return nil
	}
	stats := []stat{{comma(o.Count), "your plays"}, {statsListened(o.Ms), "listened"}}
	if o.Rank > 0 && o.Rank <= ownRankShown {
		stats = append(stats, stat{"#" + itoa(o.Rank), "this year"})
	}
	if o.FirstMs > 0 {
		stats = append(stats, stat{time.UnixMilli(o.FirstMs).In(loc).Format("Jan 2006"), "first played"})
	}
	return stats
}

// ownFit is as many of words, from the first, as are no wider than room
// when joined by sep (" · " when none is given): a line that does not fit
// loses its last part, never its end to an ellipsis. The first part stays
// whatever the room.
func ownFit(words []string, room float32, wide func(string) float32, sep ...string) string {
	join := " · "
	if len(sep) > 0 {
		join = sep[0]
	}
	for n := len(words); n > 1; n-- {
		if line := strings.Join(words[:n], join); wide(line) <= room {
			return line
		}
	}
	if len(words) == 0 {
		return ""
	}
	return words[0]
}

// ownRow is the line under a page's title: the listener's plays of what the
// page is about, and a way to them in Stats. It is one line high whether or
// not there is anything to say, so nothing under it moves when the plays
// are read. name is what Stats is asked to show; room is the row's width.
func (s *Shell) ownRow(own *history.Own, name string, room float32) {
	c := ui.Current()
	k := &s.k
	const gap, link = 12, "See in Stats"
	wide := func(text string) float32 {
		// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
		w, _ := c.MeasureText(0, ui.Span{Text: text, Style: style.Of(style.Font(fontSans), style.FontSize(textXS.px), style.LetterSpacing(bodyTracking))})
		return float32(math.Ceil(float64(w))) + 1
	}
	ui.Row().Key("own").Style(style.Height(textXS.line), style.Gap(gap), style.Align(style.Center)).Children(func() {
		words := ownWords(own, c.Now().Location())
		if len(words) == 0 {
			return
		}
		line := ownFit(words, room-gap-wide(link), wide)
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textXS.on(ui.Text(line)).Style(style.FontFeatures("tnum"), style.SingleLine(true), style.MinWidth(0), style.Shrink(1), style.TextColor(theme.WithAlpha(k.Foreground, 0.65)))
		b := ui.ButtonBase().Key("see-in-stats").Style(style.NoShrink(true)).Label(link)
		ink := k.MutedForeground
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			ink = k.Foreground
		}
		b.OnClick(func() {
			s.navigate(route{kind: "stats", id: name})
		})
		b.Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			l := textXS.on(ui.Text(link)).Style(style.TextColor(ink), style.NoWrap(true))
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() {
				// TODO(mygo 1.0): .Underline is an attribute now: put s.Underline(true) in the element's Style, given a signal or a function of the state
				l.Underline()
			}
		})
	})
}

// playsRoom is the room a track row keeps for its count: three figures'
// worth, which a count of four widens for that row alone.
func playsRoom() float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
	w, _ := c.MeasureText(0, ui.Span{Text: "999 plays", Style: style.Of(style.Font(fontMono), style.FontSize(textXS.px))})
	return float32(math.Ceil(float64(w))) + 1
}

// playsOf is a track's count in words, and nothing for one never played.
func playsOf(plays map[string]int, uri string) string {
	if n := plays[uri]; n > 0 {
		return plural(n, "play")
	}
	return ""
}
