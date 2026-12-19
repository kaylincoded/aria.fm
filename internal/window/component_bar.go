package window

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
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
func (s *Shell) nowPlayingBar(w float32) {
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
	border := style.Color{}
	if idle {
		h, border = stripH, theme.WithAlpha(k.Border, 0.4)
	}
	pad, gap := float32(12), float32(12)
	if md {
		pad, gap = 16, 16
	}
	// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Row().Style(style.NoShrink(true), style.Padding(0, pad, 0, pad), style.Gap(gap), style.Align(style.Center), style.Background(k.Card), style.BorderWidth(1, 0, 0, 0))
	h = barBox(bar, idle, h, border)
	s.barNow = h
	bar.Children(func() {
		if t != nil {
			s.seekLine(t, idle, parked)
		}

		// Left cell: the status label and the loaded track occupy the same
		// box and cross-fade, so neither one pops over the other. Clipped
		// because the 56px artwork outgrows the 40px strip while it leaves.
		left := ui.Box().Style(style.Height(h), style.MinWidth(0), style.Overflow(style.Clip))
		switch {
		case lg:
			// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			left.Width(barSideLG).Shrink(0)
		case md:
			// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			left.Width(barSideMD).Shrink(0)
		default:
			// TODO(mygo 1.0): .Basis is an attribute now: put s.Basis(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			left.Grow(1).Basis(0)
		}
		left.Children(func() {
			label := ui.Row().Key("bar-label").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Align(style.Center))
			barLabel(label, idle)
			label.Children(func() {
				// The bar is at rest while another device plays, and says
				// where the sound is (aria.fm-0hrx.5).
				words := "Nothing playing"
				if on := s.playingElsewhere(); on != nil {
					words = "Playing on " + on.Name
				}
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(words)).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)), style.SingleLine(true))
			})
			if t == nil {
				return
			}
			ui.Row().Key("bar-track").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Gap(12), style.Align(style.Center)).Disabled(idle).Children(func() {
				s.barArtwork(t, idle)
				col := ui.Column().Key("bar-text").Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
				barCell(col, idle, 100*time.Millisecond)
				col.Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
						// TODO(mygo 1.0): .Padding(above - below) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Key("bar-radio-line").Style(style.Height(textBase.line), style.Padding(above-below, 0, 0, 0), style.Align(style.Center)).Children(func() {
							r := ui.ButtonBase().Key("bar-radio").Style(style.Justify(style.Start)).Label("Go to radio").Tooltip("Go to radio")
							r.OnClick(func() {
								s.navRadio(s.radioSeed)
							})
							r.Children(func() {
								// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Primary, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								l := text10.on(ui.Text("RADIO")).Style(style.LineHeight(1), style.FontWeight(700), style.LetterSpacing(0.25), style.TextColor(theme.WithAlpha(k.Primary, 0.9)))
								// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
								if r.Hovered() {
									// TODO(mygo 1.0): .Underline is an attribute now: put s.Underline(true) in the element's Style, given a signal or a function of the state
									l.Underline()
								}
							})
						})
					}
					title := ui.ButtonBase().Key("bar-title").Style(style.Justify(style.Start), style.MinWidth(0)).
						Label("Go to album " + t.Album.Name).Tooltip("Go to album " + t.Album.Name)
					title.OnClick(func() {
						// hintAlbum(shownTrack.album): the page's header is
						// there on its first frame (aria.fm-i24e.24).
						s.hintAlbum(&t.Album)
						s.navAlbum(t.Album.ID)
					})
					// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
					if title.RightClicked() {
						s.openTrackMenu(title, t)
					}
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if title.Hovered() {
						s.warmAlbum(t.Album.ID)
					}
					title.Children(func() {
						l := textSM.on(ui.Text(t.Name)).Style(style.SingleLine(true), style.MinWidth(0))
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if title.Hovered() {
							// TODO(mygo 1.0): .Underline is an attribute now: put s.Underline(true) in the element's Style, given a signal or a function of the state
							l.Underline()
						}
					})
					s.artistLinks("bar-artist", t.Artists, theme.WithAlpha(k.MutedForeground, 0.8), "", s.openArtistMenu)
				})
				heart := ui.Row().Key("bar-heart").Style(style.Gap(6), style.NoShrink(true), style.Align(style.Center))
				barCell(heart, idle, 100*time.Millisecond)
				heart.Children(func() {
					// The hint shares the heart's cell from md, as its own
					// span does (aria.fm-epux.4).
					if md {
						s.keyCaps("bar-like-caps", scLikeCurrent)
					}
					s.likeButton("bar-like", t.ID, 16, 4)
				})
			})
		})

		// Transport. Idle, it is gone below md and invisible above.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !idle || md {
			// md:flex-1 md:max-w-2xl md:mx-auto: the cell grows, and centers
			// the transport within it.
			cell := ui.Row().Key("bar-transport").Style(style.Justify(style.Center))
			if md {
				// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Basis is an attribute now: put s.Basis(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
				cell.Grow(1).Basis(0).MinWidth(0)
			}
			barCell(cell, idle, 120*time.Millisecond)
			cell.Children(func() {
				ui.Column().Style(style.Grow(1), style.MaxWidth(672), style.Align(style.Center)).Children(func() { s.transport(m, md, idle, parked) })
			})
		}

		// Right cluster: queue and volume in both states; below md the live
		// bar moves them into the More sheet.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if idle || md {
			right := ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Justify(style.End), style.NoShrink(true))
			switch {
			case lg:
				// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
				right.Width(barSideLG)
			case md:
				// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
				right.Width(barSideMD)
			}
			right.Children(func() {
				if lg && t != nil {
					// positionReadout withholds the time when nothing can
					// vouch for it (aria.fm-a8t); the cell carries it in
					// and out with the rest of the transient chrome.
					read := ui.Row().Key("bar-time").Style(style.NoShrink(true), style.Margin(0, 4, 0, 0))
					barCell(read, idle, 140*time.Millisecond)
					read.Children(func() { s.positionReadout(t) })
				}
				// The device's name fits beside the glyph from lg only.
				s.devicesButton("devices", 14, 6, lg)
				s.queueButton("queue", 14, 6)
				s.nowPlayingButton("now-playing", 14, 6)
				s.muteButton(6)
				s.volume(96)
			})
		}
	})
	if s.moreOpen && !idle && !md {
		s.moreSheet(parked)
	}
}

// barArtwork is the bar's 56px cover: a link to the album, with FadeImg's
// fade as its bytes arrive and artCell's grow as the bar opens.
func (s *Shell) barArtwork(t *types.Track, idle bool) {
	k := &s.k
	art := ui.ButtonBase().Key("bar-art").Style(style.Width(56), style.Height(56), style.NoShrink(true), style.Radius(roundSM), style.Overflow(style.Clip)).
		Label("Go to album " + t.Album.Name).Tooltip(t.Album.Name)
	barArt(art, idle)
	art.OnClick(func() {
		s.hintAlbum(&t.Album)
		s.navAlbum(t.Album.ID)
	})
	// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
	if art.RightClicked() {
		s.openAlbumMenu(art, &t.Album)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if art.Hovered() {
		s.warmAlbum(t.Album.ID)
	}
	art.Children(func() {
		bmp := s.art.get(artURL(t.Album.Images, "small"))
		o := imgFade(art, bmp != nil)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if bmp != nil {
			// TODO(mygo 1.0): .Opacity(o) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Image(bmp).Fit(ui.Cover).Style(style.Width(56), style.Height(56), style.Opacity(o), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 15, Spread: -3, Color: style.RGBA(0, 0, 0, 0.3)}))
		} else {
			// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(56), style.Height(56), style.Background(k.Secondary))
		}
	})
}

// barSideLG is the width of the bar's two side cells from lg up, the same
// on both sides so the transport stays in the middle. It was w-72, 288,
// until the devices (aria.fm-0hrx.5) and Now playing (aria.fm-0hrx.7)
// buttons joined the time, queue, speaker and volume on the right. Lyrics
// open from the Now playing panel and have no button in the bar
// (aria.fm-0hrx.27), so the widest row the cell holds is the resting bar's
// with another device playing: the devices button with the device's name
// at its longest (138), the queue's, Now playing's, the speaker and the
// slider, 8 apart, 344. The playing bar's row, with the time and the plain
// devices button, needs 309 at the fixture's readout. 344 leaves the
// transport its 192 with 40 to spare on each side at 1024.
const barSideLG = 344

// barSideMD is the side cells' width from md to lg. It was w-56, 224,
// until the devices and Now playing buttons joined the queue, speaker and
// volume, which 8 apart take 232: that, which leaves the transport its 192
// with 24 to spare on each side at 768.
const barSideMD = 232

// queueButton toggles the queue panel, with QueueBadge's count of what is
// waiting.
func (s *Shell) queueButton(key string, size, pad float32) {
	k := &s.k
	n := s.queueCount()
	label := "Toggle queue"
	if n > 0 {
		label += ", " + itoa(n) + " waiting"
	}
	b := ui.ButtonBase().Key(key).Style(style.Padding(pad), style.Radius(rounded)).Label(label).Tooltip("Queue")
	ink := k.MutedForeground
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		ink = k.Foreground
	}
	// TODO(mygo 1.0): this handler changes s.moreOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		s.togglePanel(panelQueue)
		s.moreOpen = false
	})
	b.Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("list-music")).Style(style.FontSize(size), style.TextColor(ink))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if n > 0 {
				// leading-4: a 16px line whatever the size.
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				text10.on(ui.Text(formatQueueCount(n))).Style(style.LineHeight(16/text10.px), style.FontFeatures("tnum"), style.TextColor(theme.WithAlpha(k.Foreground, 0.8)), style.Background(k.Secondary), style.Radius(roundFull), style.Padding(1, 6, 1, 6))
			}
		})
	})
}

// transport is the bar's row of controls. m is what they show: the player's
// state while something is loaded, and what it last was while the bar fades
// out. What a click sends still starts from the player's own.
func (s *Shell) transport(m *barMotion, md, idle, parked bool) {
	k := &s.k
	// A parked control must not look live: the 0.8.x app overrode the hover
	// spring on :disabled for the same reason.
	off := idle || parked
	gap := float32(8)
	if md {
		gap = 16
	}
	ui.Row().Style(style.Gap(gap), style.Align(style.Center)).Children(func() {
		// Every control here is one you operate, so every one of them
		// wears lib/motion's CONTROL_SPRING (aria.fm-ahn).
		if md {
			label := "Enable shuffle"
			if m.shuffle {
				label = "Disable shuffle"
			}
			controlSpring(s.toggle("shuffle", "shuffle", label, m.shuffle, 14, off)).OnClick(func() {
				s.setShuffle(!s.st.shuffle)
			})
		}
		// TODO(mygo 1.0): .Opacity(dim(off, 0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		controlSpring(s.glyph("previous", "skip-back", "Previous", 18, theme.WithAlpha(k.Foreground, 0.8), true).Disabled(off).Style(style.Opacity(dim(off, 0.4)))).OnClick(func() {
			s.runQuiet("previous", s.b.Previous)
		})
		label, glyph := "Resume", "play"
		if m.playing {
			label, glyph = "Pause", "pause"
		}
		if !idle {
			s.rig.play(label)
		}
		play := ui.ButtonBase().Key("play").Style(style.Padding(8), style.Radius(roundFull)).Label(label).KeepFocus()
		bg := k.Primary
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if play.Hovered() {
			bg = theme.WithAlpha(k.Primary, 0.9)
		}
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		play.Background(bg)
		controlSpring(play)
		play.OnClick(func() {
			s.togglePlay()
		})
		play.Children(func() {
			// TODO(mygo 1.0): .TextColor(k.PrimaryFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(solidIcon(glyph)).Style(style.FontSize(16), style.TextColor(k.PrimaryFg))
		})
		next := s.glyph("next", "skip-forward", "Next", 18, theme.WithAlpha(k.Foreground, 0.8), true)
		if tip := s.nextTip(); tip != "" {
			// Hovering it names what it goes to (aria.fm-0hrx.15).
			next.Tooltip(tip)
		}
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		controlSpring(next.Disabled(off).Style(ui.LiveOpacity(dim(off, 0.4)))).OnClick(func() {
			s.runQuiet("next", s.b.Next)
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if md {
			controlSpring(s.toggle("repeat", repeatGlyph(m.repeat), "Repeat "+orOff(m.repeat), repeatOn(m.repeat), 14, off)).OnClick(func() {
				s.cycleRepeat()
			})
		} else if controlSpring(s.toggle("more", "more-horizontal", "More controls", s.moreOpen, 18, false)).Clicked() {
			s.moreOpen = !s.moreOpen
		}
	})
}

// moreSheet is the compact bar's overflow: every control the narrow layout
// can't seat inline.
func (s *Shell) moreSheet(parked bool) {
	k := &s.k
	catcher := ui.ButtonBase().Key("more-catcher").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Label("Close")
	// TODO(mygo 1.0): this handler changes s.moreOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	catcher.OnClick(func() {
		s.moreOpen = false
	})
	// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Position(style.Absolute), style.Right(8), style.Bottom(barH+8), style.Width(240), style.Padding(12), style.Gap(8), style.Radius(rounded), style.Background(k.Card), style.BorderWidth(1), style.BorderColor(k.Border), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Children(func() {
		ui.Row().Style(style.Justify(style.SpaceAround), style.Align(style.Center)).Children(func() {
			label := "Enable shuffle"
			if s.st.shuffle {
				label = "Disable shuffle"
			}
			// The sheet's buttons are p-2, not the transport's p-1: 32
			// square around a 16px glyph (aria.fm-i24e.23).
			s.toggle("sheet-shuffle", "shuffle", label, s.st.shuffle, 16, parked).Style(style.Padding(8)).OnClick(func() {
				s.setShuffle(!s.st.shuffle)
			})
			s.toggle("sheet-repeat", repeatGlyph(s.st.repeat), "Repeat "+orOff(s.st.repeat), repeatOn(s.st.repeat), 16, parked).Style(style.Padding(8)).OnClick(func() {
				s.cycleRepeat()
			})
			s.devicesButton("sheet-devices", 16, 8, false)
			s.queueButton("sheet-queue", 16, 8)
			s.nowPlayingButton("sheet-now-playing", 16, 8)
		})
		ui.Row().Style(style.Padding(0, 4, 0, 4), style.Gap(8), style.Align(style.Center)).Children(func() {
			// p-[5px]: the row stays the slider's 24 tall.
			s.muteButton(5)
			s.volume(0)
		})
		// The bar has room for its readout only from lg. Here there is a
		// line to spare, and a narrow window is told the time too
		// (aria.fm-0hrx.18).
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if t := s.st.track; t != nil {
			ui.Row().Key("sheet-time").Style(style.Justify(style.Center)).Children(func() { s.positionReadout(t) })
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
func (s *Shell) seekLine(t *types.Track, idle, parked bool) {
	c := ui.Current()
	k := &s.k
	dur := float64(max(t.DurationMs, 1))
	if !s.st.dragging {
		s.st.seeking = float64(s.st.positionMs(c.Now()))
	}
	// cursor: pointer, as .slider gives it.
	// TODO(mygo 1.0): ui.SliderBase takes a signal in 1.0, not a pointer: keep s.st.seeking in a *ui.Signal and pass it
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	sl := ui.SliderBase(&s.st.seeking, 0, dur, ui.SliderOptions{Step: 1000}).Key("seek").Style(style.Cursor(style.CursorPointer), style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(14)).Label("Seek").Disabled(idle || parked).
		// A click doesn't leave the line holding the focus — commitSeek
		// blurs it: Space belongs to the transport. Tabbed to, it shows
		// focus as hover does, the line thickening, never a ring
		// (.slider-edge:focus-visible).
		KeepFocus().FocusRing(false).Bind(&s.seekBox)
	if !idle && !parked {
		// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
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
			// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
			if ev.Kind != ui.InputScroll || ev.DY == 0 {
				return false
			}
			s.wheelSeek(ev.DY < 0, ev.Time)
			return true
		})
	}
	s.commitWheelSeek()
	// An arrow with modifiers steps the line as the arrow alone does, to be
	// committed on key-up the same way (modifiedArrow).
	shifted := false
	if d := modifiedArrow(sl); d != 0 && !idle && !parked {
		s.st.seeking = stepSlider(s.st.seeking, d, 1000, 0, dur)
		shifted = true
	}
	barCell(sl, idle, 160*time.Millisecond)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	hot := sl.Hovered() || sl.Dragging() || sl.FocusVisible()
	// Read out of the frame, so the Draw closes over values and not over
	// the shell: it runs on frames that build no view.
	clk, drag, held, total := s.st.clk, s.st.dragging, s.st.seeking, float64(t.DurationMs)
	reduced := reduceMotion()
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
			p.RepaintAfter(reducedTick)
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
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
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
func (s *Shell) volume(width float32) {
	k := &s.k
	s.rig.volume(s.st.volume)
	// cursor: pointer, as .slider gives it.
	// TODO(mygo 1.0): ui.SliderBase takes a signal in 1.0, not a pointer: keep s.st.volume in a *ui.Signal and pass it
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	sl := ui.SliderBase(&s.st.volume, 0, 100).Key("volume").Style(style.Height(24), style.Padding(0, 5, 0, 5), style.Cursor(style.CursorPointer)).Label("Volume").
		Bind(&s.volumeBox)
	if width > 0 {
		// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		sl.Width(width).Shrink(0)
	} else {
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		sl.Grow(1)
	}
	// What the speaker's button returns to: the volume at rest, so a drag
	// down to nothing leaves the one it began from.
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	if s.st.volume > 0 && !sl.Pressed() && !sl.Dragging() {
		s.st.audible = s.st.volume
	}
	// NowPlayingBar's wheelVolume (aria.fm-cb0f.23): 5 points an event, up
	// louder, sent at once (the path is local FFI, so no debounce).
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	sl.HandleInput(func(ev ui.InputEvent) bool {
		// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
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
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	hot := sl.Hovered() || sl.Dragging()
	// A slider thumb is a control you operate, so it takes the press of
	// CONTROL_SPRING's vocabulary — the 1.1 of .slider-quiet:active, not
	// the hover grow the buttons get.
	g := float32(1)
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	if sl.Dragging() && !reduceMotion() {
		g = 1.1
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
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
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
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
func (s *Shell) muteButton(pad float32) {
	glyph, label := "volume-2", "Mute"
	if s.st.volume <= 0 {
		glyph, label = "volume-x", "Unmute"
	}
	s.glyphPad("mute", glyph, label, 14, pad, s.k.MutedForeground).Style(style.NoShrink(true)).OnClick(func() {
		s.toggleMute()
	})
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
		// TODO(mygo 1.0): an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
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
func (s *Shell) evictPendingPlay() {
	c := ui.Current()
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
	// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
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
func (s *Shell) commitWheelSeek() {
	c := ui.Current()
	if s.wheelAt.IsZero() {
		return
	}
	if left := s.wheelAt.Sub(c.Now()); left > 0 {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(left)
		return
	}
	ms := s.wheelMS
	s.wheelAt = time.Time{}
	s.runQuiet("seek", func() error { return s.b.Seek(ms) })
}
