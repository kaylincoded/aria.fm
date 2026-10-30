package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

func init() { registerPanel("queue", (*shell).queuePanel) }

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
}

func queueState(s *shell) *queuePanel {
	return featureState(s, "queue", func() *queuePanel { return &queuePanel{} })
}

// setQueue takes a queue:state event, or a GetQueue answer, into the panel.
// nil is a queue the backend has nothing to say about, which shows as having
// nothing playing, as the event's null does.
func (s *shell) setQueue(q *types.Queue) { queueState(s).q = q }

func (s *shell) queuePanel(c *ui.Context, w float32) {
	k := &s.k
	st := queueState(s)
	if !s.queueOpen {
		st.fetched = false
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
	// The shell draws panels inside the content row, so it covers everything
	// above the NowPlayingBar rather than the window.
	ui.Column(c.Key("queue-panel")).Absolute().Top(0).Right(0).Bottom(0).Width(320).Background(k.card).
		BorderWidth(0, 0, 0, 1).BorderColor(k.border).
		Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Children(func() {
		ui.Row(c).Shrink(0).PaddingX(16).PaddingY(12).Justify(ui.SpaceBetween).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(k.border).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icon("list-music")).FontSize(14).TextColor(withAlpha(k.foreground, 0.9))
				ui.Text(c, "Queue").FontSize(textSM).FontWeight(500).TextColor(withAlpha(k.foreground, 0.9))
			})
			b := ui.ButtonBase(c.Key("close-queue")).Padding(4).Radius(rounded).Label("Close queue").Cursor(ui.CursorPointer)
			ink := withAlpha(k.mutedForeground, 0.8)
			if b.Hovered() {
				ink = k.foreground
			}
			if b.Clicked() {
				s.queueOpen = false
			}
			b.Children(func() { ui.Icon(c, icon("x")).FontSize(16).TextColor(ink) })
		})
		ui.Scroll(c.Key("queue-body")).Grow(1).MinHeight(0).PaddingX(16).PaddingY(12).Children(func() {
			if st.q == nil {
				s.emptyState(c, "queue-empty", thinIcon("list-music", 1.25), 32, "Nothing playing",
					"Start a track from your library or search and the queue will fill in here.", nil)
				return
			}
			s.queueSections(c, st.q, w)
		})
	})
}

func (s *shell) queueSections(c *ui.Context, q *types.Queue, w float32) {
	k := &s.k
	cur := ""
	if s.st.track != nil {
		cur = s.st.track.URI
	}
	if q.CurrentlyPlaying != nil {
		ui.Column(c.Key("now")).Margin(0, 0, 16, 0).Children(func() {
			s.queueHeading(c, "Now playing")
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
		s.queueHeading(c, "Next up ("+itoa(len(q.Queue))+")")
		if len(q.Queue) == 0 {
			ui.Text(c, "Queue is empty.").FontSize(textXS).Italic().TextColor(withAlpha(k.mutedForeground, 0.6))
			return
		}
		ui.Column(c).Gap(2).Children(func() {
			for i := range q.Queue {
				t := &q.Queue[i]
				s.trackRow(c, "q-"+t.URI+"-"+itoa(i), t, trackRowOpts{dense: true, onPlay: s.playQueueAt}, w)
			}
		})
	})
}

// queueHeading is the panel's section label.
func (s *shell) queueHeading(c *ui.Context, label string) {
	ui.Text(c.Key("heading"), strings.ToUpper(label)).Margin(0, 0, 8, 0).FontSize(text10).
		LetterSpacing(1).TextColor(withAlpha(s.k.mutedForeground, 0.8))
}

// playQueueAt starts the queue at a row rather than playing that one track in
// isolation: the rows after it are what you queued next (aria.fm-bq4w).
func (s *shell) playQueueAt(uri string) {
	s.do("play-queue-at", "", func() error { return s.b.PlayQueueAt(uri) })
}
