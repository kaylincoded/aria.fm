package window

import (
	"strings"

	"github.com/egoist/mygo/style"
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
	// opening the panel fetches once rather than every time it is shown.
	fetched bool
	// hadContent is App.tsx's queueHadContent: whether there has been
	// anything to show since the panel opened, so it closes when a queue
	// drains but not when it was empty on open (aria.fm-bq4w).
	hadContent bool
	// editing is closed once the last edit sent has been answered; the
	// next waits for it (panel_queue_edit.go).
	editing chan struct{}
	// drop is where a queued song dragged over the list would go.
	drop *ui.Signal[queueDrop]
}

func queueState(s *Shell) *queuePanel {
	return featureState(s, "queue", func() *queuePanel { return &queuePanel{drop: ui.NewSignal(queueDrop{})} })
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

func (s *Shell) queuePanel() {
	st := queueState(s)
	// closeDrainedQueue follows what it reads: whether there is anything to
	// show, and whether the panel is open.
	ui.Watch(bind(s, func() [2]bool { return [2]bool{s.queueCount() > 0 || s.st.track != nil, s.queueOpen} }), func(_, _ [2]bool) {
		open := s.queueOpen
		s.closeDrainedQueue(st)
		if s.queueOpen != open {
			s.touch()
		}
	})
	// The panel mounts as it opens and unmounts as it closes: it opens at
	// the top again.
	ui.Show(s.when(func() bool { return s.queueOpen }), func() { s.queueOpened(st) })
}

// queueOpened is the panel while it is open.
func (s *Shell) queueOpened(st *queuePanel) {
	k := &s.k
	ui.OnCleanup(func() { st.fetched = false })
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
	s.sidePanel("queue-panel", func() {
		ui.Row().Style(style.NoShrink(true), style.Padding(12, 16, 12, 16), style.Justify(style.SpaceBetween), style.Align(style.Center),
			style.BorderColor(s.color(func() style.Color { return k.Border })), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Icon(icon("list-music")).Style(style.FontSize(14), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
				textSM.on(ui.Text("Queue")).Style(style.FontWeight(500), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
			})
			s.panelClose("close-queue", "Close queue", func() { s.queueOpen = false })
		})
		ui.Show(s.when(func() bool { return st.q == nil }), func() {
			body := ui.ScrollView().Key("queue-body").Style(style.Grow(1), style.MinHeight(0), style.Padding(12, 16, 12, 16))
			gutter := s.gutterWhileOverflowing("queue-body", body)
			body.Style(style.PaddingRight(func() float32 { return 16 + gutter() }))
			body.Children(func() {
				s.emptyState("queue-empty", thinIcon("list-music", 1.25), 32, "Nothing playing",
					"Start a track from your library or search and the queue will fill in here.", nil)
			})
		}, func() { s.queueSections(st) })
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

// queueItem is one row of the panel's list: its head (what is playing,
// or that nothing is queued), or an upcoming track under its part's
// heading when it is the part's first. key names it: the head, or the
// track's URI and its place, so a track held twice is two rows with their
// own state, and a row's state follows its track as long as it keeps its
// place.
type queueItem struct {
	key string
	row queueRow
	t   *types.Track
}

// queueSections is the panel's body, a windowed list (aria.fm-i24e.19.9):
// what is playing as its first row, then a row for each upcoming track, the
// first of each part under the part's heading. The rows follow the queue
// in hand.
func (s *Shell) queueSections(st *queuePanel) {
	items := bind(s, func() []queueItem {
		q := st.q
		if q == nil {
			return nil
		}
		rows := queuePartsOf(q).rows(q)
		items := make([]queueItem, 0, len(rows)+1)
		items = append(items, queueItem{key: "head"})
		ids := queueRowIDs(q)
		for i, row := range rows {
			// A row the listener can edit is keyed by its id, which
			// follows it as it moves (aria.fm-0hrx.9).
			key := q.Queue[row.at].URI + "#" + itoa(i)
			if id := ids[row.at]; id != "" {
				key = queuedKey(id)
			}
			items = append(items, queueItem{key: key, row: row, t: &q.Queue[row.at]})
		}
		return items
	})
	// text-sm is the body's, so its text-[10px] headings stand in that
	// line: 10 × 20/14, not the 15 of the document's.
	var to *trackOptions
	list := ui.List(items, func(it queueItem) string { return it.key }, func(it queueItem, r ui.ListRow) {
		if it.key == "head" {
			// What is playing heads the list; it is no option of it
			// (aria.fm-q8sq).
			r.Element().Role(ui.RoleGroup)
			s.queueHead(st)
			return
		}
		r.Element().Label(it.t.Name)
		opts := trackRowOpts{dense: true, onPlay: s.playQueueAt, list: to, listKey: it.key}
		if id := queuedID(it.key); id != "" {
			opts.onRemove = func() { s.removeQueued(st, id) }
			opts.menuTop = func() []menuItem { return s.queueMenu(st, id) }
			opts.dragRow = func(row ui.Element) { s.dragQueued(row, id) }
		}
		s.takesQueuedDrop(st, r.Element(), it.key, items)
		if it.row.heading == "" {
			s.trackRow("q", it.t, opts)
			return
		}
		// A part after another stands off from it as the first does
		// from what is playing: mt-4, less the list's gap over this
		// row; and mb-2 under the heading.
		ui.Column().Key("part").Style(style.Margin(func() style.Edges {
			if r.Index() == 1 {
				return style.Pad(0)
			}
			return style.Pad(16-listGap, 0, 0, 0)
		}), style.Width(style.Fill)).Children(func() {
			if q := st.q; queuedID(it.key) != "" || q != nil && q.EditNote != "" && len(q.QueuedAt) > 0 && q.QueuedAt[0] == it.row.at {
				s.queuedHeading(st, it.row.heading)
			} else {
				s.queueHeading(it.row.heading, 8)
			}
			s.trackRow("q", it.t, opts)
		})
	})
	to = selectTracks(s, list, queueListLabel, func() []string {
		its := items()
		ks := make([]string, len(its))
		for i, it := range its {
			ks[i] = it.key
		}
		return ks
	}, func(key string) bool { return key != "head" })
	// The keys edit the chosen queued song: Delete takes it out, Alt+Up
	// and Alt+Down move it.
	chosen := func(fn func(id string)) func() {
		return func() {
			if id := queuedID(to.sel.Peek()); id != "" {
				s.act(func() { fn(id) })()
			}
		}
	}
	list.OnShortcut(0, ui.KeyDelete, chosen(func(id string) { s.removeQueued(st, id) }))
	list.OnShortcut(0, ui.KeyBackspace, chosen(func(id string) { s.removeQueued(st, id) }))
	list.OnShortcut(ui.Alt, ui.KeyUp, chosen(func(id string) { s.moveQueuedBy(st, id, -1) }))
	list.OnShortcut(ui.Alt, ui.KeyDown, chosen(func(id string) { s.moveQueuedBy(st, id, 1) }))
	el := textSM.on(list.Element).Style(style.Grow(1), style.MinHeight(0), style.Padding(12, 16, 12, 16), style.Gap(listGap))
	// The gutter an overflow brought is let go when the rows change, as
	// the Preferences pane's is with its tab: a queue that drains to fit
	// in a panel of the same size kept it (aria.fm-gt8g.19).
	gutter := s.gutterWhileOverflowing("queue-list", el, func() any {
		var b strings.Builder
		for _, it := range items() {
			b.WriteString(it.key)
			b.WriteByte(0)
		}
		return b.String()
	})
	el.Style(style.PaddingRight(func() float32 { return 16 + gutter() }))
}

// queueHeadShown is what the list's head shows, which it is made again
// for: what is playing, whether the player agrees it is, and whether
// anything follows it.
type queueHeadShown struct {
	uri              string
	current, playing bool
	rows             bool
	ends             bool
}

// queueHead is the list's first row: what is playing, and below it, with
// nothing behind it, that nothing is queued.
func (s *Shell) queueHead(st *queuePanel) {
	shown := bind(s, func() queueHeadShown {
		q := st.q
		if q == nil {
			return queueHeadShown{}
		}
		cur := ""
		if s.st.track != nil {
			cur = s.st.track.URI
		}
		var h queueHeadShown
		if q.CurrentlyPlaying != nil {
			h.uri = q.CurrentlyPlaying.URI
			// isCurrent only when the player agrees with the snapshot: the
			// queue endpoint lags a track change by up to a poll.
			h.current = cur == h.uri
			h.playing = h.current && s.st.playing
		}
		h.rows = len(queuePartsOf(q).rows(q)) > 0
		h.ends = !h.rows && q.CurrentlyPlaying != nil && s.queueEnds()
		return h
	})
	ui.DynamicOn(shown, func(h queueHeadShown) {
		q := st.q
		if q == nil {
			return
		}
		if q.CurrentlyPlaying != nil {
			ui.Column().Key("now").Style(style.Margin(0, 0, 16, 0), style.Width(style.Fill)).Children(func() {
				s.queueHeading("Now playing", 8)
				s.trackRow("now-row", q.CurrentlyPlaying, trackRowOpts{
					dense:   true,
					current: fixed(h.current),
					playing: fixed(h.playing),
					onPlay:  s.playQueueAt,
				})
			})
		}
		if h.rows {
			return
		}
		// Nothing behind the playing song: say so, and what that means
		// where it is known, with the way to something to play.
		hint := ""
		if h.ends {
			hint = "Playback stops when this song ends."
		}
		s.emptyState("queue-nothing", nil, 0, "Nothing queued.", hint, func() {
			s.findSomething("queue-find", func() {
				s.showPanel("")
				s.lyricsOpen = false
				s.nav.reset("search")
			})
		})
	})
}

// findSomething is the panels' way out of having nothing: a pill that
// leads to Search, its border brightening under the pointer. fn is what it
// does, as a handler.
func (s *Shell) findSomething(key string, fn func()) {
	k := &s.k
	ui.ButtonBase().Key(key).Style(style.Padding(8, 16, 8, 16), style.Radius(roundFull), style.BorderWidth(1),
		s.themed(func() style.Attr {
			return style.Of(style.Background(k.Card), style.BorderColor(k.Border), style.Hover(style.BorderColor(theme.WithAlpha(k.MutedForeground, 0.4))))
		})).Label("Find something to play").OnClick(s.act(fn)).Children(func() {
		textSM.on(ui.Text("Find something to play")).Style(style.TextColor(s.color(func() style.Color { return k.Foreground })))
	})
}

// queueHeading is the panel's section label, with the margin under it.
func (s *Shell) queueHeading(label string, under float32) {
	k := &s.k
	text10.on(ui.Text(strings.ToUpper(label)).Key("heading").Style(style.Margin(0, 0, under, 0))).
		Style(style.LetterSpacing(1), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })), style.SingleLine(true), style.MinWidth(0))
}

// playQueueAt starts the queue at a row rather than playing that one track in
// isolation: the rows after it are what you queued next (aria.fm-bq4w).
func (s *Shell) playQueueAt(uri string) {
	s.do("play-queue-at", "", func() error { return s.b.PlayQueueAt(uri) })
}
