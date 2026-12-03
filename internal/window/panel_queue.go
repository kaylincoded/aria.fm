package window

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerPanel("queue", (*Shell).queuePanel) }

// QueuePanel.tsx: the now-playing track plus the upcoming queue.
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

// queueSections is the panel's body, a windowed list (component_tracklist.go,
// aria.fm-i24e.19.9): what is playing and the "Next up" heading as its
// first row, then a row for each queued track.
func (s *Shell) queueSections(c *ui.Context, st *queuePanel, w float32) {
	k := &s.k
	q := st.q
	cur := ""
	if s.st.track != nil {
		cur = s.st.track.URI
	}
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
		ui.Column(c.Key("next")).Children(func() {
			if len(q.Queue) == 0 {
				s.queueHeading(c, "Next up (0)", 8)
				textXS.on(ui.Text(c, "Queue is empty.")).Italic().TextColor(theme.WithAlpha(k.MutedForeground, 0.6))
				return
			}
			// mb-2, less the list's gap under this row.
			s.queueHeading(c, "Next up ("+itoa(len(q.Queue))+")", 8-listGap)
		})
	}
	// text-sm is the body's, so its text-[10px] headings stand in that
	// line: 10 × 20/14, not the 15 of the document's.
	list := textSM.on(s.headedList(c.Key("queue-list"), &st.list, len(q.Queue),
		func(i int) string { return q.Queue[i].URI },
		head,
		func(i int) {
			s.trackRow(c, "q", &q.Queue[i], trackRowOpts{dense: true, onPlay: s.playQueueAt}, w)
		}, nil)).Grow(1).MinHeight(0).PaddingX(16).PaddingY(12).Gap(listGap)
	list.PaddingEnd(16 + s.gutterWhileOverflowing(c, "queue-list", list))
}

// queueHeading is the panel's section label, with the margin under it.
func (s *Shell) queueHeading(c *ui.Context, label string, under float32) {
	text10.on(ui.Text(c.Key("heading"), strings.ToUpper(label)).Margin(0, 0, under, 0)).
		LetterSpacing(1).TextColor(theme.WithAlpha(s.k.MutedForeground, 0.8))
}

// playQueueAt starts the queue at a row rather than playing that one track in
// isolation: the rows after it are what you queued next (aria.fm-bq4w).
func (s *Shell) playQueueAt(uri string) {
	s.do("play-queue-at", "", func() error { return s.b.PlayQueueAt(uri) })
}
