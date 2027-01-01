package window

import (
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
	// lyricsTick is the component's 15Hz reconcile, kept as the shortest
	// wait for the next line: the highlight only changes on line
	// boundaries, which a timer wakes the page for (lyricsLines).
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

// lyricsState is the component's refs and state, for one song's lines:
// where the scroller is, the lines, and the window in which scroll changes
// are still the tail of our own ScrollTo rather than the listener's wheel.
type lyricsState struct {
	scroll   *ui.ScrollState
	vp       ui.Element
	lines    []ui.Element
	startMs  []int
	synced   bool
	lastSize ui.Size

	programmaticUntil time.Time
	// glideTo is where our last ScrollTo was headed, within the scroll's
	// range: a glide that stops anywhere else was stopped by the listener.
	glideTo    float32
	autoPaused bool
	resumeAt   time.Time
	resume     func()
	placed     bool
	// active is the active line, a binding; -1 in pre-roll.
	active func() int
}

// lyricsShowing is where the lines' state is kept while they show, for
// what reads it from outside the page (its tests).
type lyricsShowing struct{ cur *lyricsState }

func (s *Shell) lyricsPage(_ route) {
	k := &s.k
	// Under a cover the lyrics sit on its color (aria.fm-kw5t.1).
	ui.Column().Style(style.Grow(1), style.MinHeight(0), s.glowFill()).Children(func() {
		s.evenly(s.glowStops)
		s.lyricsBody()
		// The visible way out; Escape does the same thing (the shell handles
		// it, since lyrics is a toggle rather than a nav-stack entry).
		// Lyrics hides the BackBar, so without this the only exit anyone can
		// see is the transport's mic — a toggle that doesn't announce it is
		// currently on (aria.fm-df1h). Sits outside the scroller so it stays
		// put as the lyrics follow the track, and right-4 clears the
		// scrollbar rather than sitting under it.
		b := ui.ButtonBase().Key("close-lyrics").Group().Style(style.Position(style.Absolute), style.Right(16), style.Top(12), style.Padding(6), style.Radius(roundMD),
			s.themed(func() style.Attr { return style.Hover(style.Background(theme.WithAlpha(k.Secondary, 0.6))) })).
			Label("Close lyrics").Tooltip("Close lyrics")
		b.OnClick(s.act(s.closeLyrics))
		b.Children(func() {
			ui.Icon(icon("x")).Style(style.FontSize(18), s.inkOf(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.7) }, func() style.Color { return k.Foreground }))
		})
	})
}

// lyricsShown is which of LyricsBody's states the page is in, for which
// song: it is made again when either changes.
type lyricsShown struct {
	uri, state string
}

// lyricsBody is LyricsBody: one of the states, or the lines themselves.
func (s *Shell) lyricsBody() {
	k := &s.k
	read := func(t *types.Track) (*types.Lyrics, bool, error) {
		return load(s, "lyrics:"+t.URI, func(b Backend) (*types.Lyrics, error) { return b.GetLyrics(t.URI) })
	}
	shown := bind(s, func() lyricsShown {
		t := s.st.track
		if t == nil {
			return lyricsShown{state: "no-track"}
		}
		if t.IsEpisode() {
			return lyricsShown{t.URI, "episode"}
		}
		if s.readsWait() {
			return lyricsShown{t.URI, "loading"}
		}
		ly, done, err := read(t)
		switch {
		case !done:
			return lyricsShown{t.URI, "loading"}
		case err != nil:
			return lyricsShown{t.URI, "error"}
		case ly == nil:
			return lyricsShown{t.URI, "unavailable"}
		case len(ly.Lines) == 0:
			return lyricsShown{t.URI, "no-lines"}
		}
		return lyricsShown{t.URI, "lines"}
	})
	ui.DynamicOn(shown, func(v lyricsShown) {
		t := s.st.track
		var ly *types.Lyrics
		var err error
		if t != nil && !t.IsEpisode() {
			ly, _, err = read(t)
		}
		s.rig.lyrics(v.state, ly, err)
		switch v.state {
		case "no-track":
			s.lyricsShell("no-track", func() {
				s.emptyState("empty", thinIcon("music-2", 1.25), 40,
					"Nothing playing", "Start a track to see its lyrics here.", nil)
			})
		case "loading":
			s.lyricsShell("loading", func() {
				ui.Row().Style(style.Padding(64, 0, 64, 0), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
					textXS.on(ui.Text(strings.ToUpper("loading…"))).Style(style.LetterSpacing(1.2), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.6) })))
				})
			})
		case "error":
			key := "lyrics:" + v.uri
			s.lyricsShell("error", func() {
				s.emptyState("empty", thinIcon("music-2", 1.25), 40, "Lyrics failed to load", err.Error(), func() {
					b := ui.ButtonBase().Key("retry").Style(style.Padding(6, 12, 6, 12), style.Radius(rounded),
						s.themed(func() style.Attr {
							return style.Of(style.Background(k.Secondary), style.Hover(style.Background(theme.WithAlpha(k.Secondary, 0.8))))
						})).Label("Retry")
					b.OnClick(s.act(func() {
						s.forget(key)
					}))
					b.Children(func() {
						ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
							ui.Icon(icon("refresh-cw")).Style(style.FontSize(12), style.TextColor(s.color(func() style.Color { return k.Foreground })))
							textXS.on(ui.Text("Retry"))
						})
					})
				})
			})
		case "episode":
			s.lyricsShell("episode", func() {
				s.emptyState("empty", thinIcon("podcast", 1.25), 40, "No lyrics for podcasts", "", nil)
			})
		case "unavailable":
			s.lyricsShell("unavailable", func() {
				s.emptyState("empty", thinIcon("music-2", 1.25), 40,
					"No lyrics available", "Spotify doesn't have lyrics for this track.", nil)
			})
		case "no-lines":
			// The same title with no hint: the blob arrived, and is empty.
			s.lyricsShell("no-lines", func() {
				s.emptyState("empty", thinIcon("music-2", 1.25), 40, "No lyrics available", "", nil)
			})
		default:
			s.lyricsLines(ly)
		}
	})
}

// lyricsShell is ScrollShell: the states scroll, so a long error message is
// reachable.
func (s *Shell) lyricsShell(key string, fn func()) {
	el := ui.ScrollView().Key("shell-" + key)
	gutter := s.gutterWhileOverflowing("lyrics-shell-"+key, el)
	el.Style(style.Grow(1), style.MinHeight(0), style.PaddingRight(gutter))
	el.Children(fn)
}

// lyricsLines is LyricsLines: the UNSYNCED list, or the synced field with
// the brightness band and the auto-follow. It is made once for a song's
// lines; the band and the scroll follow the clock from there.
func (s *Shell) lyricsLines(ly *types.Lyrics) {
	c := ui.Current()
	// Pre-parse startTimeMs once per lyrics blob, as the component's memo
	// does: Spotify's wire format is ms-as-string.
	st := &lyricsState{scroll: ui.NewScrollState(), active: func() int { return -1 }}
	st.startMs, st.synced = lyricTimes(ly)
	featureState(s, "lyrics", func() *lyricsShowing { return &lyricsShowing{} }).cur = st

	if !st.synced {
		// UNSYNCED path: classic static scroll. No transforms, no focus.
		plain := ui.ScrollView().Key("lyrics-plain")
		gutter := s.gutterWhileOverflowing("lyrics-plain", plain)
		plain.Style(style.Grow(1), style.MinHeight(0), style.PaddingRight(gutter))
		plain.Children(func() {
			ui.Column().Style(style.AlignSelf(style.Center), style.MaxWidth(672), style.Padding(48, 32, 48, 32), style.Gap(20)).Children(func() {
				for i := range ly.Lines {
					text := strings.TrimSpace(ly.Lines[i].Words)
					if text == "" {
						ui.Box().Key(i).Style(style.Height(8))
						continue
					}
					s.lyricsLine(i, text).Style(style.Opacity(0.9))
				}
				s.lyricsProvider(ly, "unsynced")
			})
		})
		return
	}

	// SYNCED path. The active line is the largest i that has started; -1 is
	// pre-roll, before the first one does. It is read again as the next
	// line starts, which a timer wakes it for, and as the clock is moved.
	wake := ui.NewSignal(0)
	active := bind(s, func() int {
		wake.Get()
		return findActiveLine(st.startMs, s.st.positionMs(c.Now()))
	})
	st.active = active
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
		if st.resume != nil {
			st.resume()
		}
	})
	ui.Watch(bind(s, func() nowLyricWake {
		next := active() + 1
		if !s.st.playing || next >= len(st.startMs) {
			return nowLyricWake{}
		}
		return nowLyricWake{next: next, taken: s.st.clk.takenAt, on: true}
	}), func(v, _ nowLyricWake) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if !v.on {
			return
		}
		pos := s.st.positionMs(c.Now())
		cancel = c.After(max(time.Duration(st.startMs[v.next]-pos)*time.Millisecond, lyricsTick), func() { wake.Set(wake.Peek() + 1) })
	})

	// Top and bottom padding of 50vh, so the first and last line can both
	// reach the viewport's center.
	win := c.Size()
	pad := func() float32 { return win.Get().Height / 2 }
	st.vp = ui.ScrollView().Key("lyrics-synced").TrackScroll(st.scroll)
	st.vp.Style(style.Grow(1), style.MinHeight(0), style.PaddingRight(func() float32 {
		// The bar's room while there is something to scroll
		// (gutterWhileOverflowing).
		if st.scroll.MaxY() > 0.5 {
			return scrollGutter
		}
		return 0
	}))
	st.lines = make([]ui.Element, len(ly.Lines))
	st.vp.Children(func() {
		ui.Column().Style(style.AlignSelf(style.Center), style.MaxWidth(672), style.PaddingTop(pad), style.PaddingBottom(pad),
			style.PaddingLeft(32), style.PaddingRight(32), style.Gap(20)).Children(func() {
			for i := range ly.Lines {
				text := strings.TrimSpace(ly.Lines[i].Words)
				if text == "" {
					st.lines[i] = ui.Box().Key(i).Style(style.Height(8))
					continue
				}
				// Pre-roll: shift the brightness band so line 0 reads as
				// "upcoming" rather than "active" until it actually plays.
				dist := func() int {
					a := active()
					if a < 0 {
						return min(i+1, 5)
					}
					return abs(i - a)
				}
				st.lines[i] = s.lyricsLine(i, text).Style(lyricsPose,
					style.Opacity(func() float32 { return distanceOpacity(dist()) }),
					style.Y(func() float32 { return distanceLift(dist()) }),
					style.Scale(func() float32 { return distanceScale(dist()) }))
			}
			s.lyricsProvider(ly, "synced")
		})
	})

	// Focus is the active line; pre-roll anchors to line 0 so the first lyric
	// is centered before it lights up.
	focus := func() int { return max(active(), 0) }

	// The listener scrolling pauses the auto-follow. A change of Y while our
	// own ScrollTo glides, or in the moment after an instant one, is ours;
	// the user scrolling stops a ScrollTo, and the next change of Y then
	// reads as theirs. A wheel's step moves Y as it stops the glide, in
	// the same change, so a glide that stops short of where it was headed
	// was stopped by the listener, and that change is theirs (aria.fm-gt8g).
	ui.Watch(func() lyricsScroll { return lyricsScroll{st.scroll.Y(), st.scroll.Scrolling()} }, func(v, prev lyricsScroll) {
		if prev.gliding && !v.gliding {
			st.programmaticUntil = time.Time{}
			if d := v.y - st.glideTo; d < 1 && d > -1 {
				return
			}
		}
		now := c.Now()
		if v.y == prev.y || v.gliding || !now.After(st.programmaticUntil) {
			return
		}
		st.autoPaused, st.resumeAt = true, now.Add(lyricsAutoResume)
		// The pause ending recenters by itself, as the component's effect
		// on [focusIndex, autoPaused] does: waiting for the next line would
		// leave the page where the listener put it, for good while playback
		// is paused.
		if st.resume != nil {
			st.resume()
		}
		st.resume = c.After(lyricsAutoResume, func() {
			st.resume = nil
			st.autoPaused = false
			st.recenter(ui.Untrack(focus), c.Now(), false)
		})
	})
	// The first layout centers, and a resize re-centers at once rather than
	// animating across a layout the listener just changed.
	ui.Watch(st.vp.Size().Get, func(size, _ ui.Size) {
		if size.Height == 0 {
			// Nothing laid out yet; the first layout centers.
			return
		}
		if !st.placed || size != st.lastSize {
			st.placed = true
			st.recenter(ui.Untrack(focus), c.Now(), true)
		}
		st.lastSize = size
	})
	ui.Watch(focus, func(f, _ int) {
		if st.placed && !st.autoPaused {
			st.recenter(f, c.Now(), false)
		}
	})
}

// lyricsPose is how a synced line moves between its places in the band:
// on the line fades' duration and curve, its brightness with it.
var lyricsPose = ui.Animate(&ui.Transition{Animation: lyricsMotion, Opacity: true, Pose: true})

// lyricsScroll is where the synced field is scrolled, and whether our own
// ScrollTo is gliding it there.
type lyricsScroll struct {
	y       float32
	gliding bool
}

// recenter scrolls the focus line to the viewport's center, on the line
// fades' duration and curve, or at once for the first placement and a resize.
func (st *lyricsState) recenter(focus int, now time.Time, instant bool) {
	if focus < 0 || focus >= len(st.lines) {
		return
	}
	t, v := st.lines[focus].LayoutBounds(), st.vp.LayoutBounds()
	if t.H == 0 || v.H == 0 {
		return
	}
	delta := t.Y + t.H/2 - (v.Y + v.H/2)
	y := ui.Untrack(st.scroll.Y)
	st.glideTo = min(max(y+delta, 0), ui.Untrack(st.scroll.MaxY))
	if instant {
		st.programmaticUntil = now.Add(100 * time.Millisecond)
		st.scroll.ScrollTo(0, y+delta)
		return
	}
	if delta < 1 && delta > -1 {
		return
	}
	st.programmaticUntil = now.Add(lyricsScrollDur + 150*time.Millisecond)
	st.scroll.ScrollTo(0, y+delta, lyricsMotion)
}

// lyricsLine is LINE_BASE, the one type every line is set in, larger from
// md; brightness and motion come from the pose, as they come from inline
// styles in the DOM so they are composited rather than restyled.
func (s *Shell) lyricsLine(i int, text string) ui.Element {
	return onBy(ui.Text(text).Key(i), bind(s, func() textSize {
		if s.winW >= bpMD {
			return text2XL
		}
		return textXL
	})).Style(style.LineHeight(1.625), style.FontWeight(500), style.TextAlign(style.Center))
}

// lyricsProvider is the footer naming where the lyrics came from and whether
// they follow the track.
func (s *Shell) lyricsProvider(ly *types.Lyrics, sync string) {
	provider := ly.Provider
	if provider == "" {
		provider = "lyrics"
	}
	text10.on(ui.Text(strings.ToUpper(provider+" · "+sync)).Key("provider").Style(style.Margin(40, 0, 0, 0))).Style(style.LetterSpacing(1),
		style.TextColor(s.color(func() style.Color { return theme.WithAlpha(s.k.MutedForeground, 0.4) })), style.TextAlign(style.Center))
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
