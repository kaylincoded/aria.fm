package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// nowPlayingBar is NowPlayingBar.tsx: an 80px bar while a track is loaded,
// a 40px status strip when not, with the seek line along its top edge.
func (s *shell) nowPlayingBar(c *ui.Context, w float32) {
	k := &s.k
	t := s.st.track
	idle := t == nil
	// What the transport is allowed to do (reach.go, aria.fm-o8dt): parked
	// is every control that needs a player with this track loaded, and down
	// additionally parks play and volume, which a reachable backend can
	// serve even with nothing loaded.
	parked, down := s.parked(), s.transportMode() == transportDown
	md, lg := w >= bpMD, w >= bpLG
	h := float32(barH)
	border := ui.Color{}
	if idle {
		h, border = stripH, withAlpha(k.border, 0.4)
	}
	pad, gap := float32(12), float32(12)
	if md {
		pad, gap = 16, 16
	}
	ui.Row(c).Height(h).Shrink(0).PaddingX(pad).Gap(gap).AlignItems(ui.Center).
		Background(k.card).BorderWidth(1, 0, 0, 0).BorderColor(border).Children(func() {
		if !idle {
			s.seekLine(c, parked)
		}

		// Left cell: the track, or the status label.
		left := ui.Row(c).Height(h).MinWidth(0).Gap(12).AlignItems(ui.Center).Clip()
		switch {
		case lg:
			left.Width(288).Shrink(0)
		case md:
			left.Width(224).Shrink(0)
		default:
			left.Grow(1).Basis(0)
		}
		left.Children(func() {
			if idle {
				ui.Text(c, "Nothing playing").FontSize(textXS).TextColor(withAlpha(k.mutedForeground, 0.6)).SingleLine()
				return
			}
			art := ui.ButtonBase(c.Key("bar-art")).Size(56, 56).Shrink(0).Radius(roundSM).Clip().
				Label("Go to album " + t.Album.Name).Tooltip(t.Album.Name).Cursor(ui.CursorPointer)
			if art.Clicked() {
				s.navAlbum(t.Album.ID)
			}
			if art.RightClicked() {
				s.openMenu(art, s.albumMenu(&t.Album))
			}
			art.Children(func() {
				if bmp := s.art.get(artURL(t.Album.Images, "small")); bmp != nil {
					ui.Image(c, bmp).Size(56, 56).Fit(ui.Cover).Shadow(0, 10, 15, -3, ui.RGBA(0, 0, 0, 0.3))
				} else {
					ui.Box(c).Size(56, 56).Background(k.secondary)
				}
			})
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				if s.radioActive() {
					r := ui.ButtonBase(c.Key("bar-radio")).Justify(ui.Start).Label("Go to radio").Tooltip("Go to radio").Cursor(ui.CursorPointer).Margin(0, 0, 2, 0)
					if r.Clicked() {
						s.navRadio(s.radioSeed)
					}
					r.Children(func() {
						l := ui.Text(c, "RADIO").FontSize(text10).FontWeight(700).LetterSpacing(0.25).TextColor(withAlpha(k.primary, 0.9))
						if r.Hovered() {
							l.Underline()
						}
					})
				}
				title := ui.ButtonBase(c.Key("bar-title")).Justify(ui.Start).MinWidth(0).
					Label("Go to album " + t.Album.Name).Tooltip("Go to album " + t.Album.Name).Cursor(ui.CursorPointer)
				if title.Clicked() {
					s.navAlbum(t.Album.ID)
				}
				if title.RightClicked() {
					s.openMenu(title, s.trackMenu(t))
				}
				title.Children(func() {
					l := ui.Text(c, t.Name).FontSize(textSM).SingleLine().MinWidth(0)
					if title.Hovered() {
						l.Underline()
					}
				})
				s.artistLinks(c, "bar-artist", t.Artists, withAlpha(k.mutedForeground, 0.8), "", s.artistMenu)
			})
			// The hint sits beside the heart from md, as its cell does.
			ui.Row(c).Gap(6).Shrink(0).AlignItems(ui.Center).Children(func() {
				if md {
					s.keyCaps(c, "bar-like-caps", scLikeCurrent)
				}
				s.likeButton(c, "bar-like", t.ID, 16, 4)
			})
		})

		// Transport. Idle, it is gone below md and invisible above.
		if !idle || md {
			// md:flex-1 md:max-w-2xl md:mx-auto: the cell grows, and centers
			// the transport within it.
			cell := ui.Row(c).Justify(ui.Center).Opacity(dim(idle, 0))
			if md {
				cell.Grow(1).Basis(0).MinWidth(0)
			}
			cell.Children(func() {
				ui.Column(c).Grow(1).MaxWidth(672).AlignItems(ui.Center).Children(func() { s.transport(c, md, idle, parked, down) })
			})
		}

		// Right cluster: queue and volume in both states; below md the live
		// bar moves them into the More sheet.
		if idle || md {
			right := ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.End).Shrink(0)
			switch {
			case lg:
				right.Width(288)
			case md:
				right.Width(224)
			}
			right.Children(func() {
				if lg && !idle {
					s.positionReadout(c, t)
				}
				if !idle {
					ink := k.mutedForeground
					if s.lyricsOpen {
						ink = k.primary
					}
					if s.glyphPad(c, "lyrics", "mic-2", "Lyrics", 14, 6, ink).Clicked() {
						s.lyricsOpen = !s.lyricsOpen
					}
				}
				s.queueButton(c, "queue", 14, 6)
				ui.Icon(c, icon("volume-2")).FontSize(14).TextColor(k.mutedForeground).Shrink(0)
				s.volume(c, 96, down)
			})
		}
	})
	if s.moreOpen && !idle && !md {
		s.moreSheet(c, parked, down)
	}
}

// queueButton toggles the queue panel, with QueueBadge's count of what is
// waiting.
func (s *shell) queueButton(c *ui.Context, key string, size, pad float32) {
	k := &s.k
	n := s.queueCount()
	label := "Toggle queue"
	if n > 0 {
		label += ", " + itoa(n) + " waiting"
	}
	b := ui.ButtonBase(c.Key(key)).Padding(pad).Radius(rounded).Label(label).Tooltip("Queue").Cursor(ui.CursorPointer)
	ink := k.mutedForeground
	if b.Hovered() {
		ink = k.foreground
	}
	if b.Clicked() {
		s.queueOpen = !s.queueOpen
		s.moreOpen = false
	}
	b.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon("list-music")).FontSize(size).TextColor(ink)
			if n > 0 {
				ui.Text(c, formatQueueCount(n)).FontSize(text10).FontFeatures("tnum").TextColor(withAlpha(k.foreground, 0.8)).
					Background(k.secondary).Radius(roundFull).PaddingX(6).PaddingY(1)
			}
		})
	})
}

func (s *shell) transport(c *ui.Context, md, idle, parked, down bool) {
	k := &s.k
	// A parked control must not look live: the frontend overrides the hover
	// spring on :disabled for the same reason.
	off := idle || parked
	gap := float32(8)
	if md {
		gap = 16
	}
	ui.Row(c).Gap(gap).AlignItems(ui.Center).Children(func() {
		if md {
			label := "Enable shuffle"
			if s.st.shuffle {
				label = "Disable shuffle"
			}
			if s.toggle(c, "shuffle", "shuffle", label, s.st.shuffle, 14, off) {
				s.setShuffle(!s.st.shuffle)
			}
		}
		if s.glyph(c, "previous", "skip-back", "Previous", 18, withAlpha(k.foreground, 0.8), true).Disabled(off).Opacity(dim(off, 0.4)).Clicked() {
			s.run("previous", s.b.Previous)
		}
		label, glyph := "Resume", "play"
		if s.st.playing {
			label, glyph = "Pause", "pause"
		}
		play := ui.ButtonBase(c.Key("play")).Padding(8).Radius(roundFull).Label(label).Disabled(down).KeepFocus().Cursor(ui.CursorPointer)
		if down {
			play.Tooltip("Waiting for the aria.fm background service")
		}
		bg := k.primary
		if play.Hovered() {
			bg = withAlpha(k.primary, 0.9)
		}
		play.Background(bg).Opacity(dim(down, 0.4))
		if play.Clicked() {
			s.togglePlay()
		}
		play.Children(func() { ui.Icon(c, solidIcon(glyph)).FontSize(16).TextColor(k.primaryFg) })
		if s.glyph(c, "next", "skip-forward", "Next", 18, withAlpha(k.foreground, 0.8), true).Disabled(off).Opacity(dim(off, 0.4)).Clicked() {
			s.run("next", s.b.Next)
		}
		if md {
			if s.toggle(c, "repeat", repeatGlyph(s.st.repeat), "Repeat "+orOff(s.st.repeat), repeatOn(s.st.repeat), 14, off) {
				s.cycleRepeat()
			}
		} else if s.toggle(c, "more", "more-horizontal", "More controls", s.moreOpen, 18, false) {
			s.moreOpen = !s.moreOpen
		}
	})
}

// moreSheet is the compact bar's overflow: every control the narrow layout
// can't seat inline.
func (s *shell) moreSheet(c *ui.Context, parked, down bool) {
	k := &s.k
	catcher := ui.ButtonBase(c.Key("more-catcher")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Label("Close")
	if catcher.Clicked() {
		s.moreOpen = false
	}
	ui.Column(c).Absolute().Right(8).Bottom(barH+8).Width(240).Padding(12).Gap(8).Radius(rounded).
		Background(k.card).BorderWidth(1).BorderColor(k.border).Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Children(func() {
		ui.Row(c).Justify(ui.SpaceAround).AlignItems(ui.Center).Children(func() {
			label := "Enable shuffle"
			if s.st.shuffle {
				label = "Disable shuffle"
			}
			if s.toggle(c, "sheet-shuffle", "shuffle", label, s.st.shuffle, 16, parked) {
				s.setShuffle(!s.st.shuffle)
			}
			if s.toggle(c, "sheet-repeat", repeatGlyph(s.st.repeat), "Repeat "+orOff(s.st.repeat), repeatOn(s.st.repeat), 16, parked) {
				s.cycleRepeat()
			}
			if s.toggle(c, "sheet-lyrics", "mic-2", "Toggle lyrics", s.lyricsOpen, 16, false) {
				s.lyricsOpen = !s.lyricsOpen
				s.moreOpen = false
			}
			s.queueButton(c, "sheet-queue", 16, 8)
		})
		ui.Row(c).PaddingX(4).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon("volume-2")).FontSize(14).TextColor(k.mutedForeground)
			s.volume(c, 0, down)
		})
	})
}

// seekLine is the bar's top edge: a 2px rule with the played part in the
// brand color, 3px and a dot under the pointer, over a 14px grab band.
func (s *shell) seekLine(c *ui.Context, parked bool) {
	k := &s.k
	dur := max(s.st.track.DurationMs, 1)
	if !s.st.dragging {
		s.st.seeking = float64(s.st.positionMs(c.Now()))
	}
	sl := ui.SliderBase(c.Key("seek"), &s.st.seeking, 0, float64(dur)).Step(1000).
		Absolute().Top(0).Left(0).Right(0).Height(14).Label("Seek").Disabled(parked)
	hot := sl.Hovered() || sl.Dragging()
	at := float32(s.st.seeking / float64(dur))
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		lh := float32(2)
		if hot {
			lh = 3
		}
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: lh}, k.border, 0)
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * at, H: lh}, k.primary, 0)
		if hot {
			p.Fill(ui.Rect{X: r.X + r.W*at - 5, Y: r.Y + lh/2 - 5, W: 10, H: 10}, k.foreground, 5)
		}
	})
	switch {
	case sl.Dragging():
		s.st.dragging = true
	case s.st.dragging || sl.Changed():
		s.st.dragging = false
		ms := int(s.st.seeking)
		s.st.progress, s.st.at = ms, c.Now()
		s.run("seek", func() error { return s.b.Seek(ms) })
	}
}

// volume is .slider-quiet: a 4px track, muted fill brightening to the
// foreground under the pointer. width 0 grows to fill.
func (s *shell) volume(c *ui.Context, width float32, down bool) {
	k := &s.k
	sl := ui.SliderBase(c.Key("volume"), &s.st.volume, 0, 100).Height(24).PaddingX(5).Label("Volume").
		Disabled(down).Opacity(dim(down, 0.4))
	if width > 0 {
		sl.Width(width).Shrink(0)
	} else {
		sl.Grow(1)
	}
	at := float32(s.st.volume / 100)
	hot := sl.Hovered() || sl.Dragging()
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		x0, w := r.X+5, r.W-10
		y := r.Y + r.H/2
		fill := k.mutedForeground
		if hot {
			fill = k.foreground
		}
		p.Fill(ui.Rect{X: x0, Y: y - 2, W: w, H: 4}, k.secondary, 2)
		p.Fill(ui.Rect{X: x0, Y: y - 2, W: w * at, H: 4}, fill, 2)
		p.Fill(ui.Rect{X: x0 + w*at - 5, Y: y - 5, W: 10, H: 10}, k.foreground, 5)
	})
	if sl.Changed() {
		v := int(s.st.volume + 0.5)
		s.run("volume", func() error { return s.b.SetVolume(v) })
	}
}

// togglePlay is App.tsx's handleTogglePlayback.
func (s *shell) togglePlay() {
	if s.st.track == nil {
		return
	}
	on := !s.st.playing
	s.st.playing = on
	s.st.at = time.Now()
	s.run("play", func() error {
		if on {
			return s.b.Resume()
		}
		return s.b.Pause()
	})
}

func (s *shell) setShuffle(on bool) {
	s.st.shuffle = on
	s.run("shuffle", func() error { return s.b.SetShuffle(on) })
}

func (s *shell) cycleRepeat() {
	next := nextRepeat(s.st.repeat)
	s.st.repeat = next
	s.run("repeat", func() error { return s.b.SetRepeat(next) })
}

// playURI is App.tsx's handlePlayTrack for a row: the spinner shows until
// the track is the one playing.
func (s *shell) playURI(uri string, play func() error) {
	s.pendingPlayURI = uri
	s.do("play", "Could not play", func() error {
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
