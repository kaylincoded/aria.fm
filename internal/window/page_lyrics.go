package window

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerPage("lyrics", (*Shell).lyricsPage) }

// LyricsPage.tsx: the currently-playing track's lyrics, with the active-line
// highlight and auto-scroll for LINE_SYNCED tracks; UNSYNCED tracks are a
// plain centered list.
//
// Position model: the backend's playback:state ticks every 2s and nowPlaying
// interpolates between them while it plays, freezing on pause, which is the
// component's virtual clock. Active line = the largest i where
// lines[i].startTimeMs <= that position. A manual scroll pauses auto-follow
// for lyricsAutoResume so the listener can read ahead.

const (
	// lyricsScrollDur is SCROLL_DURATION_MS: the per-line opacity/translate
	// fade, which the auto-follow scroll rides too.
	lyricsScrollDur = 900 * time.Millisecond
	// lyricsAutoResume is AUTO_RESUME_MS: how long auto-follow stays off
	// after a manual scroll.
	lyricsAutoResume = 5 * time.Second
	// lyricsTick is the component's 15Hz reconcile: the highlight only
	// changes on line boundaries, so this is imperceptible for it and far
	// cheaper than a frame per refresh.
	lyricsTick = 66 * time.Millisecond
)

// lyricsEase is SCROLL_EASE, Apple's standard spring-out cubic-bezier, on
// both the line fades and the scroll, so motion and brightness stay in
// lockstep. The component evaluates the curve in JS because the DOM's smooth
// scroll has a curve of its own; ScrollTo takes this one.
var (
	lyricsEase   = ui.CubicBezier(0.32, 0.72, 0, 1)
	lyricsMotion = ui.Animation{Duration: lyricsScrollDur, Ease: lyricsEase}
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// lyricsState is the component's refs and state: where the scroller is, the
// active line, the boxes the frame before laid the lines out in, and the
// window in which scroll changes are still the tail of our own ScrollTo
// rather than the listener's wheel.
type lyricsState struct {
	scroll   ui.ScrollState
	forURI   string
	startMs  []int
	synced   bool
	active   int
	rects    []ui.Rect
	viewport ui.Rect

	programmaticUntil time.Time
	lastY             float32
	gliding           bool
	autoPaused        bool
	resumeAt          time.Time
	lastFocus         int
	placed            bool
}

func (s *Shell) lyricsPage(_ route, w float32) {
	k := &s.k
	ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		s.lyricsBody(w)
		// The visible way out; Escape does the same thing (the shell handles
		// it, since lyrics is a toggle rather than a nav-stack entry).
		// Lyrics hides the BackBar, so without this the only exit anyone can
		// see is the transport's mic — a toggle that doesn't announce it is
		// currently on (aria.fm-df1h). Sits outside the scroller so it stays
		// put as the lyrics follow the track, and right-4 clears the
		// scrollbar rather than sitting under it.
		b := ui.ButtonBase().Key("close-lyrics").Style(style.Position(style.Absolute), style.Right(16), style.Top(12), style.Padding(6), style.Radius(roundMD)).
			Label("Close lyrics").Tooltip("Close lyrics")
		ink := theme.WithAlpha(k.MutedForeground, 0.7)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			ink = k.Foreground
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(theme.WithAlpha(k.Secondary, 0.6))
		}
		b.OnClick(func() {
			s.closeLyrics()
		})
		b.Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("x")).Style(style.FontSize(18), style.TextColor(ink))
		})
	})
}

// lyricsBody is LyricsBody: one of the states, or the lines themselves.
func (s *Shell) lyricsBody(w float32) {
	k := &s.k
	t := s.st.track
	if t == nil {
		s.rig.lyrics("no-track", nil, nil)
		s.lyricsShell("no-track", func() {
			s.emptyState("empty", thinIcon("music-2", 1.25), 40,
				"Nothing playing", "Start a track to see its lyrics here.", nil)
		})
		return
	}
	key := "lyrics:" + t.URI
	ly, done, err := load(s, key, func(b Backend) (*types.Lyrics, error) { return b.GetLyrics(t.URI) })
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case !done:
		s.rig.lyrics("loading", nil, nil)
		s.lyricsShell("loading", func() {
			ui.Row().Style(style.Padding(64, 0, 64, 0), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(strings.ToUpper("loading…"))).Style(style.LetterSpacing(1.2), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)))
			})
		})
	case err != nil:
		s.rig.lyrics("error", nil, err)
		s.lyricsShell("error", func() {
			s.emptyState("empty", thinIcon("music-2", 1.25), 40, "Lyrics failed to load", err.Error(), func() {
				b := ui.ButtonBase().Key("retry").Style(style.Padding(6, 12, 6, 12), style.Radius(rounded)).Label("Retry")
				bg := k.Secondary
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if b.Hovered() {
					bg = theme.WithAlpha(k.Secondary, 0.8)
				}
				b.OnClick(func() {
					s.forget(key)
				})
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(bg).Children(func() {
					ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(icon("refresh-cw")).Style(style.FontSize(12), style.TextColor(k.Foreground))
						textXS.on(ui.Text("Retry"))
					})
				})
			})
		})
	case ly == nil:
		s.rig.lyrics("unavailable", nil, nil)
		s.lyricsShell("unavailable", func() {
			s.emptyState("empty", thinIcon("music-2", 1.25), 40,
				"No lyrics available", "Spotify doesn't have lyrics for this track.", nil)
		})
	case len(ly.Lines) == 0:
		// The same title with no hint: the blob arrived, and is empty.
		s.rig.lyrics("no-lines", ly, nil)
		s.lyricsShell("no-lines", func() {
			s.emptyState("empty", thinIcon("music-2", 1.25), 40, "No lyrics available", "", nil)
		})
	default:
		s.rig.lyrics("lines", ly, nil)
		s.lyricsLines(t.URI, ly, w)
	}
}

// lyricsShell is ScrollShell: the states scroll, so a long error message is
// reachable.
func (s *Shell) lyricsShell(key string, fn func()) {
	el := ui.ScrollView().Key("shell-"+key).Style(style.Grow(1), style.MinHeight(0))
	// TODO(mygo 1.0): .PaddingEnd is an attribute now: put s.PaddingEnd(…) in the element's Style, given a signal or a function of the state
	el.PaddingEnd(s.gutterWhileOverflowing("lyrics-shell-"+key, el))
	el.Children(fn)
}

// lyricsLines is LyricsLines: the UNSYNCED list, or the synced field with
// the brightness band and the auto-follow.
func (s *Shell) lyricsLines(uri string, ly *types.Lyrics, w float32) {
	c := ui.Current()
	st := featureState(s, "lyrics", func() *lyricsState { return &lyricsState{active: -1, lastFocus: -1} })
	// Pre-parse startTimeMs once per lyrics blob, as the component's memo
	// does: Spotify's wire format is ms-as-string.
	if st.forURI != uri {
		*st = lyricsState{forURI: uri, active: -1, lastFocus: -1}
		st.startMs = make([]int, len(ly.Lines))
		for i := range ly.Lines {
			ms, _ := strconv.Atoi(ly.Lines[i].StartTimeMs)
			st.startMs[i] = ms
			if i > 0 && ms > 0 {
				st.synced = true
			}
		}
		st.synced = st.synced && ly.SyncType == "LINE_SYNCED"
	}
	if len(st.rects) != len(ly.Lines) {
		st.rects = make([]ui.Rect, len(ly.Lines))
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !st.synced {
		// UNSYNCED path: classic static scroll. No transforms, no focus.
		plain := ui.ScrollView().Key("lyrics-plain").Style(style.Grow(1), style.MinHeight(0))
		// TODO(mygo 1.0): .PaddingEnd is an attribute now: put s.PaddingEnd(…) in the element's Style, given a signal or a function of the state
		plain.PaddingEnd(s.gutterWhileOverflowing("lyrics-plain", plain))
		plain.Children(func() {
			ui.Column().Style(style.AlignSelf(style.Center), style.MaxWidth(672), style.Padding(48, 32, 48, 32), style.Gap(20)).Children(func() {
				for i := range ly.Lines {
					text := strings.TrimSpace(ly.Lines[i].Words)
					if text == "" {
						ui.Box().Key(i).Style(style.Height(8))
						continue
					}
					lyricsLine(i, text, w).Style(style.Opacity(0.9))
				}
				s.lyricsProvider(ly, "unsynced")
			})
		})
		return
	}

	// SYNCED path. The active line is the largest i that has started; -1 is
	// pre-roll, before the first one does.
	now := c.Now()
	st.active = findActiveLine(st.startMs, s.st.positionMs(now))
	// Focus is the active line; pre-roll anchors to line 0 so the first lyric
	// is centered before it lights up.
	focus := max(st.active, 0)

	// The user scrolling stops a ScrollTo, and the next change of Y must then
	// read as theirs rather than as our animation's tail.
	if st.gliding && !st.scroll.Scrolling() {
		st.programmaticUntil = time.Time{}
	}
	if st.scroll.Y != st.lastY && now.After(st.programmaticUntil) {
		st.autoPaused, st.resumeAt = true, now.Add(lyricsAutoResume)
	}
	// The pause ending recenters by itself, as the component's effect on
	// [focusIndex, autoPaused] does: waiting for the next line would leave the
	// page where the listener put it, for good while playback is paused.
	resumed := false
	if st.autoPaused && !now.Before(st.resumeAt) {
		st.autoPaused, resumed = false, true
	}

	// Top and bottom padding of 50vh, so the first and last line can both
	// reach the viewport's center.
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, wh := c.Size()
	pad := wh / 2
	vp := ui.ScrollView().Key("lyrics-synced").Style(style.Grow(1), style.MinHeight(0))
	// TODO(mygo 1.0): .PaddingEnd is an attribute now: put s.PaddingEnd(…) in the element's Style, given a signal or a function of the state
	vp.PaddingEnd(overflowGutter(vp, &st.scroll))
	vp.Children(func() {
		// TODO(mygo 1.0): .Padding(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.AlignSelf(style.Center), style.MaxWidth(672), style.Padding(pad, 32, pad, 32), style.Gap(20)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i := range ly.Lines {
				text := strings.TrimSpace(ly.Lines[i].Words)
				if text == "" {
					st.rects[i] = ui.Box().Key(i).Style(style.Height(8)).Bounds()
					continue
				}
				// Pre-roll: shift the brightness band so line 0 reads as
				// "upcoming" rather than "active" until it actually plays.
				dist := abs(i - st.active)
				if st.active < 0 {
					dist = min(i+1, 5)
				}
				el := lyricsLine(i, text, w)
				// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 - distanceOpacity(dist) was left out)
				// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
				el.AnimatePose(style.Transform{
					Y:     distanceLift(dist),
					Scale: distanceScale(dist),
				}, lyricsMotion)
				st.rects[i] = el.Bounds()
			}
			s.lyricsProvider(ly, "synced")
		})
	})
	was := st.viewport
	st.viewport = vp.Bounds()

	switch {
	case st.viewport.H == 0:
		// Nothing laid out yet; the first frame that lays it out centers.
	case !st.placed:
		st.placed = true
		st.recenter(focus, now, true)
	case st.viewport.W != was.W || st.viewport.H != was.H:
		// The resize path: re-center at once rather than animating across a
		// layout the listener just changed.
		st.recenter(focus, now, true)
	case !st.autoPaused && (focus != st.lastFocus || resumed):
		st.recenter(focus, now, false)
	}
	st.lastFocus, st.lastY, st.gliding = focus, st.scroll.Y, st.scroll.Scrolling()

	// Reconcile the highlight while the track runs, and wake once auto-follow
	// is due to resume. Paused, the page asks for no frames at all.
	if s.st.playing {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(lyricsTick)
	}
	if st.autoPaused {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(st.resumeAt.Sub(now))
	}
}

// recenter scrolls the focus line to the viewport's center, on the line
// fades' duration and curve, or at once for the first placement and a resize.
func (st *lyricsState) recenter(focus int, now time.Time, instant bool) {
	if focus < 0 || focus >= len(st.rects) {
		return
	}
	t, v := st.rects[focus], st.viewport
	if t.H == 0 || v.H == 0 {
		return
	}
	delta := t.Y + t.H/2 - (v.Y + v.H/2)
	if instant {
		st.programmaticUntil = now.Add(100 * time.Millisecond)
		st.scroll.Y += delta
		st.lastY = st.scroll.Y
		return
	}
	if delta < 1 && delta > -1 {
		return
	}
	st.programmaticUntil = now.Add(lyricsScrollDur + 150*time.Millisecond)
	st.scroll.ScrollTo(0, st.scroll.Y+delta, lyricsMotion)
}

// lyricsLine is LINE_BASE, the one type every line is set in; brightness and
// motion come from the pose, as they come from inline styles in the DOM so
// they are composited rather than restyled.
func lyricsLine(i int, text string, w float32) ui.Element {
	size := textXL
	if w >= bpMD {
		size = text2XL
	}
	return size.on(ui.Text(text).Key(i)).Style(style.LineHeight(1.625), style.FontWeight(500), style.TextAlign(style.Center))
}

// lyricsProvider is the footer naming where the lyrics came from and whether
// they follow the track.
func (s *Shell) lyricsProvider(ly *types.Lyrics, sync string) {
	provider := ly.Provider
	if provider == "" {
		provider = "lyrics"
	}
	// TODO(mygo 1.0): .TextColor(theme.WithAlpha(s.k.MutedForeground, 0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	text10.on(ui.Text(strings.ToUpper(provider+" · "+sync)).Key("provider").Style(style.Margin(40, 0, 0, 0))).Style(style.LetterSpacing(1), style.TextColor(theme.WithAlpha(s.k.MutedForeground, 0.4)), style.TextAlign(style.Center))
}

// findActiveLine is findActiveIndex: the largest i where startMs[i] <= ms, by
// binary search, and -1 when no line has started yet (pre-roll).
func findActiveLine(startMs []int, ms int) int {
	lo, hi, ans := 0, len(startMs)-1, -1
	for lo <= hi {
		mid := (lo + hi) / 2
		if startMs[mid] <= ms {
			ans, lo = mid, mid+1
		} else {
			hi = mid - 1
		}
	}
	return ans
}

// distanceOpacity maps distance-from-active to an opacity. Tuned for
// Apple-Music feel: slow falloff in the focus band, steeper falloff for
// context lines, a hard floor for far lines.
func distanceOpacity(dist int) float32 {
	switch {
	case dist <= 0:
		return 1
	case dist == 1:
		return 0.7
	case dist == 2:
		return 0.5
	case dist == 3:
		return 0.35
	}
	return 0.22
}

// distanceScale gives the active line a subtle lift, which also masks
// micro-stutter in the opacity fade.
func distanceScale(dist int) float32 {
	if dist <= 0 {
		return 1.04
	}
	return 1
}

func distanceLift(dist int) float32 {
	if dist <= 0 {
		return -2
	}
	return 0
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// openLyrics shows the lyrics in the side panel's place, remembering the
// panel, so closing them goes back to what was showing (aria.fm-0hrx.28).
func (s *Shell) openLyrics() {
	s.lyricsFrom = s.openPanel()
	s.lyricsOpen = true
	s.showPanel("")
}

// closeLyrics leaves the lyrics for what was showing before them: the page
// under them, and the side panel they were opened from.
func (s *Shell) closeLyrics() {
	s.lyricsOpen = false
	s.showPanel(s.lyricsFrom)
	s.lyricsFrom = ""
}
