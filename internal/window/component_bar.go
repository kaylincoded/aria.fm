package window

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// barMotion is what NowPlayingBar keeps across the collapse: the last
// thing that was loaded, held so the player layer can fade OUT still
// wearing its artwork and title (lastTrack), and its play button, shuffle
// and repeat as they were (lastPlayback) — the instant playback blanked
// they turned to Resume and lost their accents while still fading
// (aria.fm-i24e.19.47).
type barMotion struct {
	last    *types.Track
	playing bool
	shuffle bool
	repeat  string
}

// nowPlayingBar is NowPlayingBar.tsx: an 80px bar while a track is loaded,
// a 40px status strip when not, with the seek line along its top edge. One
// surface, two sizes (aria.fm-bq4w) — the queue button and volume slider
// are the same elements in both states and ride the height change, while
// the transient cells arrive on staggered beats and leave together
// (aria.fm-epux.9).
func (s *Shell) nowPlayingBar(c *ui.Context, w float32) {
	k := &s.k
	m := featureState(s, "bar", func() *barMotion { return &barMotion{} })
	if s.st.track != nil {
		m.last = s.st.track
		m.playing, m.shuffle, m.repeat = s.st.playing, s.st.shuffle, s.st.repeat
	}
	t := m.last
	idle := s.st.track == nil
	if !idle {
		s.rig.track(t)
	}
	// What the transport is allowed to do (reach.go, aria.fm-o8dt): parked
	// is every control that needs a player with this track loaded.
	parked := s.parked()
	md, lg := w >= bpMD, w >= bpLG
	h := float32(barH)
	border := ui.Color{}
	if idle {
		h, border = stripH, theme.WithAlpha(k.Border, 0.4)
	}
	pad, gap := float32(12), float32(12)
	if md {
		pad, gap = 16, 16
	}
	bar := ui.Row(c).Shrink(0).PaddingX(pad).Gap(gap).AlignItems(ui.Center).
		Background(k.Card).BorderWidth(1, 0, 0, 0)
	h = barBox(c, bar, idle, h, border)
	s.barNow = h
	bar.Children(func() {
		if t != nil {
			s.seekLine(c, t, idle, parked)
		}

		// Left cell: the status label and the loaded track occupy the same
		// box and cross-fade, so neither one pops over the other. Clipped
		// because the 56px artwork outgrows the 40px strip while it leaves.
		left := ui.Box(c).Height(h).MinWidth(0).Clip()
		switch {
		case lg:
			left.Width(barSideLG).Shrink(0)
		case md:
			left.Width(barSideMD).Shrink(0)
		default:
			left.Grow(1).Basis(0)
		}
		left.Children(func() {
			label := ui.Row(c).Key("bar-label").Absolute().Top(0).Left(0).Right(0).Bottom(0).AlignItems(ui.Center)
			barLabel(c, label, idle)
			label.Children(func() {
				// The bar is at rest while another device plays, and says
				// where the sound is (aria.fm-0hrx.5).
				words := "Nothing playing"
				if on := s.playingElsewhere(); on != nil {
					words = "Playing on " + on.Name
				}
				textXS.on(ui.Text(c, words)).TextColor(theme.WithAlpha(k.MutedForeground, 0.6)).SingleLine()
			})
			if t == nil {
				return
			}
			ui.Row(c).Key("bar-track").Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Gap(12).AlignItems(ui.Center).Disabled(idle).Children(func() {
				s.barArtwork(c, t, idle)
				col := ui.Column(c).Key("bar-text").Grow(1).Basis(0).MinWidth(0)
				barCell(c, col, idle, 100*time.Millisecond)
				col.Children(func() {
					if s.radioActive() {
						// The button is inline in the cell, so it stands in one
						// of the cell's lines, the body's 24px: its own
						// leading-none line is 10px with the baselines
						// meeting, 8 under the top (mb-0.5 is inside what is
						// left below). MyGo won't draw a line shorter than
						// its glyphs, so the label is centered where that
						// 10px line's middle is, 13 down, however tall it is
						// drawn.
						above, below := textBase.holding(textSize{text10.px, text10.px})
						ui.Row(c.Key("bar-radio-line")).Height(textBase.line).Padding(above-below, 0, 0, 0).AlignItems(ui.Center).Children(func() {
							r := ui.ButtonBase(c.Key("bar-radio")).Justify(ui.Start).Label("Go to radio").Tooltip("Go to radio")
							if r.Clicked() {
								s.navRadio(s.radioSeed)
							}
							r.Children(func() {
								l := text10.on(ui.Text(c, "RADIO")).LineHeight(1).FontWeight(700).LetterSpacing(0.25).TextColor(theme.WithAlpha(k.Primary, 0.9))
								if r.Hovered() {
									l.Underline()
								}
							})
						})
					}
					title := ui.ButtonBase(c.Key("bar-title")).Justify(ui.Start).MinWidth(0).
						Label("Go to album " + t.Album.Name).Tooltip("Go to album " + t.Album.Name)
					if title.Clicked() {
						// hintAlbum(shownTrack.album): the page's header is
						// there on its first frame (aria.fm-i24e.24).
						s.hintAlbum(&t.Album)
						s.navAlbum(t.Album.ID)
					}
					if title.RightClicked() {
						s.openTrackMenu(title, t)
					}
					if title.Hovered() {
						s.warmAlbum(t.Album.ID)
					}
					title.Children(func() {
						l := textSM.on(ui.Text(c, t.Name)).SingleLine().MinWidth(0)
						if title.Hovered() {
							l.Underline()
						}
					})
					s.artistLinks(c, "bar-artist", t.Artists, theme.WithAlpha(k.MutedForeground, 0.8), "", s.openArtistMenu)
				})
				heart := ui.Row(c).Key("bar-heart").Gap(6).Shrink(0).AlignItems(ui.Center)
				barCell(c, heart, idle, 100*time.Millisecond)
				heart.Children(func() {
					// The hint shares the heart's cell from md, as its own
					// span does (aria.fm-epux.4).
					if md {
						s.keyCaps(c, "bar-like-caps", scLikeCurrent)
					}
					s.likeButton(c, "bar-like", t.ID, 16, 4)
				})
			})
		})

		// Transport. Idle, it is gone below md and invisible above.
		if !idle || md {
			// md:flex-1 md:max-w-2xl md:mx-auto: the cell grows, and centers
			// the transport within it.
			cell := ui.Row(c).Key("bar-transport").Justify(ui.Center)
			if md {
				cell.Grow(1).Basis(0).MinWidth(0)
			}
			barCell(c, cell, idle, 120*time.Millisecond)
			cell.Children(func() {
				ui.Column(c).Grow(1).MaxWidth(672).AlignItems(ui.Center).Children(func() { s.transport(c, m, md, idle, parked) })
			})
		}

		// Right cluster: queue and volume in both states; below md the live
		// bar moves them into the More sheet.
		if idle || md {
			right := ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.End).Shrink(0)
			switch {
			case lg:
				right.Width(barSideLG)
			case md:
				// From md to lg the cell holds five buttons and the
				// slider only 4 apart (aria.fm-0hrx.5, aria.fm-0hrx.7).
				right.Width(barSideMD).Gap(barGapMD)
			}
			right.Children(func() {
				if lg && t != nil {
					// positionReadout withholds the time when nothing can
					// vouch for it (aria.fm-a8t); the cell carries it in
					// and out with the rest of the transient chrome.
					read := ui.Row(c).Key("bar-time").Shrink(0).Margin(0, 4, 0, 0)
					barCell(c, read, idle, 140*time.Millisecond)
					read.Children(func() { s.positionReadout(c, t) })
				}
				if t != nil {
					ink := k.MutedForeground
					if s.lyricsOpen {
						ink = k.Primary
					}
					lyrics := s.glyphPad(c, "lyrics", "mic-2", "Lyrics", 14, 6, ink)
					barCell(c, lyrics, idle, 140*time.Millisecond)
					if lyrics.Clicked() {
						s.lyricsOpen = !s.lyricsOpen
					}
				}
				// The device's name fits beside the glyph from lg only.
				s.devicesButton(c, "devices", 14, 6, lg)
				s.queueButton(c, "queue", 14, 6)
				s.nowPlayingButton(c, "now-playing", 14, 6)
				s.muteButton(c, 6)
				s.volume(c, 96)
			})
		}
	})
	if s.moreOpen && !idle && !md {
		s.moreSheet(c, parked)
	}
}

// barArtwork is the bar's 56px cover: a link to the album, with FadeImg's
// fade as its bytes arrive and artCell's grow as the bar opens.
func (s *Shell) barArtwork(c *ui.Context, t *types.Track, idle bool) {
	k := &s.k
	art := ui.ButtonBase(c.Key("bar-art")).Size(56, 56).Shrink(0).Radius(roundSM).Clip().
		Label("Go to album " + t.Album.Name).Tooltip(t.Album.Name)
	barArt(c, art, idle)
	if art.Clicked() {
		s.hintAlbum(&t.Album)
		s.navAlbum(t.Album.ID)
	}
	if art.RightClicked() {
		s.openAlbumMenu(art, &t.Album)
	}
	if art.Hovered() {
		s.warmAlbum(t.Album.ID)
	}
	art.Children(func() {
		bmp := s.art.get(artURL(t.Album.Images, "small"))
		o := imgFade(c, art, bmp != nil)
		if bmp != nil {
			ui.Image(c, bmp).Size(56, 56).Fit(ui.Cover).Opacity(o).Shadow(0, 10, 15, -3, ui.RGBA(0, 0, 0, 0.3))
		} else {
			ui.Box(c).Size(56, 56).Background(k.Secondary)
		}
	})
}

// barSideLG is the width of the bar's two side cells from lg up, the same
// on both sides so the transport stays in the middle. It was w-72, 288,
// until the devices (aria.fm-0hrx.5) and Now playing (aria.fm-0hrx.7)
// buttons joined the time, lyrics, queue, speaker and volume on the right,
// which together need 347: 352 is that and leaves the transport its 192
// with 32 to spare on each side at 1024.
const barSideLG = 352

// barSideMD is the side cells' width from md to lg. It was w-56, 224,
// until the devices and Now playing buttons joined the lyrics, queue,
// speaker and volume: at barGapMD apart they take 246. At 768 that leaves
// the transport its 192 with 8 to spare on each side; at the lg's 8 apart
// they would take 266, more than 768 has room for.
const barSideMD = 248

// barGapMD is the space between the right cluster's controls from md to
// lg, where its cell is narrower (aria.fm-0hrx.5).
const barGapMD = 4

// queueButton toggles the queue panel, with QueueBadge's count of what is
// waiting.
func (s *Shell) queueButton(c *ui.Context, key string, size, pad float32) {
	k := &s.k
	n := s.queueCount()
	label := "Toggle queue"
	if n > 0 {
		label += ", " + itoa(n) + " waiting"
	}
	b := ui.ButtonBase(c.Key(key)).Padding(pad).Radius(rounded).Label(label).Tooltip("Queue")
	ink := k.MutedForeground
	if b.Hovered() {
		ink = k.Foreground
	}
	if b.Clicked() {
		s.togglePanel(panelQueue)
		s.moreOpen = false
	}
	b.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon("list-music")).FontSize(size).TextColor(ink)
			if n > 0 {
				// leading-4: a 16px line whatever the size.
				text10.on(ui.Text(c, formatQueueCount(n))).LineHeight(16 / text10.px).FontFeatures("tnum").TextColor(theme.WithAlpha(k.Foreground, 0.8)).
					Background(k.Secondary).Radius(roundFull).PaddingX(6).PaddingY(1)
			}
		})
	})
}

// transport is the bar's row of controls. m is what they show: the player's
// state while something is loaded, and what it last was while the bar fades
// out. What a click sends still starts from the player's own.
func (s *Shell) transport(c *ui.Context, m *barMotion, md, idle, parked bool) {
	k := &s.k
	// A parked control must not look live: the 0.8.x app overrode the hover
	// spring on :disabled for the same reason.
	off := idle || parked
	gap := float32(8)
	if md {
		gap = 16
	}
	ui.Row(c).Gap(gap).AlignItems(ui.Center).Children(func() {
		// Every control here is one you operate, so every one of them
		// wears lib/motion's CONTROL_SPRING (aria.fm-ahn).
		if md {
			label := "Enable shuffle"
			if m.shuffle {
				label = "Disable shuffle"
			}
			if controlSpring(c, s.toggle(c, "shuffle", "shuffle", label, m.shuffle, 14, off)).Clicked() {
				s.setShuffle(!s.st.shuffle)
			}
		}
		if controlSpring(c, s.glyph(c, "previous", "skip-back", "Previous", 18, theme.WithAlpha(k.Foreground, 0.8), true).Disabled(off).Opacity(dim(off, 0.4))).Clicked() {
			s.runQuiet("previous", s.b.Previous)
		}
		label, glyph := "Resume", "play"
		if m.playing {
			label, glyph = "Pause", "pause"
		}
		if !idle {
			s.rig.play(label)
		}
		play := ui.ButtonBase(c.Key("play")).Padding(8).Radius(roundFull).Label(label).KeepFocus()
		bg := k.Primary
		if play.Hovered() {
			bg = theme.WithAlpha(k.Primary, 0.9)
		}
		play.Background(bg)
		controlSpring(c, play)
		if play.Clicked() {
			s.togglePlay()
		}
		play.Children(func() { ui.Icon(c, solidIcon(glyph)).FontSize(16).TextColor(k.PrimaryFg) })
		next := s.glyph(c, "next", "skip-forward", "Next", 18, theme.WithAlpha(k.Foreground, 0.8), true)
		if tip := s.nextTip(); tip != "" {
			// Hovering it names what it goes to (aria.fm-0hrx.15).
			next.Tooltip(tip)
		}
		if controlSpring(c, next.Disabled(off).Opacity(dim(off, 0.4))).Clicked() {
			s.runQuiet("next", s.b.Next)
		}
		if md {
			if controlSpring(c, s.toggle(c, "repeat", repeatGlyph(m.repeat), "Repeat "+orOff(m.repeat), repeatOn(m.repeat), 14, off)).Clicked() {
				s.cycleRepeat()
			}
		} else if controlSpring(c, s.toggle(c, "more", "more-horizontal", "More controls", s.moreOpen, 18, false)).Clicked() {
			s.moreOpen = !s.moreOpen
		}
	})
}

// moreSheet is the compact bar's overflow: every control the narrow layout
// can't seat inline.
func (s *Shell) moreSheet(c *ui.Context, parked bool) {
	k := &s.k
	catcher := ui.ButtonBase(c.Key("more-catcher")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Label("Close")
	if catcher.Clicked() {
		s.moreOpen = false
	}
	ui.Column(c).Absolute().Right(8).Bottom(barH+8).Width(240).Padding(12).Gap(8).Radius(rounded).
		Background(k.Card).BorderWidth(1).BorderColor(k.Border).Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Children(func() {
		ui.Row(c).Justify(ui.SpaceAround).AlignItems(ui.Center).Children(func() {
			label := "Enable shuffle"
			if s.st.shuffle {
				label = "Disable shuffle"
			}
			// The sheet's buttons are p-2, not the transport's p-1: 32
			// square around a 16px glyph (aria.fm-i24e.23).
			if s.toggle(c, "sheet-shuffle", "shuffle", label, s.st.shuffle, 16, parked).Padding(8).Clicked() {
				s.setShuffle(!s.st.shuffle)
			}
			if s.toggle(c, "sheet-repeat", repeatGlyph(s.st.repeat), "Repeat "+orOff(s.st.repeat), repeatOn(s.st.repeat), 16, parked).Padding(8).Clicked() {
				s.cycleRepeat()
			}
			if s.toggle(c, "sheet-lyrics", "mic-2", "Toggle lyrics", s.lyricsOpen, 16, false).Padding(8).Clicked() {
				s.lyricsOpen = !s.lyricsOpen
				s.moreOpen = false
			}
			s.devicesButton(c, "sheet-devices", 16, 8, false)
			s.queueButton(c, "sheet-queue", 16, 8)
			s.nowPlayingButton(c, "sheet-now-playing", 16, 8)
		})
		ui.Row(c).PaddingX(4).Gap(8).AlignItems(ui.Center).Children(func() {
			// p-[5px]: the row stays the slider's 24 tall.
			s.muteButton(c, 5)
			s.volume(c, 0)
		})
		// The bar has room for its readout only from lg. Here there is a
		// line to spare, and a narrow window is told the time too
		// (aria.fm-0hrx.18).
		if t := s.st.track; t != nil {
			ui.Row(c).Key("sheet-time").Justify(ui.Center).Children(func() { s.positionReadout(c, t) })
		}
	})
}

// seekLine is the bar's top edge: a 2px rule with the played part in the
// brand color, 3px and a dot under the pointer, over a 14px grab band.
//
// The line is not painted from a value the view holds (aria.fm-yvdb). It
// is read from the clock inside the Draw, at the instant of the frame
// being painted, and asks for the next frame from there: those frames
// paint the elements of this one again without building the view, as the
// 0.8.x app's rAF loop wrote one transform and let React render once a
// second. A whole-second value under a line moving every frame is what
// that app's own thumb did before aria.fm-v27k, and it visibly lagged.
//
// idle is the collapse, which the cell rides; parked is the transport's
// (reach.go) — the line keeps its box either way, since it is what the
// pointer grabs.
func (s *Shell) seekLine(c *ui.Context, t *types.Track, idle, parked bool) {
	k := &s.k
	dur := float64(max(t.DurationMs, 1))
	if !s.st.dragging {
		s.st.seeking = float64(s.st.positionMs(c.Now()))
	}
	// cursor: pointer, as .slider gives it.
	sl := ui.SliderBase(c.Key("seek"), &s.st.seeking, 0, dur).Step(1000).Cursor(ui.CursorPointer).
		Absolute().Top(0).Left(0).Right(0).Height(14).Label("Seek").Disabled(idle || parked).
		// A click doesn't leave the line holding the focus — commitSeek
		// blurs it: Space belongs to the transport. Tabbed to, it shows
		// focus as hover does, the line thickening, never a ring
		// (.slider-edge:focus-visible).
		KeepFocus().FocusRing(false).Bind(&s.seekBox)
	if !idle && !parked {
		sl.HandleInput(func(ev ui.InputEvent) bool {
			// An arrow going up on the focused line, which is where its
			// change commits (below). Taken, so that a frame follows and
			// reads it. Only an arrow: the input's onKeyUp commits on
			// ArrowLeft and ArrowRight, so a modifier let go of first
			// (Shift+→ with Shift up before →) doesn't commit a step the
			// arrow, still held, goes on adding to (aria.fm-i24e.33). ↑ and
			// ↓ commit too, where the 0.8.x app's never did (PARITY.md).
			if ev.Kind == ui.InputKeyUp && isArrow(ev.Key) {
				s.st.keyUp = true
				return true
			}
			if ev.Kind != ui.InputScroll || ev.DY == 0 {
				return false
			}
			s.wheelSeek(ev.DY < 0, ev.Time)
			return true
		})
	}
	s.commitWheelSeek(c)
	// An arrow with modifiers steps the line as the arrow alone does, to be
	// committed on key-up the same way (modifiedArrow).
	shifted := false
	if d := modifiedArrow(sl); d != 0 && !idle && !parked {
		s.st.seeking = stepSlider(s.st.seeking, d, 1000, 0, dur)
		shifted = true
	}
	barCell(c, sl, idle, 160*time.Millisecond)
	hot := sl.Hovered() || sl.Dragging() || sl.FocusVisible()
	// Read out of the frame, so the Draw closes over values and not over
	// the shell: it runs on frames that build no view.
	clk, drag, held, total := s.st.clk, s.st.dragging, s.st.seeking, float64(t.DurationMs)
	reduced := reduceMotion(c)
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		// A drag is not where the player is, it is where the listener is
		// proposing to put it, so it paints without disturbing the clock.
		pos := held
		if !drag {
			pos = clk.read(p.Now(), dur)
		}
		// The track's own length, not dur's floor of 1: with no length the
		// line is empty, as fillTransform has it, not full.
		at := float32(seekFrac(pos, total))
		lh := float32(2)
		if hot {
			lh = 3
		}
		// Parked, the line dims with the input, as .slider-edge:disabled +
		// .seek-fill does: it is no longer part of the input, so the
		// input's own :disabled opacity wouldn't reach it (aria.fm-ry1t).
		a := float32(1)
		if parked {
			a = 0.4
		}
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: lh}, theme.WithAlpha(k.Border, a), 0)
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * at, H: lh}, theme.WithAlpha(k.Primary, a), 0)
		// No dot at rest — a bead riding a hairline reads as debris.
		if hot {
			p.Fill(ui.Rect{X: r.X + r.W*at - 5, Y: r.Y + lh/2 - 5, W: 10, H: 10}, k.Foreground, 5)
		}
		// The frame loop, and the only thing here that runs per frame.
		// Paused or dragged, the bar is still drawn; it just has nothing
		// to animate, and asks for nothing.
		switch {
		case drag || !clk.running:
		case reduced:
			p.After(reducedTick)
		default:
			p.AnimationFrame()
		}
	})
	// A press holds the line as a drag does: MyGo applies the pointer to a
	// pressed slider every frame, so with the clock writing the value back
	// between frames a held click "changed" it each frame, and each change
	// was a Seek — librespot restarted the same spot over and over. The
	// web bar commits on pointerup (commitSeek), once; so does this.
	//
	// The arrows on the focused line change it without a press, and commit
	// as the 0.8.x app's did, on key-up (the input's onKeyUp): until then the
	// change is held like a drag, so an arrow held down is one Seek where
	// it was one per repeat (aria.fm-i24e.19.47). A key-up that never
	// comes, because the focus left with the key still down, commits as
	// the focus goes.
	//
	// Idle or parked the line commits nothing: the 0.8.x app's input was
	// disabled then, a disabled input got no pointerup, and commitSeek never
	// ran.
	// A press that outlives the track (the last one ended under a scrub) or
	// the transport (the service stopped answering) is let go of here; the
	// still-pressed slider otherwise read as changed on each frame and sent
	// a Seek for a track that was gone (aria.fm-i24e.19.47).
	commit := false
	switch {
	case idle || parked:
		s.st.dragging, s.st.keyScrub = false, false
	case sl.Pressed() || sl.Dragging():
		s.st.dragging, s.st.keyScrub = true, false
	case s.st.keyScrub:
		commit = s.st.keyUp || !sl.Focused()
	case s.st.dragging:
		commit = true
	case sl.Changed() || shifted:
		// A tap whose key-up came before this frame was built is already
		// over.
		if s.st.keyUp {
			commit = true
		} else {
			s.st.dragging, s.st.keyScrub = true, true
		}
	}
	s.st.keyUp = false
	if commit {
		s.st.dragging, s.st.keyScrub = false, false
		ms := int(s.st.seeking)
		s.st.clk = s.st.clk.seekTo(float64(ms), c.Now(), dur)
		s.runQuiet("seek", func() error { return s.b.Seek(ms) })
	}
}

// volumeWheelStep is NowPlayingBar's VOLUME_WHEEL_STEP.
const volumeWheelStep = 5

// volumeEchoWindow is how long after the listener touched the slider a
// volume:local event is taken for its own echo and ignored.
const volumeEchoWindow = time.Second

// volume is .slider-quiet: a 4px track, muted fill brightening to the
// foreground under the pointer. width 0 grows to fill.
func (s *Shell) volume(c *ui.Context, width float32) {
	k := &s.k
	s.rig.volume(s.st.volume)
	// cursor: pointer, as .slider gives it.
	sl := ui.SliderBase(c.Key("volume"), &s.st.volume, 0, 100).Height(24).PaddingX(5).Label("Volume").Cursor(ui.CursorPointer).
		Bind(&s.volumeBox)
	if width > 0 {
		sl.Width(width).Shrink(0)
	} else {
		sl.Grow(1)
	}
	// What the speaker's button returns to: the volume at rest, so a drag
	// down to nothing leaves the one it began from.
	if s.st.volume > 0 && !sl.Pressed() && !sl.Dragging() {
		s.st.audible = s.st.volume
	}
	// NowPlayingBar's wheelVolume (aria.fm-cb0f.23): 5 points an event, up
	// louder, sent at once (the path is local FFI, so no debounce).
	sl.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll || ev.DY == 0 {
			return false
		}
		step := float64(volumeWheelStep)
		if ev.DY > 0 {
			step = -step
		}
		s.st.volume = min(100, max(0, s.st.volume+step))
		s.sendVolume()
		return true
	})
	at := float32(s.st.volume / 100)
	hot := sl.Hovered() || sl.Dragging()
	// A slider thumb is a control you operate, so it takes the press of
	// CONTROL_SPRING's vocabulary — the 1.1 of .slider-quiet:active, not
	// the hover grow the buttons get.
	g := float32(1)
	if sl.Dragging() && !reduceMotion(c) {
		g = 1.1
	}
	g = sl.AnimateTo("thumb", g, ui.Animation{Duration: springDur, Ease: springEase})
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		// The track is the slider's whole width, and --fill a share of
		// that; only the thumb's center keeps its radius from the ends
		// (aria.fm-i24e.19.50).
		x0, w := r.X+5, r.W-10
		y := r.Y + r.H/2
		fill := k.MutedForeground
		if hot {
			fill = k.Foreground
		}
		p.Fill(ui.Rect{X: r.X, Y: y - 2, W: r.W, H: 4}, k.Secondary, 2)
		p.Fill(ui.Rect{X: r.X, Y: y - 2, W: r.W * at, H: 4}, fill, 2)
		d := 10 * g
		p.Fill(ui.Rect{X: x0 + w*at - d/2, Y: y - d/2, W: d, H: d}, k.Foreground, d/2)
	})
	changed := sl.Changed()
	if d := modifiedArrow(sl); d != 0 {
		if v := stepSlider(s.st.volume, d, 1, 0, 100); v != s.st.volume {
			s.st.volume, changed = v, true
		}
	}
	if changed {
		s.sendVolume()
	}
}

// unmuteDefault is what the speaker's button unmutes to when there is no
// volume to return to: the window opened at nothing.
const unmuteDefault = 50

// muteButton is the speaker beside the volume slider: a button that takes
// the volume to nothing and brings it back to where it was
// (aria.fm-0hrx.13). Muted is the volume at nothing, however it got there,
// so the slider, the wheel and the keys unmute by raising it. The button
// keeps its box in both states: nothing beside it moves when it is
// pressed.
func (s *Shell) muteButton(c *ui.Context, pad float32) {
	glyph, label := "volume-2", "Mute"
	if s.st.volume <= 0 {
		glyph, label = "volume-x", "Unmute"
	}
	if s.glyphPad(c, "mute", glyph, label, 14, pad, s.k.MutedForeground).Shrink(0).Clicked() {
		s.toggleMute()
	}
}

// toggleMute mutes, or unmutes to the volume there was. It goes out as a
// touch of the slider does, so the player's echo of the volume before
// can't undo it (takeVolume).
func (s *Shell) toggleMute() {
	switch {
	case s.st.volume > 0:
		// The volume there was is already kept: the slider keeps it at
		// rest (volume).
		s.st.volume = 0
	case s.st.audible > 0:
		s.st.volume = s.st.audible
	default:
		s.st.volume = unmuteDefault
	}
	s.sendVolume()
}

// modifiedArrow is the way an arrow pressed with modifiers on the focused
// slider sl points: 1 for → and ↑, -1 for ← and ↓, 0 for none. Chromium
// steps a range input one step on an arrow whatever modifiers are held
// (Shift, Ctrl, Alt, Meta and their combinations), and the keymap leaves a
// focused range its arrows before anything else, Alt+← included
// (useGlobalShortcuts.ts:127, ahead of :138). MyGo's slider answers only the
// bare ones, so the others are stepped here, for every slider: the bar's
// two and Preferences' cache limit and EQ faders (aria.fm-i24e.23,
// aria.fm-i24e.33). Asked of the slider, they reach it before the window's
// own shortcuts: the focused element's come first.
func modifiedArrow(sl ui.Element) float64 {
	for _, m := range sliderMods {
		switch {
		case sl.Shortcut(m, ui.KeyRight), sl.Shortcut(m, ui.KeyUp):
			return 1
		case sl.Shortcut(m, ui.KeyLeft), sl.Shortcut(m, ui.KeyDown):
			return -1
		}
	}
	return 0
}

// sliderMods is every set of modifiers but none.
var sliderMods = func() []ui.Modifiers {
	var out []ui.Modifiers
	keys := []ui.Modifiers{ui.Shift, ui.Ctrl, ui.Alt, ui.Super}
	for set := 1; set < 1<<len(keys); set++ {
		var m ui.Modifiers
		for i, k := range keys {
			if set&(1<<i) != 0 {
				m |= k
			}
		}
		out = append(out, m)
	}
	return out
}()

func isArrow(k ui.Key) bool {
	return k == ui.KeyLeft || k == ui.KeyRight || k == ui.KeyUp || k == ui.KeyDown
}

// stepSlider is v moved d steps of step within lo and hi, on a step, as a
// range input's value is.
func stepSlider(v, d, step, lo, hi float64) float64 {
	return min(hi, max(lo, math.Round((v+d*step)/step)*step))
}

// sendVolume is NowPlayingBar's handleVolume: the slider's value goes to
// the player at once, and the touch is noted, so the echo SetVolume sends
// back as volume:local (and any that is still on its way from the notch
// before) can't step the slider back to where it was (takeVolume).
func (s *Shell) sendVolume() {
	s.st.volumeTouched = time.Now()
	v := int(s.st.volume + 0.5)
	s.runQuiet("volume", func() error { return s.b.SetVolume(v) })
}

// takeVolume takes a volume:local event, which carries MPRIS and media-key
// changes: the player's word, unless the listener touched the slider within
// the last second, when it is the slider's own echo. Nothing else stands it
// down; it used to be dropped while the seek line was held, a different
// slider's drag (aria.fm-i24e.19.47).
func (s *Shell) takeVolume(v int, at time.Time) {
	if at.Sub(s.st.volumeTouched) < volumeEchoWindow {
		return
	}
	s.st.volume = float64(v)
}

// syncGlide runs the bar's clock while something plays and the transport
// can vouch for it: NowPlayingBar gives the glide `is_playing && transport
// !== "stale"`, "or the glide would invent progress through an outage"
// (aria.fm-a8t, aria.fm-i24e.19.19). With reachability lost the readout
// already withheld the time, and the line under it ran on. is_playing
// itself is the player's and is left alone: the line freezes where it is,
// starts again from there when the service answers, and the next poll
// reconciles. It is the hook's setRunning effect, so it runs wherever
// either input can have moved: a playback or player event, a toggle, and
// every frame, which is where a change of reachability arrives.
func (s *Shell) syncGlide(now time.Time) {
	if s.st.track == nil {
		return
	}
	run := s.st.playing && s.transportMode() != transportStale
	s.st.clk = s.st.clk.setRunning(run, now, float64(s.st.track.DurationMs))
}

// togglePlay is App.tsx's handleTogglePlayback.
//
// It has no guard for nothing being loaded, as v0.8.2's had none
// (aria.fm-i24e.19.21): with no playback `pb?.is_playing ?? false` is
// false, so Space on an idle bar asks for Resume, which the backend turns
// into a play on this device, picking up what the account last had. The bar
// has nothing to show for it until the backend says so — v0.8.2's
// optimistic `p ? {...p, is_playing} : p` left a null playback null.
func (s *Shell) togglePlay() {
	on := !s.st.playing
	if s.st.track != nil {
		s.st.playing = on
		// The bar freezes where it IS: a local pause is instant and the
		// poll is up to two seconds behind it (lib/progressGlide's
		// setRunning).
		s.syncGlide(s.now)
	}
	// One transport call at a time, latest intent wins (aria.fm-e5ok).
	s.requestPlay(on)
}

func (s *Shell) setShuffle(on bool) {
	s.st.chooseShuffle(on, time.Now())
	s.runQuiet("shuffle", func() error { return s.b.SetShuffle(on) })
}

func (s *Shell) cycleRepeat() {
	next := nextRepeat(s.st.repeat)
	s.st.chooseRepeat(next, time.Now())
	s.runQuiet("repeat", func() error { return s.b.SetRepeat(next) })
}

// pendingPlay is what App.tsx keeps beside pendingPlayUri: from is
// pendingSnapshotRef, the item that was playing when the play was asked
// for, so a transition shows even when something was already playing; seen
// is what the eviction's timer was last armed for, and until when it fires.
type pendingPlay struct {
	from  string
	seen  pendingSeen
	until time.Time
}

// pendingSeen is the effect's dependency list: the timer starts over when
// one of these moves.
type pendingSeen struct {
	uri, playingURI string
	playing         bool
}

// pendingPlayEvict is the 3s after which a play that never landed stops
// spinning.
const pendingPlayEvict = 3 * time.Second

// playingURI is playback.item.uri, empty with nothing loaded.
func (s *Shell) playingURI() string {
	if t := s.st.track; t != nil {
		return t.URI
	}
	return ""
}

// markPending is App.tsx's markPending: the clicked surface spins from here
// until the first playback transition.
func (s *Shell) markPending(uri string) {
	s.pendingPlayURI = uri
	s.pendingPlay.from = s.playingURI()
}

// settlePendingPlay is the first half of App.tsx's pendingPlayUri effect:
// the spinner clears when the pending URI is the one playing, and on any
// change of the playing item — a context play reports its first track's
// URI, never the context's, so a URI match alone would leave an album's
// Play spinning for as long as the album plays (aria.fm-i24e.19.4).
func (s *Shell) settlePendingPlay() {
	if s.pendingPlayURI == "" {
		return
	}
	cur := s.playingURI()
	transitioned := cur != "" && cur != s.pendingPlay.from
	matched := cur == s.pendingPlayURI && s.st.playing
	if matched || transitioned {
		s.pendingPlayURI = ""
		s.playStarted()
	}
}

// evictPendingPlay is the effect's other half, its 3s timer: a play that
// succeeded and never became the playing item (an unavailable track, a
// device that didn't take it) stops spinning. As the effect's cleanup and
// re-run do, the timer starts over whenever the pending URI, the playing
// item or is_playing moves without settling it. It runs in the view, which
// is where the frame's clock is; paused, the window draws nothing on its
// own, so it asks for the frame it fires on.
func (s *Shell) evictPendingPlay(c *ui.Context) {
	s.settlePendingPlay()
	p := &s.pendingPlay
	if s.pendingPlayURI == "" {
		p.seen = pendingSeen{}
		return
	}
	if seen := (pendingSeen{s.pendingPlayURI, s.playingURI(), s.st.playing}); seen != p.seen {
		p.seen, p.until = seen, c.Now().Add(pendingPlayEvict)
	}
	left := p.until.Sub(c.Now())
	if left <= 0 {
		s.pendingPlayURI, p.seen = "", pendingSeen{}
		return
	}
	c.After(left)
}

// playURI is App.tsx's play helpers (handlePlayTrack and the rest): the
// clicked surface is marked pending, and the call is runQuiet, so a failure
// toasts as it reads, with no prefix, and says nothing where the banner
// already does (quietFailure). It was a prefixed toast, "Could not play: …",
// outage or not (aria.fm-i24e.19.47).
//
// A failure also stops the spinner at once, where the 0.8.x app left it to
// its 3s timer: the play is known not to be coming.
func (s *Shell) playURI(uri string, play func() error) {
	s.markPending(uri)
	s.runQuiet("play", func() error {
		err := play()
		if err != nil {
			s.update(func() {
				if s.pendingPlayURI == uri {
					s.pendingPlayURI = ""
				}
			})
		}
		return err
	})
}

func nextRepeat(r string) string {
	switch r {
	case "context":
		return "track"
	case "track":
		return "off"
	default:
		return "context"
	}
}

func repeatGlyph(r string) string {
	if r == "track" {
		return "repeat-1"
	}
	return "repeat"
}

func repeatOn(r string) bool { return r != "" && r != "off" }

func orOff(r string) string {
	if r == "" {
		return "off"
	}
	return r
}

func dim(off bool, to float32) float32 {
	if off {
		return to
	}
	return 1
}

// NowPlayingBar's wheel seek: a notch is 5s, up forward.
const (
	seekWheelMS     = 5000
	seekWheelCommit = 250 * time.Millisecond
)

// wheelSeek is wheelSeek: it reads the clock rather than the drawn value,
// so notches between frames all count, lands the line at once, and sends
// the seek only once the wheel has been still for 250ms — a spin is one
// seek.
func (s *Shell) wheelSeek(forward bool, now time.Time) {
	d := -seekWheelMS
	if forward {
		d = seekWheelMS
	}
	next := min(max(0, s.st.positionMs(now)+d), s.st.durationMs())
	s.st.clk = s.st.clk.seekTo(float64(next), now, float64(s.st.durationMs()))
	s.wheelMS, s.wheelAt = next, now.Add(seekWheelCommit)
}

// commitWheelSeek sends a wheel seek whose 250ms have passed, and asks to
// be built again when they will.
func (s *Shell) commitWheelSeek(c *ui.Context) {
	if s.wheelAt.IsZero() {
		return
	}
	if left := s.wheelAt.Sub(c.Now()); left > 0 {
		c.After(left)
		return
	}
	ms := s.wheelMS
	s.wheelAt = time.Time{}
	s.runQuiet("seek", func() error { return s.b.Seek(ms) })
}
