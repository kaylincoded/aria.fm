package window

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerPanel("queue", (*Shell).queuePanel) }

// QueuePanel.tsx: the now-playing track plus the upcoming queue, which is
// in up to three parts (aria.fm-0hrx.15): what the listener queued, what is
// left of the album or playlist that is playing, and whatever follows that.
//
// Updates come from queue:state events (track changes and queue writes, not
// progress ticks) plus a one-shot fetch when the panel opens, both of which
// land in setQueue.
type queuePanel struct {
	q *types.Queue
	// fetched is whether the fetch this opening asked for has been made, so
	// opening the panel fetches once rather than every frame it is up.
	fetched bool
	// list is the place among the rows, for as long as the panel is open.
	list ui.ListState
	// hadContent is App.tsx's queueHadContent: whether there has been
	// anything to show since the panel opened, so it closes when a queue
	// drains but not when it was empty on open (aria.fm-bq4w).
	hadContent bool
}

func queueState(s *Shell) *queuePanel {
	return featureState(s, "queue", func() *queuePanel { return &queuePanel{} })
}

// setQueue takes a queue:state event, or a GetQueue answer, into the panel.
// nil is a queue the backend has nothing to say about, which shows as having
// nothing playing, as the event's null does.
func (s *Shell) setQueue(q *types.Queue) { queueState(s).q = q }

// closeDrainedQueue is App.tsx's queueHadContent effect: the last track
// ended and nothing is queued behind it, so the session is over, the panel
// has nothing left to show and closes itself (aria.fm-i24e.19.20). It read
// "Nothing playing" over a collapsed bar until someone closed it.
func (s *Shell) closeDrainedQueue(st *queuePanel) {
	if s.queueCount() > 0 || s.st.track != nil {
		st.hadContent = true
		return
	}
	if st.hadContent && s.queueOpen {
		s.queueOpen = false
	}
	st.hadContent = false
}

func (s *Shell) queuePanel(c *ui.Context, w float32) {
	k := &s.k
	st := queueState(s)
	s.closeDrainedQueue(st)
	if !s.queueOpen {
		// The panel unmounts as it closes: it opens at the top again.
		st.fetched, st.list = false, ui.ListState{}
		return
	}
	if !st.fetched {
		st.fetched = true
		// What happens after the last song is a setting, read again at
		// each opening: Preferences may have changed it since.
		s.forget(queueEndsKey)
		s.do("queue", "", func() error {
			q, err := s.b.GetQueue()
			if err != nil {
				return err
			}
			s.update(func() { s.setQueue(q) })
			return nil
		})
	}
	// fixed top-0 right-0 h-full w-80 z-20: the panel lies over the page
	// rather than squeezing it, which below sm would leave the page a sliver.
	// The shell draws it at the window's root, after the bar it covers.
	ui.Column(c.Key("queue-panel")).Absolute().Top(0).Right(0).Bottom(0).Width(320).Background(k.Card).
		BorderWidth(0, 0, 0, 1).BorderColor(k.Border).
		Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Children(func() {
		ui.Row(c).Shrink(0).PaddingX(16).PaddingY(12).Justify(ui.SpaceBetween).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(k.Border).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icon("list-music")).FontSize(14).TextColor(theme.WithAlpha(k.Foreground, 0.9))
				textSM.on(ui.Text(c, "Queue")).FontWeight(500).TextColor(theme.WithAlpha(k.Foreground, 0.9))
			})
			b := ui.ButtonBase(c.Key("close-queue")).Padding(4).Radius(rounded).Label("Close queue")
			ink := theme.WithAlpha(k.MutedForeground, 0.8)
			if b.Hovered() {
				ink = k.Foreground
			}
			if b.Clicked() {
				s.queueOpen = false
			}
			b.Children(func() { ui.Icon(c, icon("x")).FontSize(16).TextColor(ink) })
		})
		if st.q == nil {
			body := ui.Scroll(c.Key("queue-body")).Grow(1).MinHeight(0).PaddingX(16).PaddingY(12)
			body.PaddingEnd(16 + s.gutterWhileOverflowing(c, "queue-body", body))
			body.Children(func() {
				s.emptyState(c, "queue-empty", thinIcon("list-music", 1.25), 32, "Nothing playing",
					"Start a track from your library or search and the queue will fill in here.", nil)
			})
			return
		}
		s.queueSections(c, st, w)
	})
}

// queueParts is a snapshot's upcoming tracks as the panel lists them, by
// their place in it: mine are the ones the listener queued, from what is
// left of the album, playlist or artist that is playing, and rest whatever
// is neither or cannot be told.
type queueParts struct{ mine, from, rest []int }

// queuePartsOf splits a snapshot. The queued tracks are where the backend
// says they are, or the first Queued of the list when it does not say.
// Behind them, an album's own tracks are known by their album and stop at
// the first that is another's, which autoplay lined up; a playlist's and
// an artist's cannot be told from what follows, and are taken at the
// backend's word.
func queuePartsOf(q *types.Queue) queueParts {
	var p queueParts
	if q == nil {
		return p
	}
	queued := make([]bool, len(q.Queue))
	at := q.QueuedAt
	if len(at) != q.Queued {
		at = nil
		for i := 0; i < q.Queued && i < len(q.Queue); i++ {
			at = append(at, i)
		}
	}
	for _, i := range at {
		if i >= 0 && i < len(queued) && !queued[i] {
			queued[i] = true
			p.mine = append(p.mine, i)
		}
	}
	named := q.Context != nil && q.Context.Name != ""
	for i := range q.Queue {
		switch {
		case queued[i]:
		case !named, len(p.rest) > 0:
			p.rest = append(p.rest, i)
		case q.Context.Type == "album" && q.Queue[i].Album.URI != q.Context.URI:
			p.rest = append(p.rest, i)
		default:
			p.from = append(p.from, i)
		}
	}
	return p
}

// next is the place of the track Next goes to, or -1 with nothing behind
// the playing one.
func (p queueParts) next() int {
	for _, part := range [][]int{p.mine, p.from, p.rest} {
		if len(part) > 0 {
			return part[0]
		}
	}
	return -1
}

// queueRow is one row of the panel's list: a track by its place in the
// snapshot, under the heading of its part when it is the part's first.
type queueRow struct {
	at      int
	heading string
}

// rows lists the parts in the order they play, each under its heading.
func (p queueParts) rows(q *types.Queue) []queueRow {
	var rows []queueRow
	add := func(part []int, heading string) {
		for n, i := range part {
			row := queueRow{at: i}
			if n == 0 {
				row.heading = heading
			}
			rows = append(rows, row)
		}
	}
	add(p.mine, "Next in queue ("+itoa(len(p.mine))+")")
	if q.Context != nil {
		add(p.from, "Next from: "+q.Context.Name)
	}
	add(p.rest, "Next up")
	return rows
}

// nextTip is what hovering the bar's Next says: the track it goes to, when
// the queue in hand is the playing track's. A snapshot that lags a track
// change names nothing rather than the wrong song.
func (s *Shell) nextTip() string {
	q := queueState(s).q
	if q == nil || q.CurrentlyPlaying == nil || s.st.track == nil || q.CurrentlyPlaying.URI != s.st.track.URI {
		return ""
	}
	i := queuePartsOf(q).next()
	if i < 0 {
		return ""
	}
	t := &q.Queue[i]
	tip := "Next: " + t.Name
	if by := artistNames(t.Artists); by != "" {
		tip += " · " + by
	}
	return tip
}

// queueEndsKey is the load the panel keeps the autoplay setting under.
const queueEndsKey = "queue:autoplay"

// queueEnds reports whether playback is known to stop when the playing
// song ends: nothing repeats, and autoplay is switched off here. Left to
// the account, autoplay may go on with similar songs, and the panel does
// not say what it cannot know.
func (s *Shell) queueEnds() bool {
	mode, done, err := load(s, queueEndsKey, func(b Backend) (string, error) { return b.GetSettings().Playback.Autoplay, nil })
	return done && err == nil && mode == "off" && (s.st.repeat == "" || s.st.repeat == "off")
}

// queueSections is the panel's body, a windowed list (component_tracklist.go,
// aria.fm-i24e.19.9): what is playing as its first row, then a row for each
// upcoming track, the first of each part under the part's heading.
func (s *Shell) queueSections(c *ui.Context, st *queuePanel, w float32) {
	k := &s.k
	q := st.q
	cur := ""
	if s.st.track != nil {
		cur = s.st.track.URI
	}
	rows := queuePartsOf(q).rows(q)
	head := func() {
		if q.CurrentlyPlaying != nil {
			ui.Column(c.Key("now")).Margin(0, 0, 16, 0).FillWidth().Children(func() {
				s.queueHeading(c, "Now playing", 8)
				// isCurrent only when the player agrees with the snapshot: the
				// queue endpoint lags a track change by up to a poll.
				s.trackRow(c, "now-row", q.CurrentlyPlaying, trackRowOpts{
					dense:   true,
					current: cur == q.CurrentlyPlaying.URI,
					playing: cur == q.CurrentlyPlaying.URI && s.st.playing,
					onPlay:  s.playQueueAt,
				}, w)
			})
		}
		if len(rows) > 0 {
			return
		}
		// Nothing behind the playing song: say so, and what that means
		// where it is known, with the way to something to play.
		hint := ""
		if q.CurrentlyPlaying != nil && s.queueEnds() {
			hint = "Playback stops when this song ends."
		}
		s.emptyState(c, "queue-nothing", nil, 0, "Nothing queued.", hint, func() {
			b := ui.ButtonBase(c.Key("queue-find")).PaddingX(16).PaddingY(8).Radius(roundFull).
				Background(k.Card).BorderWidth(1).Label("Find something to play")
			border := k.Border
			if b.Hovered() {
				border = theme.WithAlpha(k.MutedForeground, 0.4)
			}
			if b.Clicked() {
				s.showPanel("")
				s.lyricsOpen = false
				s.nav.reset("search")
			}
			b.BorderColor(border).Children(func() {
				textSM.on(ui.Text(c, "Find something to play")).TextColor(k.Foreground)
			})
		})
	}
	// text-sm is the body's, so its text-[10px] headings stand in that
	// line: 10 × 20/14, not the 15 of the document's.
	list := textSM.on(s.headedList(c.Key("queue-list"), &st.list, len(rows),
		func(i int) string { return q.Queue[rows[i].at].URI },
		head,
		func(i int) {
			row, opts := rows[i], trackRowOpts{dense: true, onPlay: s.playQueueAt}
			if row.heading == "" {
				s.trackRow(c, "q", &q.Queue[row.at], opts, w)
				return
			}
			// A part after another stands off from it as the first does
			// from what is playing: mt-4, less the list's gap over this
			// row; and mb-2 under the heading.
			over := float32(16 - listGap)
			if i == 0 {
				over = 0
			}
			ui.Column(c.Key("part")).Margin(over, 0, 0, 0).FillWidth().Children(func() {
				s.queueHeading(c, row.heading, 8)
				s.trackRow(c, "q", &q.Queue[row.at], opts, w)
			})
		}, nil)).Grow(1).MinHeight(0).PaddingX(16).PaddingY(12).Gap(listGap)
	list.PaddingEnd(16 + s.gutterWhileOverflowing(c, "queue-list", list))
}

// queueHeading is the panel's section label, with the margin under it.
func (s *Shell) queueHeading(c *ui.Context, label string, under float32) {
	text10.on(ui.Text(c.Key("heading"), strings.ToUpper(label)).Margin(0, 0, under, 0)).
		LetterSpacing(1).TextColor(theme.WithAlpha(s.k.MutedForeground, 0.8)).SingleLine().MinWidth(0)
}

// playQueueAt starts the queue at a row rather than playing that one track in
// isolation: the rows after it are what you queued next (aria.fm-bq4w).
func (s *Shell) playQueueAt(uri string) {
	s.do("play-queue-at", "", func() error { return s.b.PlayQueueAt(uri) })
}
