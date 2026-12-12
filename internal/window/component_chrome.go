package window

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// sidebar is Sidebar.tsx: 224px with labels, a 56px rail of icons, or the
// drawer below xs.
func (s *Shell) sidebar(c *ui.Context, w float32, rail, drawer bool) {
	k := &s.k
	width := float32(sidebarW)
	switch {
	case rail:
		width = railW
	case !drawer:
		width = s.sidebarWidth(w)
	}
	ui.Column(c).Width(width).Shrink(0).Background(k.Card).BorderWidth(0, 1, 0, 0).BorderColor(k.Border).Children(func() {
		// Brand band: BackBar's geometry, so both share one rule.
		band := ui.Row(c).Shrink(0).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(k.Border)
		// Under the title strip the rail's band is no longer at the
		// window's top.
		if rail {
			s.brandBand(band, 0, !s.stripOn).Justify(ui.Center)
		} else {
			s.brandBand(band, 16, true).Justify(ui.SpaceBetween)
		}
		band.Children(func() {
			if !rail {
				ui.Row(c).Children(func() {
					textXL.on(ui.Text(c, "aria").Font(fontWordmark)).LetterSpacing(-0.5)
					textXL.on(ui.Text(c, ".fm").Font(fontWordmark)).LetterSpacing(-0.5).TextColor(k.Primary)
				})
			}
			switch {
			case drawer:
				if s.glyph(c, "close-nav", "x", "Close navigation", 16, k.MutedForeground, false).Clicked() {
					s.navOpen = false
				}
			case rail:
				b := ui.ButtonBase(c.Key("expand")).Size(32, 32).Radius(roundMD).Label("Expand sidebar")
				s.tip(c, b, "Expand sidebar", true)
				if b.Hovered() {
					b.Background(k.Secondary)
				}
				if b.Clicked() {
					if s.sidebarMode != "expanded" {
						s.sidebarMode = "expanded"
						s.saveUIPrefs()
					}
					// Too narrow for the labels beside the page: they
					// come over it (aria.fm-0hrx.33).
					if s.sidebarCollapsed(w) {
						s.navOpen = true
					}
				}
				// Rail brand: the mark IS the toggle. At 56px there is room
				// for one control, so the monogram becomes the expand glyph
				// on hover and keyboard focus.
				glyph := b.Hovered() || b.FocusVisible()
				b.Children(func() {
					if glyph {
						ui.Icon(c, icon("panel-left")).FontSize(16).TextColor(k.Foreground)
						return
					}
					mark := monogram(k.Foreground, k.Primary, 0)
					ui.Box(c.Key("monogram")).Size(22, 22).Draw(func(p *ui.Painter, r ui.Rect) {
						p.Image(mark, r, ui.FillBox)
					})
				})
			default:
				b := ui.ButtonBase(c.Key("collapse")).Size(28, 28).Radius(roundMD).Label("Collapse sidebar").Tooltip("Collapse sidebar")
				ink := k.MutedForeground
				if b.Hovered() {
					b.Background(k.Secondary)
					ink = k.Foreground
				}
				if b.Clicked() {
					s.sidebarMode = "rail"
					s.saveUIPrefs()
				}
				b.Children(func() { ui.Icon(c, icon("panel-left")).FontSize(16).TextColor(ink) })
			}
		})

		nav := ui.Column(c).Grow(1).PaddingY(12).Gap(2)
		if rail {
			nav.PaddingX(6)
		} else {
			nav.PaddingX(8)
		}
		deep := s.nav.canBack()
		nav.Children(func() {
			if s.navRow(c, "Library", "library", scLibrary, rail, s.nav.primary() == "library" && !deep, s.nav.primary() == "library" && deep) {
				s.lyricsOpen, s.navOpen = false, false
				s.nav.reset("library")
			}
			// The Search row opens the command palette (aria.fm-6ze).
			// The caps name the same action the click performs.
			if s.navRow(c, "Search", "search", scPalette, rail, s.nav.primary() == "search" && !deep, s.nav.primary() == "search" && deep) {
				s.navOpen = false
				s.openPalette()
			}
			// Stats is the third primary (aria.fm-wl67.4).
			if s.navRow(c, "Stats", "chart-no-axes-column", "", rail, s.nav.primary() == "stats" && !deep, s.nav.primary() == "stats" && deep) {
				s.lyricsOpen, s.navOpen = false, false
				s.nav.reset("stats")
			}
		})

		foot := ui.Column(c).PaddingY(12).Gap(8).BorderWidth(1, 0, 0, 0).BorderColor(k.Border)
		if rail {
			foot.PaddingX(8).AlignItems(ui.Center)
		} else {
			foot.PaddingX(16)
		}
		foot.Children(func() {
			if !rail {
				auth := "—"
				if s.acct.signedIn {
					auth = "ok"
				}
				diag := func(t string, a float32) {
					text10.on(ui.Text(c, strings.ToUpper(t)).Font(fontMono)).LetterSpacing(1).
						TextColor(theme.WithAlpha(k.MutedForeground, a)).SingleLine()
				}
				diag("auth:"+auth+" · "+sessionLabel(s.acct.session), 0.8)
				if s.acct.signedIn && s.acct.cacheOn {
					diag("cache "+fmtBytes(s.acct.cacheUsed)+" / "+fmtBytes(s.acct.cacheCap), 0.6)
				}
				text10.on(ui.Text(c, "v"+strings.TrimPrefix(s.acct.version, "v")).Font(fontMono)).LetterSpacing(1).
					TextColor(theme.WithAlpha(k.MutedForeground, 0.5))
			}
			// One element, a column in the rail: a row built first and
			// then replaced stayed in the footer, empty, and the footer's
			// gap after it stood in for the rail button's p-1 below.
			var row ui.Element
			if rail {
				row = ui.Column(c).Gap(8).AlignItems(ui.Center)
			} else {
				row = ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween)
			}
			row.Children(func() {
				out := ui.ButtonBase(c.Key("sign-out")).Label("Sign out")
				if rail {
					out.Padding(4)
				}
				s.tip(c, out, "Sign out", rail)
				ink := theme.WithAlpha(k.MutedForeground, 0.8)
				if out.Hovered() {
					ink = theme.WithAlpha(k.Foreground, 0.9)
				}
				if out.Clicked() {
					s.confirmSignOut = true
				}
				out.Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, icon("log-out")).FontSize(12).TextColor(ink)
						if !rail {
							textXS.on(ui.Text(c, "sign out")).TextColor(ink)
						}
					})
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if !rail {
						s.keyCaps(c, "preferences-caps", scPreferences)
					}
					if s.glyphInLine(c, "preferences", "settings", "Preferences ("+modKeyName()+"+,)", 13, 4, theme.WithAlpha(k.MutedForeground, 0.7), rail).Clicked() {
						// The drawer's every action closes it (App.tsx:
						// setPreferencesOpen(true); setNavOpen(false)); a
						// docked sidebar has no navOpen to drop.
						s.preferencesOpen, s.navOpen = true, false
					}
				})
			})
		})
	})
}

// backForward is the strip's pair: Back with its word, as it has always
// read, and Forward as its chevron.
func (s *Shell) backForward(c *ui.Context) {
	k := &s.k
	step := func(key, label, tip string, can bool) ui.Element {
		b := ui.ButtonBase(c.Key(key)).PaddingY(4).Radius(rounded).Label(label).Disabled(!can)
		if can {
			b.Tooltip(tip)
		} else {
			b.Opacity(0.3)
		}
		return b
	}
	ink := func(b ui.Element, can bool) ui.Color {
		if can && b.Hovered() {
			return k.Foreground
		}
		return k.MutedForeground
	}
	back := step("back", "Back", "Back (Esc)", s.nav.canBack()).PaddingX(8).MarginStart(-4)
	if back.Clicked() {
		s.nav.back()
	}
	back.Children(func() {
		at := ink(back, s.nav.canBack())
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon("chevron-left")).FontSize(16).TextColor(at)
			textXS.on(ui.Text(c, "Back")).TextColor(at)
		})
	})
	fwd := step("forward", "Forward", "Forward (Alt+Right)", s.nav.canForward()).PaddingX(4)
	if fwd.Clicked() {
		s.nav.forward()
	}
	fwd.Children(func() {
		ui.Icon(c, icon("chevron-right")).FontSize(16).TextColor(ink(fwd, s.nav.canForward()))
	})
}

// navRow is Sidebar.tsx's NavButton: the page you are on fills with accent;
// its section, under a detail page, is lit without the fill. It reports a
// click.
func (s *Shell) navRow(c *ui.Context, label, glyph string, caps shortcutID, rail, active, ancestor bool) bool {
	k := &s.k
	// text-sm is the button's, so the key caps in it take its line too.
	b := textSM.on(ui.ButtonBase(c.Key("nav-" + label))).PaddingY(6).Radius(rounded).Label(label).Disabled(!s.acct.signedIn)
	if rail {
		s.tip(c, b.PaddingX(8), label, true)
	} else {
		b.PaddingX(12)
	}
	ink := k.MutedForeground
	switch {
	case active:
		b.Background(k.Accent)
		ink = k.Foreground
	case ancestor:
		ink = k.Foreground
		if b.Hovered() {
			b.Background(k.Secondary)
		}
	case b.Hovered():
		b.Background(k.Secondary)
		ink = k.Foreground
	}
	if !s.acct.signedIn {
		b.Opacity(0.3)
	}
	// The selected fill and the glyph with it move on the page stack's
	// clock, not a transition of their own, so a nav-driven change does
	// not read as a separate event from the page sliding in (.nav-row,
	// aria.fm-jkcs).
	if !reduceMotion(c) {
		b.Transition(navFill)
		ink = b.AnimateColor("ink", ink, pageFade)
	}
	b.Children(func() {
		row := ui.Row(c).Grow(1).Gap(10).AlignItems(ui.Center)
		if rail {
			row.Justify(ui.Center)
		}
		row.Children(func() {
			ui.Icon(c, icon(glyph)).FontSize(16).TextColor(ink)
			if !rail {
				ui.Text(c, label).TextColor(ink)
				// The hotkey hint belongs to the labeled layouts: the rail
				// has no room for it (aria.fm-b0a4).
				// Stats has no hotkey, and so no caps (aria.fm-wl67.4).
				if caps != "" {
					ui.Spacer(c)
					s.keyCaps(c, "caps", caps)
				}
			}
		})
	})
	return b.Clicked()
}

// scrollGutter is the room a page keeps free at its right edge for the
// scrollbar, whether or not it has anything to scroll. The 0.8.x app's
// scrollbars were 10px (globals.css, `*::-webkit-scrollbar { width: 10px
// }`), and the two kinds of container a page scrolled in, App.tsx's <main>
// (Library and Search, headers included) and a PageStack card (every detail
// page), were `scrollbar-gutter: stable`. MyGo's scrollbar floats over the
// content and takes no room of its own, so each page's scroller adds this
// to its right padding, and the bar is drawn in it (aria.fm-i24e.23).
const scrollGutter = 10

// overflowScroll is the ScrollState of a scroller that gutterWhileOverflowing
// keeps, and the frame it was last built in.
type overflowScroll struct {
	scroll ui.ScrollState
	built  uint64
}

// gutterWhileOverflowing is the room the 0.8.x app's other scrollers gave
// their 10px scrollbar: `overflow-y-auto` without `scrollbar-gutter`, so the
// bar took room only while there was something to scroll (the queue panel,
// the palette's list, the Preferences pane, credits, What's New, lyrics).
// MyGo's bar floats and takes none, so the content was 10 wider than the
// 0.8.x app's whenever it overflowed (aria.fm-i24e.33). It returns what to
// add to el's right padding this frame, and keeps el's scrolling under key
// (from the top again whenever el wasn't built the frame before, as a
// mounted element starts there).
func (s *Shell) gutterWhileOverflowing(c *ui.Context, key string, el ui.Element) float32 {
	if s.gutters == nil {
		s.gutters = map[string]*overflowScroll{}
	}
	g := s.gutters[key]
	if g == nil {
		g = &overflowScroll{}
		s.gutters[key] = g
	}
	if g.built+1 != s.frame {
		g.scroll = ui.ScrollState{}
	}
	g.built = s.frame
	return overflowGutter(c, el, &g.scroll)
}

// overflowGutter is gutterWhileOverflowing for a scroller that keeps its
// own ScrollState in st. Whether the content overflows is known once the
// frame is laid out, so the frame is built with the last frame's answer,
// and one whose layout says otherwise asks for another frame at once: the
// gutter follows the content one frame late, where Chromium lays the bar
// out with it.
func overflowGutter(c *ui.Context, el ui.Element, st *ui.ScrollState) float32 {
	el.TrackScroll(st)
	on := st.MaxY > 0.5
	el.Draw(func(*ui.Painter, ui.Rect) {
		if (st.MaxY > 0.5) != on {
			c.Invalidate()
		}
	})
	if on {
		return scrollGutter
	}
	return 0
}

// backBar is BackBar.tsx: its height is always reserved, so the page never
// jumps as Back appears; below xs it holds the way to the off-canvas
// sidebar, and a second door to search.
//
// As the title strip (titleStrip) it spans the window, its controls right
// of the traffic lights; controls is false while lyrics cover the page,
// when the strip stays and is empty.
func (s *Shell) backBar(c *ui.Context, w float32, controls bool) {
	k := &s.k
	bar := ui.Row(c).Height(bandH).Shrink(0).PaddingX(12).Gap(4).AlignItems(ui.Center).
		Background(k.Background).BorderWidth(0, 0, 1, 0).BorderColor(theme.WithAlpha(k.Border, 0.4))
	if s.lightsOn {
		// The title band (darwin.go): its height, a drag handle the Back
		// control paints over, and clear of the lights where it starts at
		// the window's left edge.
		bar.Height(titleBandH).DragWindow()
		if s.stripOn || w < bpXS {
			bar.Padding(0, 12, 0, s.lightsLeft+12)
		}
	}
	bar.Children(func() {
		if !controls {
			return
		}
		if w < bpXS {
			// aria-label "Open navigation", title "Navigation". -ml-1, as
			// Back below: the glyph, not the button's padding, stands on
			// the strip's px-3 (aria.fm-i24e.23). Padded evenly, so the
			// glyph centers on the bar, and on macOS on the traffic lights;
			// glyphInLine stood it on a text baseline, 3px high (aria.fm-3btp).
			if s.glyphPad(c, "open-nav", "menu", "Navigation", 16, 4, k.MutedForeground).Label("Open navigation").MarginStart(-4).Clicked() {
				s.navOpen = true
			}
		}
		// Back and Forward stand in the strip whatever the page, dimmed
		// with nowhere to go, so neither moves as pages come and go
		// (aria.fm-0hrx.11). They are the strip's and not the sidebar's:
		// the strip is there at every width and beside the rail, and a
		// second Back in the sidebar would say the same thing twice.
		s.backForward(c)
		if w < bpXS {
			ui.Spacer(c)
			if s.glyphPad(c, "bar-search", "search", "Search", 16, 4, k.MutedForeground).Clicked() {
				s.openPalette()
			}
		}
	})
}

func sessionLabel(state string) string {
	switch state {
	case "", "idle":
		return "off"
	case "connected":
		return "ready"
	case "premium-required":
		return "premium req'd"
	case "not-registered":
		return "not registered"
	}
	return state
}

// openPalette opens the command palette (overlay_palette.go, aria.fm-epux.4).
func (s *Shell) openPalette() { s.paletteOpen = true }

// tip gives e its tooltip: beside it, to its right, in the rail, where a tip
// above would cover the rail control above it (and, under the macOS title
// band, go up under the traffic lights); above it, MyGo's Tooltip,
// anywhere else.
func (s *Shell) tip(c *ui.Context, e ui.Element, text string, beside bool) ui.Element {
	if !beside {
		return e.Tooltip(text)
	}
	k := &s.k
	e.Description(text)
	// Tooltip's look: the theme's inverse, its padding, radius and shadow.
	ui.TooltipBase(c, e, func(tip ui.Element) {
		textPx(13).on(tip.MaxWidth(320).Padding(5, 8).Radius(5).Background(k.Foreground).TextColor(k.Background)).
			Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.2))
		tip.Children(func() { ui.Text(c, text) })
		tip.AttachTo(e, ui.AnchorRight, ui.AnchorLeft).MarginStart(6)
	})
	return e
}
