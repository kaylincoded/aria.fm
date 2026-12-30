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
	// loading is whether the player is loading the song (aria.fm-a3xu).
	loading bool
	shuffle bool
	repeat  string
	// height is the bar's height as it moves (barBox), which what stops
	// at the bar's top edge follows (barTop); nil until the bar is made.
	height *ui.Animated
}

func newBarMotion() *barMotion { return &barMotion{} }

// shown is what the bar shows: the player's state while something is
// loaded, and what it last was once nothing is. Read in a binding, it
// takes the player's state in as it changes (aria.fm-gt8g).
func (m *barMotion) shown(s *Shell) *barMotion {
	if s.st.track != nil {
		m.last = s.st.track
		m.playing, m.shuffle, m.repeat = s.st.playing, s.st.shuffle, s.st.repeat
		m.loading = s.st.loadShown
	}
	return m
}

// inkOf is a glyph's or a label's ink, rest, brightening to hover while
// the button around it (made a Group) is under the pointer: the v0.11
// `if b.Hovered() { ink = … }` (aria.fm-gt8g).
func (s *Shell) inkOf(rest, hover func() style.Color) style.Attr {
	return s.themed(func() style.Attr {
		return style.Of(style.TextColor(rest()), style.GroupHover(style.TextColor(hover())))
	})
}

// The bar's side cells' widths by breakpoint: fixed and unshrinking from
// md, and below it the left cell grows into what the transport leaves.
var (
	barSideLGStyle = style.Of(style.Width(barSideLG), style.NoShrink(true))
	barSideMDStyle = style.Of(style.Width(barSideMD), style.NoShrink(true))
	barGrowStyle   = style.Of(style.Grow(1), style.Basis(0))
	barCenterStyle = style.Of(style.Grow(1), style.Basis(0), style.MinWidth(0))
	barFill        = style.Of(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
)

// barToggle is what a toggle of the bar shows, which it is made again for:
// whether it is on, and whether it is parked.
type barToggle struct {
	on, off bool
	repeat  string
}

// nowPlayingBar is NowPlayingBar.tsx: an 80px bar while a track is loaded,
// a 40px status strip when not, with the seek line along its top edge. One
// surface, two sizes (aria.fm-bq4w) — the queue button and volume slider
// are the same elements in both states and ride the height change, while
// the transient cells arrive on staggered beats and leave together
// (aria.fm-epux.9). In 1.0 the cells are made once and follow the state;
// what they hold of the track is made again when the track changes
// (aria.fm-gt8g).
func (s *Shell) nowPlayingBar() {
	k := &s.k
	m := featureState(s, "bar", newBarMotion)
	idle := s.when(func() bool { return s.st.track == nil })
	// What the transport is allowed to do (reach.go, aria.fm-o8dt): parked
	// is every control that needs a player with this track loaded.
	parked := s.when(s.parked)
	md := s.when(func() bool { return s.winW >= bpMD })
	lg := s.when(func() bool { return s.winW >= bpLG })
	// last is the track the bar shows, and uri its key: what is made of
	// the track is made again when it changes.
	last := bind(s, func() *types.Track { return m.shown(s).last })
	uri := func() string {
		if t := last(); t != nil {
			return t.URI
		}
		return ""
	}
	ui.Watch(bind(s, func() *types.Track { return s.st.track }), func(t, _ *types.Track) { s.rig.track(t) })
	// The glide runs while something plays and the transport can vouch for
	// it, whichever of the two moved (syncGlide): reachability coming back
	// to a frozen line starts it again from where it stood.
	ui.Watch(s.when(func() bool { return s.st.track != nil && s.st.playing && s.transportMode() != transportStale }), func(run, prev bool) {
		if run != prev {
			s.syncGlide(ui.Current().Now())
			s.touch()
		}
	})
	// Over the side panels, which are made after it and end at its top edge:
	// the seek handle stands a few pixels above that (aria.fm-hnz1).
	bar := ui.Row().Style(style.ZIndex(1), style.NoShrink(true), style.Align(style.Center), style.BorderWidth(1, 0, 0, 0),
		style.Padding(bind(s, func() style.Edges {
			p := at(s.winW >= bpMD, 16, 12)
			return style.Pad(0, p, 0, p)
		})),
		style.Gap(bind(s, func() float32 { return at(s.winW >= bpMD, 16, 12) })),
		style.Background(s.color(func() style.Color { return k.Card })))
	box, height := barBox(idle,
		func() float32 { return at(idle(), stripH, barH) },
		s.color(func() style.Color {
			if idle() {
				return theme.WithAlpha(k.Border, 0.4)
			}
			return style.Transparent
		}))
	m.height = height
	// barNow is the bar's height at each step of its move, for what reads
	// it outside a binding; bindings follow barTop.
	ui.Watch(height.Get, func(h, _ float32) { s.barNow = h })
	bar.Style(box).Children(func() {
		ui.Show(func() bool { return last() != nil }, func() { s.seekLine(m, idle, parked) })

		// Left cell: the status label and the loaded track occupy the same
		// box and cross-fade, so neither one pops over the other. Clipped
		// because the 56px artwork outgrows the 40px strip while it leaves.
		left := ui.Box().Style(style.Height(height.Get), style.MinWidth(0), style.Overflow(style.Clip),
			style.Dynamic(bind(s, func() style.Attr {
				switch {
				case s.winW >= bpLG:
					return barSideLGStyle
				case s.winW >= bpMD:
					return barSideMDStyle
				}
				return barGrowStyle
			})))
		label, labelOpacity := barLabel(idle)
		left.Children(func() {
			ui.Row().Key("bar-label").Style(barFill, style.Align(style.Center), label).
				Disabled(func() bool { return !idle() }).Children(func() {
				// The bar is at rest while another device plays, and says
				// where the sound is (aria.fm-0hrx.5).
				words := s.text(func() string {
					if on := s.playingElsewhere(); on != nil {
						return "Playing on " + on.Name
					}
					return "Nothing playing"
				})
				textXS.on(ui.Text(words)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.6) })), style.SingleLine(true))
			})
			ui.Show(func() bool { return last() != nil }, func() {
				// The first track's cells are made already arrived, whole,
				// as v0.11's were; the label goes with them at once rather
				// than fading under them, which read as "…ying" through
				// the new title. A later load, after a collapse, finds the
				// cells made and cross-fades on the beats (aria.fm-gt8g.24).
				if !ui.Untrack(idle) {
					labelOpacity.Jump(0)
				}
				ui.Row().Key("bar-track").Style(barFill, style.Gap(12), style.Align(style.Center)).Disabled(idle).DimDisabled(false).Children(func() {
					s.barArtwork(last, idle)
					col := ui.Column().Key("bar-text").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), barCell(idle, 100*time.Millisecond)).Disabled(idle).DimDisabled(false)
					col.Children(func() {
						ui.Show(s.when(s.radioActive), func() {
							// The button is inline in the cell, so it stands in one
							// of the cell's lines, the body's 24px: its own
							// leading-none line is 10px with the baselines
							// meeting, 8 under the top (mb-0.5 is inside what is
							// left below). MyGo won't draw a line shorter than
							// its glyphs, so the label is centered where that
							// 10px line's middle is, 13 down, however tall it is
							// drawn.
							above, below := textBase.holding(textSize{text10.px, text10.px})
							ui.Row().Key("bar-radio-line").Style(style.Height(textBase.line), style.Padding(above-below, 0, 0, 0), style.Align(style.Center)).Children(func() {
								r := ui.ButtonBase().Key("bar-radio").Group().Style(style.Justify(style.Start)).Label("Go to radio").Tooltip("Go to radio")
								r.OnClick(s.act(func() {
									s.navRadio(s.radioSeed)
								}))
								r.Children(func() {
									text10.on(ui.Text("RADIO")).Style(style.LineHeight(1), style.FontWeight(700), style.LetterSpacing(0.25),
										style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Primary, 0.9) })),
										style.GroupHover(style.Underline(true)))
								})
							})
						})
						album := s.text(func() string {
							if last().IsEpisode() {
								return "Go to episode"
							}
							return "Go to album " + last().Album.Name
						})
						title := ui.ButtonBase().Key("bar-title").Group().Style(style.Justify(style.Start), style.MinWidth(0)).
							Label(album).Tooltip(album)
						title.OnClick(s.act(func() {
							// hintAlbum(shownTrack.album): the page's header is
							// there on its first frame (aria.fm-i24e.24).
							t := last()
							if t.IsEpisode() {
								s.openTrack(t)
								return
							}
							s.openTrackAlbum(t)
						}))
						s.onRightClick(title, func(at ui.Point) { s.openTrackMenu(at, last()) })
						s.whileHovered(title, func() { s.warmTrack(last()) })
						title.Children(func() {
							textSM.on(ui.Text(s.text(func() string { return last().Name }))).Style(style.SingleLine(true), style.MinWidth(0), style.GroupHover(style.Underline(true)))
						})
						// A load's wait, explained in the artist's place while
						// it lasts (aria.fm-dpa4.8).
						waiting := s.when(func() bool { return s.st.waitShown })
						ui.Show(waiting, func() {
							line := s.text(func() string {
								if s.winW >= keyWaitFullFrom {
									return keyWaitLine
								}
								return keyWaitShort
							})
							textXS.on(ui.Text(line)).Key("bar-key-wait").Tooltip(keyWaitTooltip).
								Style(style.SingleLine(true), style.MinWidth(0), style.TextColor(s.tokenAlpha(&k.MutedForeground, 0.8)))
						})
						ui.Show(func() bool { return !waiting() }, func() {
							ui.DynamicOn(uri, func(string) {
								t := ui.Untrack(last)
								s.artistLinks("bar-artist", t.Artists, s.tokenAlpha(&k.MutedForeground, 0.8), "", false, s.openArtistMenu)
							})
						})
					})
					heart := ui.Row().Key("bar-heart").Style(style.Gap(6), style.NoShrink(true), style.Align(style.Center), barCell(idle, 100*time.Millisecond)).Disabled(idle).DimDisabled(false)
					heart.Children(func() {
						// The hint shares the heart's cell from md, as its own
						// span does (aria.fm-epux.4).
						ui.Show(md, func() { s.keyCaps("bar-like-caps", scLikeCurrent) })
						ui.DynamicOn(uri, func(string) {
							s.trackHeart("bar-like", ui.Untrack(last), 16, 4)
						})
					})
				})
			})
		})

		// Transport. Idle, it is gone below md and invisible above.
		ui.Show(func() bool { return !idle() || md() }, func() {
			// md:flex-1 md:max-w-2xl md:mx-auto: the cell grows, and centers
			// the transport within it.
			cell := ui.Row().Key("bar-transport").Style(style.Justify(style.Center), barCell(idle, 120*time.Millisecond),
				style.When(md, barCenterStyle)).Disabled(idle).DimDisabled(false)
			cell.Children(func() {
				ui.Column().Style(style.Grow(1), style.MaxWidth(672), style.Align(style.Center)).Children(func() { s.transport(m, md, idle, parked) })
			})
		})

		// Right cluster: queue and volume in both states; below md the live
		// bar moves them into the More sheet.
		ui.Show(func() bool { return idle() || md() }, func() {
			right := ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Justify(style.End), style.NoShrink(true),
				style.Dynamic(bind(s, func() style.Attr {
					switch {
					case s.winW >= bpLG:
						return style.Width(barSideLG)
					case s.winW >= bpMD:
						return style.Width(barSideMD)
					}
					return style.Of()
				})))
			right.Children(func() {
				ui.Show(func() bool { return lg() && last() != nil }, func() {
					// positionReadout withholds the time when nothing can
					// vouch for it (aria.fm-a8t); the cell carries it in
					// and out with the rest of the transient chrome.
					read := ui.Row().Key("bar-time").Style(style.NoShrink(true), style.Margin(0, 4, 0, 0), barCell(idle, 140*time.Millisecond)).Disabled(idle).DimDisabled(false)
					read.Children(func() {
						ui.DynamicOn(uri, func(string) { s.positionReadout(ui.Untrack(last)) })
					})
				})
				// The device's name fits beside the glyph from lg only.
				s.devicesButton("devices", 14, 6, lg)
				s.queueButton("queue", 14, 6)
				s.nowPlayingButton("now-playing", 14, 6)
				s.muteButton(6)
				s.volume(96)
			})
		})
	})
	ui.Show(s.when(func() bool { return s.moreOpen && s.st.track != nil && s.winW < bpMD }), func() {
		s.moreSheet(parked)
	})
}

// barTop is the bar's height as it moves, for what stops at its top edge
// (the side panels, the off-canvas nav), read in a binding: it follows the
// bar's animation frame by frame once the bar is made, and the revision
// before.
func (s *Shell) barTop() float32 {
	if m := featureState(s, "bar", newBarMotion); m.height != nil {
		return m.height.Get()
	}
	s.follow()
	return s.barNow
}

// barArtwork is the bar's 56px cover: a link to the album, with FadeImg's
// fade as its bytes arrive and artCell's grow as the bar opens. last is
// the track the bar shows.
func (s *Shell) barArtwork(last func() *types.Track, idle func() bool) {
	k := &s.k
	album := s.text(func() string { return last().Album.Name })
	art := ui.ButtonBase().Key("bar-art").Style(style.Width(56), style.Height(56), style.NoShrink(true), style.Radius(roundSM), style.Overflow(style.Clip), barArt(idle)).
		Label(s.text(func() string {
			if last().IsEpisode() {
				return "Go to podcast " + album()
			}
			return "Go to album " + album()
		})).Tooltip(album).Disabled(idle).DimDisabled(false)
	art.OnClick(s.act(func() { s.openTrackAlbum(last()) }))
	s.onRightClick(art, func(at ui.Point) { s.openAlbumMenu(at, &last().Album) })
	s.whileHovered(art, func() { s.warmTrackAlbum(last()) })
	cover := s.text(func() string { return artURL(last().Album.Images, "small") })
	s.art.onScreenAt(cover)
	bmp := bind(s, func() *ui.Bitmap { return s.art.get(cover()) })
	art.Children(func() {
		// The fade is the button's, which stands in both states, so it
		// starts where the cover already is (imgFade).
		o := imgFade(func() bool { return bmp() != nil })
		ui.DynamicOn(bmp, func(b *ui.Bitmap) {
			if b != nil {
				ui.Image(b).Fit(ui.Cover).Style(style.Width(56), style.Height(56), ui.LiveOpacity(o), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 15, Spread: -3, Color: style.RGBA(0, 0, 0, 0.3)}))
				return
			}
			ui.Box().Style(style.Width(56), style.Height(56), style.Background(s.color(func() style.Color { return k.Secondary })))
		})
	})
}

// barSideLG is the width of the bar's two side cells from lg up, the same
// on both sides so the transport stays in the middle. It was w-72, 288,
// until the devices (aria.fm-0hrx.5) and Now playing (aria.fm-0hrx.7)
// buttons joined the time, queue, speaker and volume on the right. Lyrics
// open from the Now playing panel and have no button in the bar
// (aria.fm-0hrx.27), so the resting bar's widest row, with another device
// playing, is the devices button with the device's name at its longest
// (138), the queue's, Now playing's, the speaker and the slider, 8 apart,
// 344. The playing bar's, with the plain devices button, is 309 at the
// fixture's readout and 353 with the hours on both sides that a podcast's
// has (aria.fm-4ppe.5). 356 leaves the transport its 192 with 28 to spare
// on each side at 1024.
const barSideLG = 356

// barSideMD is the side cells' width from md to lg. It was w-56, 224,
// until the devices and Now playing buttons joined the queue, speaker and
// volume, which 8 apart take 232: that, which leaves the transport its 192
// with 24 to spare on each side at 768.
const barSideMD = 232

// queueButton toggles the queue panel, with QueueBadge's count of what is
// waiting.
func (s *Shell) queueButton(key string, size, pad float32) {
	k := &s.k
	label := s.text(func() string {
		if n := s.queueCount(); n > 0 {
			return "Toggle queue, " + itoa(n) + " waiting"
		}
		return "Toggle queue"
	})
	b := ui.ButtonBase().Key(key).Group().Style(style.Padding(pad), style.Radius(rounded)).Label(label).Tooltip("Queue")
	b.OnClick(s.act(func() {
		s.togglePanel(panelQueue)
		s.moreOpen = false
	}))
	b.Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Icon(icon("list-music")).Style(style.FontSize(size), s.inkOf(func() style.Color { return k.MutedForeground }, func() style.Color { return k.Foreground }))
			ui.Show(s.when(func() bool { return s.queueCount() > 0 }), func() {
				// leading-4: a 16px line whatever the size.
				text10.on(ui.Text(s.text(func() string { return formatQueueCount(s.queueCount()) }))).Style(style.LineHeight(16/text10.px), style.FontFeatures("tnum"),
					style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.8) })),
					style.Background(s.color(func() style.Color { return k.Secondary })), style.Radius(roundFull), style.Padding(1, 6, 1, 6))
			})
		})
	})
}

// transport is the bar's row of controls. m is what they show: the player's
// state while something is loaded, and what it last was while the bar fades
// out. What a click sends still starts from the player's own.
func (s *Shell) transport(m *barMotion, md, idle, parked func() bool) {
	k := &s.k
	// A parked control must not look live: the 0.8.x app overrode the hover
	// spring on :disabled for the same reason.
	off := func() bool { return idle() || parked() }
	dimmed := func() float32 { return dim(off(), 0.4) }
	ui.Row().Style(style.Gap(func() float32 { return at(md(), 16, 8) }), style.Align(style.Center)).Children(func() {
		// Every control here is one you operate, so every one of them
		// wears lib/motion's CONTROL_SPRING (aria.fm-ahn).
		episode := s.when(func() bool { t := m.shown(s).last; return t != nil && t.IsEpisode() })
		ui.Show(func() bool { return md() && episode() }, func() { s.skipButton("skip-back", false, 22, 2, off) })
		ui.Show(func() bool { return md() && !episode() }, func() {
			ui.DynamicOn(bind(s, func() barToggle { return barToggle{on: m.shown(s).shuffle, off: off()} }), func(v barToggle) {
				label := "Enable shuffle"
				if v.on {
					label = "Disable shuffle"
				}
				s.toggle("shuffle", fixed("shuffle"), fixed(label), fixed(v.on), 14, fixed(v.off)).Style(controlSpring()).OnClick(s.act(func() {
					s.setShuffle(!s.st.shuffle)
				}))
			})
		})
		s.glyph("previous", "skip-back", "Previous", 18, s.tokenAlpha(&k.Foreground, 0.8), true).Disabled(off).DimDisabled(false).
			Style(style.Opacity(dimmed), controlSpring()).OnClick(s.act(func() {
			s.runQuiet("previous", s.b.Previous)
		}))
		label := s.text(func() string {
			label := "Resume"
			switch sh := m.shown(s); {
			case sh.loading:
				label = "Loading"
			case sh.playing:
				label = "Pause"
			}
			if !idle() {
				s.rig.play(label)
			}
			return label
		})
		play := ui.ButtonBase().Key("play").Style(style.Padding(8), style.Radius(roundFull),
			s.themed(func() style.Attr {
				return style.Of(style.Background(k.Primary), style.Hover(style.Background(theme.WithAlpha(k.Primary, 0.9))))
			}), controlSpring()).Label(label).Tooltip(label).KeepFocus()
		play.OnClick(s.act(func() {
			s.togglePlay()
		}))
		play.Children(func() {
			ink := s.color(func() style.Color { return k.PrimaryFg })
			// The song loading spins in the button's place (aria.fm-a3xu).
			ui.DynamicOn(bind(s, func() bool { return m.shown(s).loading }), func(loading bool) {
				if loading {
					loaderSpin(16, ui.Untrack(ink))
					return
				}
				glyph := bind(s, func() *ui.SVG {
					if m.shown(s).playing {
						return solidIcon("pause")
					}
					return solidIcon("play")
				})
				ui.Icon(glyph).Style(style.FontSize(16), style.TextColor(ink))
			})
		})
		// Hovering it names what it goes to (aria.fm-0hrx.15).
		s.glyph("next", "skip-forward", "Next", 18, s.tokenAlpha(&k.Foreground, 0.8), true).Tooltip(s.text(s.nextTip)).
			Disabled(off).Style(style.Opacity(dimmed), controlSpring()).OnClick(s.act(func() {
			s.runQuiet("next", s.b.Next)
		}))
		ui.Show(func() bool { return md() && episode() }, func() { s.skipButton("skip-forward", true, 22, 2, off) })
		ui.Show(func() bool { return md() && !episode() }, func() {
			ui.DynamicOn(bind(s, func() barToggle { return barToggle{repeat: m.shown(s).repeat, off: off()} }), func(v barToggle) {
				s.toggle("repeat", fixed(repeatGlyph(v.repeat)), fixed("Repeat "+orOff(v.repeat)), fixed(repeatOn(v.repeat)), 14, fixed(v.off)).Style(controlSpring()).OnClick(s.act(func() {
					s.cycleRepeat()
				}))
			})
		})
		ui.Show(func() bool { return !md() }, func() {
			ui.DynamicOn(s.when(func() bool { return s.moreOpen }), func(open bool) {
				s.toggle("more", fixed("more-horizontal"), fixed("More controls"), fixed(open), 18, nil).Style(controlSpring()).OnClick(s.act(func() {
					s.moreOpen = !s.moreOpen
				}))
			})
		})
	})
}

// moreSheet is the compact bar's overflow: every control the narrow layout
// can't seat inline.
func (s *Shell) moreSheet(parked func() bool) {
	k := &s.k
	// Both stand over the bar, by coming after it at its own ZIndex.
	ui.ButtonBase().Key("more-catcher").Style(barFill, style.ZIndex(1)).Label("Close").OnClick(s.act(func() {
		s.moreOpen = false
	}))
	ui.Column().Style(style.Position(style.Absolute), style.ZIndex(1), style.Right(8), style.Bottom(barH+8), style.Width(240), style.Padding(12), style.Gap(8), style.Radius(rounded),
		style.Background(s.color(func() style.Color { return k.Card })), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })),
		style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Children(func() {
		ui.Row().Style(style.Justify(style.SpaceAround), style.Align(style.Center)).Children(func() {
			// The sheet's buttons are p-2, not the transport's p-1: 32
			// square around a 16px glyph (aria.fm-i24e.23).
			episode := s.when(s.episodeOn)
			ui.Show(episode, func() { s.skipButton("sheet-skip-back", false, 20, 6, parked) }, func() {
				ui.DynamicOn(bind(s, func() barToggle { return barToggle{on: s.st.shuffle, off: parked()} }), func(v barToggle) {
					label := "Enable shuffle"
					if v.on {
						label = "Disable shuffle"
					}
					s.toggle("sheet-shuffle", fixed("shuffle"), fixed(label), fixed(v.on), 16, fixed(v.off)).Style(style.Padding(8)).OnClick(s.act(func() {
						s.setShuffle(!s.st.shuffle)
					}))
				})
			})
			ui.Show(episode, func() { s.skipButton("sheet-skip-forward", true, 20, 6, parked) }, func() {
				ui.DynamicOn(bind(s, func() barToggle { return barToggle{repeat: s.st.repeat, off: parked()} }), func(v barToggle) {
					s.toggle("sheet-repeat", fixed(repeatGlyph(v.repeat)), fixed("Repeat "+orOff(v.repeat)), fixed(repeatOn(v.repeat)), 16, fixed(v.off)).Style(style.Padding(8)).OnClick(s.act(func() {
						s.cycleRepeat()
					}))
				})
			})
			s.devicesButton("sheet-devices", 16, 8, func() bool { return false })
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
		ui.DynamicOn(bind(s, func() *types.Track { return s.st.track }), func(t *types.Track) {
			if t != nil {
				ui.Row().Key("sheet-time").Style(style.Justify(style.Center)).Children(func() { s.positionReadout(t) })
			}
		})
	})
}

// seekLine is the bar's top edge: a 2px rule with the played part in the
// brand color, 3px and a dot under the pointer, over a 14px grab band.
//
// The line is not painted from a value a binding holds (aria.fm-yvdb). It
// is read from the clock inside the Draw, at the instant of the frame
// being painted, and asks for the next frame from there: those frames
// paint the line again without running a binding or laying anything out,
// as the 0.8.x app's rAF loop wrote one transform and let React render
// once a second. A whole-second value under a line moving every frame is
// what that app's own thumb did before aria.fm-v27k, and it visibly
// lagged. Draw tracks no signal, so it reads the state as it paints, and
// a change of the state repaints it (aria.fm-gt8g).
//
// idle is the collapse, which the cell rides; parked is the transport's
// (reach.go) — the line keeps its box either way, since it is what the
// pointer grabs. m.last is the track it runs over.
func (s *Shell) seekLine(m *barMotion, idle, parked func() bool) {
	c := ui.Current()
	k := &s.k
	off := func() bool { return idle() || parked() }
	dur := func() float64 { return float64(max(m.last.DurationMs, 1)) }
	// The slider's value: the position, followed while nothing holds the
	// line, and what the listener proposes while something does.
	seek := ui.NewSignal(float64(s.st.positionMs(c.Now())))
	ui.Watch(bind(s, func() float64 {
		if s.st.dragging {
			return s.st.seeking
		}
		return float64(s.st.positionMs(s.now))
	}), func(v, _ float64) {
		if !s.st.dragging {
			s.st.seeking = v
		}
		seek.Set(v)
	})
	// held is the pointer pressing the line, and hover the pointer over it.
	held, hover := ui.NewSignal(false), ui.NewSignal(false)
	// cursor: pointer, as .slider gives it.
	sl := ui.SliderBase(seek, 0, bind(s, dur), ui.SliderOptions{Step: 1000}).Key("seek").
		Style(style.Cursor(style.CursorPointer), style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(14),
			barCell(idle, 160*time.Millisecond)).Label("Seek").Disabled(off).DimDisabled(false).
		// A click doesn't leave the line holding the focus — commitSeek
		// blurs it: Space belongs to the transport. Tabbed to, it shows
		// focus as hover does, the line thickening, never a ring
		// (.slider-edge:focus-visible).
		KeepFocus().FocusRing(false).Ref(&s.seekBox)
	sl.OnHover(hover.Set)

	// A press holds the line as a drag does, and commits on its release, as
	// the web bar commits on pointerup (commitSeek), once: a held click
	// that sent a Seek on each change had librespot restart the same spot
	// over and over. This runs before the slider's own handler, so the
	// line is held before the press moves it.
	//
	// The arrows on the focused line change it without a press, and commit
	// as the 0.8.x app's did, on key-up (the input's onKeyUp): until then the
	// change is held like a drag, so an arrow held down is one Seek where
	// it was one per repeat (aria.fm-i24e.19.47). A key-up that never
	// comes, because the focus left with the key still down, commits as
	// the focus goes.
	// pressedDur is the track's length when the press began: a track that
	// changes under the held line is committed where the pointer is on
	// the new one's, as the 0.8.x input's value is read against its new
	// max on pointerup.
	var pressedDur float64
	sl.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			held.Set(true)
			pressedDur = dur()
			if !off() {
				s.act(func() { s.st.dragging, s.st.keyScrub = true, false })()
			}
		case ui.PointerRelease, ui.PointerCancel:
			held.Set(false)
			// Disabled under the press (idle or parked), the line is let
			// go of with no commit: 1.0 cancels the press as the line
			// goes disabled, ahead of the watch below.
			if off() {
				if s.st.dragging || s.st.keyScrub {
					s.act(func() { s.st.dragging, s.st.keyScrub = false, false })()
				}
				return
			}
			if s.st.dragging && !s.st.keyScrub {
				s.act(func() {
					if d := dur(); d != pressedDur {
						if w := sl.Bounds().W; w > 0 {
							s.st.seeking = float64(min(max(ev.X/w, 0), 1)) * d
						}
					}
					s.seekCommit(dur())
				})()
			}
		}
	})
	sl.OnChange(s.act(func() {
		// Idle or parked the line is disabled: a press held from before
		// moves nothing, as a disabled input takes no input
		// (aria.fm-i24e.19.47).
		if off() {
			return
		}
		s.st.seeking = seek.Peek()
		if !s.st.dragging {
			// A bare arrow on the focused line: held until its key-up.
			s.st.dragging, s.st.keyScrub = true, true
		}
	}))
	sl.OnKey(func(ev ui.KeyEvent) bool {
		if off() || !isArrow(ev.Key) {
			return false
		}
		// The arrows step from where the line is now.
		if !s.st.dragging {
			seek.Set(float64(s.st.positionMs(c.Now())))
		}
		// An arrow with modifiers steps the line as the arrow alone does,
		// to be committed on key-up the same way (modifiedArrow).
		d := modifiedArrow(ev)
		if d == 0 {
			return false
		}
		s.act(func() {
			s.st.seeking = stepSlider(seek.Peek(), d, 1000, 0, dur())
			s.st.dragging, s.st.keyScrub = true, true
			seek.Set(s.st.seeking)
		})()
		return true
	})
	// An arrow going up on the focused line, which is where its change
	// commits. Only an arrow: the input's onKeyUp commits on ArrowLeft and
	// ArrowRight, so a modifier let go of first (Shift+→ with Shift up
	// before →) doesn't commit a step the arrow, still held, goes on adding
	// to (aria.fm-i24e.33). ↑ and ↓ commit too, where the 0.8.x app's never
	// did (PARITY.md).
	sl.OnKeyUp(func(ev ui.KeyEvent) bool {
		if !isArrow(ev.Key) || !s.st.keyScrub {
			return false
		}
		s.act(func() { s.seekCommit(dur()) })()
		return true
	})
	sl.OnFocus(func(in bool) {
		if !in && s.st.keyScrub {
			s.act(func() { s.seekCommit(dur()) })()
		}
	})
	sl.OnScroll(func(ev ui.ScrollEvent) bool {
		if off() || ev.DY == 0 {
			return false
		}
		s.act(func() {
			s.wheelSeek(ev.DY < 0, s.now)
			s.commitWheelSeek()
		})()
		return true
	})
	// Idle or parked the line commits nothing: the 0.8.x app's input was
	// disabled then, a disabled input got no pointerup, and commitSeek never
	// ran. A press that outlives the track (the last one ended under a
	// scrub) or the transport (the service stopped answering) is let go of
	// here; the still-pressed slider otherwise sent a Seek for a track that
	// was gone (aria.fm-i24e.19.47).
	ui.Watch(off, func(o, _ bool) {
		if o && (s.st.dragging || s.st.keyScrub) {
			s.st.dragging, s.st.keyScrub = false, false
			s.touch()
		}
	})
	reduced := reduceMotion()
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		t := m.last
		if t == nil {
			return
		}
		total := float64(t.DurationMs)
		// A drag is not where the player is, it is where the listener is
		// proposing to put it, so it paints without disturbing the clock.
		clk, drag := s.st.clk, s.st.dragging
		pos := s.st.seeking
		if !drag {
			pos = clk.read(p.Now(), float64(max(t.DurationMs, 1)))
		}
		// The track's own length, not dur's floor of 1: with no length the
		// line is empty, as fillTransform has it, not full.
		at := float32(seekFrac(pos, total))
		hot := hover.Peek() || held.Peek() || sl.FocusVisible()
		lh := float32(2)
		if hot {
			lh = 3
		}
		// Parked, the line dims with the input, as .slider-edge:disabled +
		// .seek-fill does: it is no longer part of the input, so the
		// input's own :disabled opacity wouldn't reach it (aria.fm-ry1t).
		a := float32(1)
		if s.parked() {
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
	// What the Draw reads: the state, and the pointer over and on the line.
	ui.Effect(func() {
		s.follow()
		hover.Get()
		held.Get()
		sl.Repaint()
	})
}

// seekCommit sends the position the line holds, and lets it go: a drag's
// release, an arrow's key-up, the focus leaving a held arrow. The clock
// takes it at once, ahead of any poll.
func (s *Shell) seekCommit(dur float64) {
	s.st.dragging, s.st.keyScrub = false, false
	ms := int(s.st.seeking)
	s.st.clk = s.st.clk.seekTo(float64(ms), s.now, dur)
	s.runQuiet("seek", func() error { return s.b.Seek(ms) })
}

// skipStep is how far an episode's two skip buttons go.
const skipStep = 15_000

// skipBy moves the episode playing by ms, from where the clock has it.
func (s *Shell) skipBy(ms int) {
	now := ui.Current().Now()
	s.seekTo(min(s.st.durationMs(), max(0, s.st.positionMs(now)+ms)), now)
}

// skipButton is one of an episode's two, which stand where shuffle and
// repeat do for a song: 15 in an arrow turning back, or forward.
func (s *Shell) skipButton(key string, forward bool, size, pad float32, off func() bool) ui.Element {
	k := &s.k
	glyph, label, by := "rotate-ccw", "Back 15 seconds", -skipStep
	if forward {
		glyph, label, by = "rotate-cw", "Forward 15 seconds", skipStep
	}
	b := ui.ButtonBase().Key(key).Group().Style(style.Padding(pad), style.Opacity(func() float32 { return dim(off(), 0.4) }), controlSpring()).
		Label(label).Tooltip(label).Disabled(off).DimDisabled(false).KeepFocus()
	b.OnClick(s.act(func() { s.skipBy(by) }))
	b.Children(func() {
		ink := s.inkOf(func() style.Color { return theme.WithAlpha(k.Foreground, 0.8) }, func() style.Color { return k.Foreground })
		ui.Box().Style(style.Width(size), style.Height(size)).Children(func() {
			ui.Icon(icon(glyph)).Style(style.FontSize(size), ink)
			ui.Row().Style(style.Position(style.Absolute), style.Top(1), style.Left(0), style.Right(0), style.Bottom(0), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
				textPx(7).on(ui.Text("15")).Style(style.LineHeight(1), style.FontWeight(700), ink)
			})
		})
	})
	return b
}

// episodeOn is whether the player has an episode.
func (s *Shell) episodeOn() bool { return s.st.track != nil && s.st.track.IsEpisode() }

// volumeWheelStep is NowPlayingBar's VOLUME_WHEEL_STEP.
const volumeWheelStep = 5

// volumeEchoWindow is how long after the listener touched the slider a
// volume:local event is taken for its own echo and ignored.
const volumeEchoWindow = time.Second

// volume is .slider-quiet: a 4px track, muted fill brightening to the
// foreground under the pointer. width 0 grows to fill.
func (s *Shell) volume(width float32) {
	k := &s.k
	vol := ui.NewSignal(s.st.volume)
	// held is the pointer pressing the slider, and hover over it.
	held, hover := ui.NewSignal(false), ui.NewSignal(false)
	ui.Watch(bind(s, func() float64 { return s.st.volume }), func(v, _ float64) {
		s.rig.volume(v)
		// What the speaker's button returns to: the volume at rest, so a
		// drag down to nothing leaves the one it began from.
		if v > 0 && !held.Peek() {
			s.st.audible = v
		}
		vol.Set(v)
	})
	size := style.Of(style.Width(width), style.NoShrink(true))
	if width <= 0 {
		size = style.Grow(1)
	}
	// cursor: pointer, as .slider gives it.
	sl := ui.SliderBase(vol, 0, 100).Key("volume").Style(style.Height(24), style.Padding(0, 5, 0, 5), style.Cursor(style.CursorPointer), size).Label("Volume").
		Ref(&s.volumeBox)
	sl.OnHover(hover.Set)
	sl.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			held.Set(true)
		case ui.PointerRelease, ui.PointerCancel:
			held.Set(false)
			if s.st.volume > 0 {
				s.st.audible = s.st.volume
			}
		}
	})
	sl.OnChange(s.act(func() {
		s.st.volume = vol.Peek()
		s.sendVolume()
	}))
	// NowPlayingBar's wheelVolume (aria.fm-cb0f.23): 5 points an event, up
	// louder, sent at once (the path is local FFI, so no debounce).
	sl.OnScroll(func(ev ui.ScrollEvent) bool {
		if ev.DY == 0 {
			return false
		}
		step := float64(volumeWheelStep)
		if ev.DY > 0 {
			step = -step
		}
		s.act(func() {
			s.st.volume = min(100, max(0, s.st.volume+step))
			s.sendVolume()
		})()
		return true
	})
	onModifiedArrow(sl, func(d float64) {
		if v := stepSlider(s.st.volume, d, 1, 0, 100); v != s.st.volume {
			s.act(func() {
				s.st.volume = v
				s.sendVolume()
			})()
		}
	})
	// A slider thumb is a control you operate, so it takes the press of
	// CONTROL_SPRING's vocabulary — the 1.1 of .slider-quiet:active, not
	// the hover grow the buttons get.
	still := reduceMotion()
	thumb := ui.AnimateTo(func() float32 { return at(held.Get() && !still, 1.1, 1) }, ui.Animation{Duration: springDur, Ease: springEase})
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		// The track is the slider's whole width, and --fill a share of
		// that; only the thumb's center keeps its radius from the ends
		// (aria.fm-i24e.19.50).
		at := float32(vol.Peek() / 100)
		x0, w := r.X+5, r.W-10
		y := r.Y + r.H/2
		fill := k.MutedForeground
		if hover.Peek() || held.Peek() {
			fill = k.Foreground
		}
		p.Fill(ui.Rect{X: r.X, Y: y - 2, W: r.W, H: 4}, k.Secondary, 2)
		p.Fill(ui.Rect{X: r.X, Y: y - 2, W: r.W * at, H: 4}, fill, 2)
		d := 10 * thumb.Peek()
		p.Fill(ui.Rect{X: x0 + w*at - d/2, Y: y - d/2, W: d, H: d}, k.Foreground, d/2)
	})
	// What the Draw reads: the value, the pointer, the thumb as it grows
	// and the theme's tokens.
	ui.Effect(func() {
		s.follow()
		vol.Get()
		hover.Get()
		held.Get()
		thumb.Get()
		sl.Repaint()
	})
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
	ui.DynamicOn(s.when(func() bool { return s.st.volume <= 0 }), func(muted bool) {
		glyph, label := "volume-2", "Mute"
		if muted {
			glyph, label = "volume-x", "Unmute"
		}
		s.glyphPad("mute", glyph, label, 14, pad, s.tokenOf(&s.k.MutedForeground)).Style(style.NoShrink(true)).OnClick(s.act(func() {
			s.toggleMute()
		}))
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

// modifiedArrow is the way an arrow pressed with modifiers points: 1 for →
// and ↑, -1 for ← and ↓, 0 for any other key or a bare arrow. Chromium
// steps a range input one step on an arrow whatever modifiers are held
// (Shift, Ctrl, Alt, Meta and their combinations), and the keymap leaves a
// focused range its arrows before anything else, Alt+← included
// (useGlobalShortcuts.ts:127, ahead of :138). MyGo's slider answers only the
// bare ones, so the others are stepped here, for every slider: the bar's
// two and Preferences' cache limit and EQ faders (aria.fm-i24e.23,
// aria.fm-i24e.33). Asked of the slider's own keys (onModifiedArrow), they
// reach it before the window's own shortcuts: the focused element's come
// first.
func modifiedArrow(ev ui.KeyEvent) float64 {
	if ev.Mods&(ui.Shift|ui.Ctrl|ui.Alt|ui.Super) == 0 {
		return 0
	}
	switch ev.Key {
	case ui.KeyRight, ui.KeyUp:
		return 1
	case ui.KeyLeft, ui.KeyDown:
		return -1
	}
	return 0
}

// onModifiedArrow has the focused slider sl stepped by step with the
// arrows pressed with modifiers (modifiedArrow), which take nothing else.
func onModifiedArrow(sl ui.Element, step func(d float64)) ui.Element {
	return sl.OnKey(func(ev ui.KeyEvent) bool {
		d := modifiedArrow(ev)
		if d == 0 {
			return false
		}
		step(d)
		return true
	})
}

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
// either input can have moved: a playback or player event, a toggle, the
// clock's tick while something plays (reactive.go's tickClock), and the
// bar's watch on both, which is where a change of reachability arrives.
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
	if s.st.loading != "" {
		// A press on the song loading stops it (aria.fm-a3xu).
		on = false
		s.st.loadSettled()
	}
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
// item or is_playing moves without settling it. It runs after every write
// (reactive.go's housekeep), so it changes fields and never touches; the
// timer it arms is a handler of its own, whose write runs it again then.
func (s *Shell) evictPendingPlay(c *ui.Context) {
	s.settlePendingPlay()
	p := &s.pendingPlay
	if s.pendingPlayURI == "" {
		p.seen = pendingSeen{}
		return
	}
	if seen := (pendingSeen{s.pendingPlayURI, s.playingURI(), s.st.playing}); seen != p.seen {
		p.seen, p.until = seen, c.Now().Add(pendingPlayEvict)
		c.After(pendingPlayEvict, s.act(func() {}))
	}
	if p.until.Sub(c.Now()) <= 0 {
		s.pendingPlayURI, p.seen = "", pendingSeen{}
	}
}

// loadShowAfter is how long a load runs before the bar shows it: the player
// says it is loading at every change of song, and plays one it had ready
// within milliseconds (aria.fm-a3xu).
const loadShowAfter = 400 * time.Millisecond

// keyWaitLine is what the bar says while a load waits on Spotify, and
// keyWaitTooltip the rest of it (aria.fm-dpa4.8).
const (
	keyWaitLine  = "Waiting on Spotify. It'll start on its own."
	keyWaitShort = "Waiting on Spotify…"
	// keyWaitFullFrom is the window width the whole line fits the bar's
	// first cell from; below it, the short one (shots at 900 px cut it).
	keyWaitFullFrom = 1200
	keyWaitTooltip  = "Spotify is holding this song back for a moment. It'll start on its own, no need to press anything."
)

// waitShowAfter is when the bar says why a load is still spinning, if the
// player has not said so first (keyHeld). Loads measured 2026-12-30 end
// within about 1.2 s, a run of skips included (aria.fm-dpa4.8).
const waitShowAfter = 3 * time.Second

// revealLoad is housekeeping's: the load the player reported shows once it
// has run loadShowAfter by the window's clock, which a timer of its own
// wakes it for.
func (s *Shell) revealLoad(c *ui.Context) {
	st := &s.st
	if st.loading == "" {
		s.loadSeen = ""
		return
	}
	if st.loading != s.loadSeen {
		s.loadSeen, s.loadRevealAt = st.loading, c.Now().Add(loadShowAfter)
		c.After(loadShowAfter, s.act(func() {}))
		c.After(waitShowAfter, s.act(func() {}))
	}
	if !st.loadShown && !c.Now().Before(s.loadRevealAt) {
		st.loadShown = true
	}
	long := !c.Now().Before(s.loadRevealAt.Add(waitShowAfter - loadShowAfter))
	st.waitShown = st.loadShown && (st.keyHeld || long)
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

// commitWheelSeek sends a wheel seek whose 250ms have passed, and has
// itself run again, as a handler, when they will.
func (s *Shell) commitWheelSeek() {
	c := ui.Current()
	if s.wheelAt.IsZero() {
		return
	}
	if left := s.wheelAt.Sub(c.Now()); left > 0 {
		c.After(left, s.act(s.commitWheelSeek))
		return
	}
	ms := s.wheelMS
	s.wheelAt = time.Time{}
	s.runQuiet("seek", func() error { return s.b.Seek(ms) })
}
