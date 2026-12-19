package window

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// sidebar is Sidebar.tsx: 224px with labels, a 56px rail of icons, or the
// drawer below xs.
func (s *Shell) sidebar(w float32, rail, drawer bool) {
	k := &s.k
	width := float32(sidebarW)
	switch {
	case rail:
		width = railW
	case !drawer:
		width = s.sidebarWidth(w)
	}
	// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(width), style.NoShrink(true), style.Background(k.Card), style.BorderColor(k.Border), style.BorderWidth(0, 1, 0, 0)).Children(func() {
		// Brand band: BackBar's geometry, so both share one rule.
		// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		band := ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.BorderColor(k.Border), style.BorderWidth(0, 0, 1, 0))
		// Under the title strip the rail's band is no longer at the
		// window's top.
		if rail {
			s.brandBand(band, 0, !s.stripOn).Style(style.Justify(style.Center))
		} else {
			s.brandBand(band, 16, true).Style(style.Justify(style.SpaceBetween))
		}
		band.Children(func() {
			if !rail {
				ui.Row().Children(func() {
					textXL.on(ui.Text("aria").Style(style.Font(fontWordmark))).Style(style.LetterSpacing(-0.5))
					// TODO(mygo 1.0): .TextColor(k.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textXL.on(ui.Text(".fm").Style(style.Font(fontWordmark))).Style(style.LetterSpacing(-0.5), style.TextColor(k.Primary))
				})
			}
			switch {
			case drawer:
				// TODO(mygo 1.0): this handler changes s.navOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				s.glyph("close-nav", "x", "Close navigation", 16, k.MutedForeground, false).OnClick(func() {
					s.navOpen = false
				})
			case rail:
				b := ui.ButtonBase().Key("expand").Style(style.Width(32), style.Height(32), style.Radius(roundMD)).Label("Expand sidebar")
				s.tip(b, "Expand sidebar", true)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if b.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Background(k.Secondary)
				}
				// TODO(mygo 1.0): this handler changes s.sidebarMode, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				b.OnClick(func() {
					if s.sidebarMode != "expanded" {
						s.sidebarMode = "expanded"
						s.saveUIPrefs()
					}
					// Too narrow for the labels beside the page: they
					// come over it (aria.fm-0hrx.33).
					if s.sidebarCollapsed(w) {
						s.navOpen = true
					}
				})
				// Rail brand: the mark IS the toggle. At 56px there is room
				// for one control, so the monogram becomes the expand glyph
				// on hover and keyboard focus.
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				glyph := b.Hovered() || b.FocusVisible()
				b.Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if glyph {
						// TODO(mygo 1.0): .TextColor(k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(icon("panel-left")).Style(style.FontSize(16), style.TextColor(k.Foreground))
						return
					}
					mark := monogram(k.Foreground, k.Primary, 0)
					ui.Box().Key("monogram").Style(style.Width(22), style.Height(22)).Draw(func(p *ui.Painter, r ui.Rect) {
						p.Image(mark, r, ui.FillBox)
					})
				})
			default:
				b := ui.ButtonBase().Key("collapse").Style(style.Width(28), style.Height(28), style.Radius(roundMD)).Label("Collapse sidebar").Tooltip("Collapse sidebar")
				ink := k.MutedForeground
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if b.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Background(k.Secondary)
					ink = k.Foreground
				}
				b.OnClick(func() {
					s.sidebarMode = "rail"
					s.saveUIPrefs()
				})
				b.Children(func() {
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon("panel-left")).Style(style.FontSize(16), style.TextColor(ink))
				})
			}
		})

		nav := ui.Column().Style(style.Grow(1), style.Padding(12, 0, 12, 0), style.Gap(2))
		if rail {
			// TODO(mygo 1.0): .PaddingX is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			nav.PaddingX(6)
		} else {
			// TODO(mygo 1.0): .PaddingX is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			nav.PaddingX(8)
		}
		deep := s.nav.inside()
		nav.Children(func() {
			if s.navRow("Library", "library", scLibrary, rail, s.nav.primary() == "library" && !deep, s.nav.primary() == "library" && deep) {
				s.lyricsOpen, s.navOpen = false, false
				s.nav.reset("library")
			}
			// The Search row opens the command palette (aria.fm-6ze).
			// The caps name the same action the click performs.
			if s.navRow("Search", "search", scPalette, rail, s.nav.primary() == "search" && !deep, s.nav.primary() == "search" && deep) {
				s.navOpen = false
				s.openPalette()
			}
			// Stats is the third primary (aria.fm-wl67.4).
			if s.navRow("Stats", "chart-no-axes-column", "", rail, s.nav.primary() == "stats" && !deep, s.nav.primary() == "stats" && deep) {
				s.lyricsOpen, s.navOpen = false, false
				s.nav.reset("stats")
			}
		})

		// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		foot := ui.Column().Style(style.Padding(12, 0, 12, 0), style.Gap(8), style.BorderColor(k.Border), style.BorderWidth(1, 0, 0, 0))
		if rail {
			// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .PaddingX is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			foot.PaddingX(8).AlignItems(style.Center)
		} else {
			// TODO(mygo 1.0): .PaddingX is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			foot.PaddingX(16)
		}
		foot.Children(func() {
			if !rail {
				auth := "—"
				if s.acct.signedIn {
					auth = "ok"
				}
				diag := func(t string, a float32) {
					// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, a)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					text10.on(ui.Text(strings.ToUpper(t)).Style(style.Font(fontMono))).Style(style.LetterSpacing(1), style.TextColor(theme.WithAlpha(k.MutedForeground, a)), style.SingleLine(true))
				}
				diag("auth:"+auth+" · "+sessionLabel(s.acct.session), 0.8)
				if s.acct.signedIn && s.acct.cacheOn {
					diag("cache "+fmtBytes(s.acct.cacheUsed)+" / "+fmtBytes(s.acct.cacheCap), 0.6)
				}
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				text10.on(ui.Text("v"+strings.TrimPrefix(s.acct.version, "v")).Style(style.Font(fontMono))).Style(style.LetterSpacing(1), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.5)))
			}
			// One element, a column in the rail: a row built first and
			// then replaced stayed in the footer, empty, and the footer's
			// gap after it stood in for the rail button's p-1 below.
			var row ui.Element
			if rail {
				row = ui.Column().Style(style.Gap(8), style.Align(style.Center))
			} else {
				row = ui.Row().Style(style.Align(style.Center), style.Justify(style.SpaceBetween))
			}
			row.Children(func() {
				out := ui.ButtonBase().Key("sign-out").Label("Sign out")
				if rail {
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					out.Padding(4)
				}
				s.tip(out, "Sign out", rail)
				ink := theme.WithAlpha(k.MutedForeground, 0.8)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if out.Hovered() {
					ink = theme.WithAlpha(k.Foreground, 0.9)
				}
				// TODO(mygo 1.0): this handler changes s.confirmSignOut, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				out.OnClick(func() {
					s.confirmSignOut = true
				})
				out.Children(func() {
					ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(icon("log-out")).Style(style.FontSize(12), style.TextColor(ink))
						if !rail {
							// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							textXS.on(ui.Text("sign out")).Style(style.TextColor(ink))
						}
					})
				})
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					if !rail {
						s.keyCaps("preferences-caps", scPreferences)
					}
					// TODO(mygo 1.0): this handler changes s.preferencesOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					s.glyphInLine("preferences", "settings", "Preferences ("+modKeyName()+"+,)", 13, 4, theme.WithAlpha(k.MutedForeground, 0.7), rail).OnClick(func() {
						// The drawer's every action closes it (App.tsx:
						// setPreferencesOpen(true); setNavOpen(false)); a
						// docked sidebar has no navOpen to drop.
						s.preferencesOpen, s.navOpen = true, false
					})
				})
			})
		})
	})
}

// backForward is the strip's pair: Back with its word, as it has always
// read, and Forward as its chevron.
func (s *Shell) backForward() {
	k := &s.k
	step := func(key, label, tip string, can bool) ui.Element {
		b := ui.ButtonBase().Key(key).Style(style.Padding(4, 0, 4, 0), style.Radius(rounded)).Label(label).Disabled(!can)
		if can {
			b.Tooltip(tip)
		} else {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			b.Style(ui.LiveOpacity(0.3))
		}
		return b
	}
	ink := func(b ui.Element, can bool) style.Color {
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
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
		ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(at) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("chevron-left")).Style(style.FontSize(16), style.TextColor(at))
			// TODO(mygo 1.0): .TextColor(at) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text("Back")).Style(style.TextColor(at))
		})
	})
	fwd := step("forward", "Forward", "Forward (Alt+Right)", s.nav.canForward()).PaddingX(4)
	if fwd.Clicked() {
		s.nav.forward()
	}
	fwd.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink(fwd, s.nav.canForward())) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon("chevron-right")).Style(style.FontSize(16), style.TextColor(ink(fwd, s.nav.canForward())))
	})
}

// navRow is Sidebar.tsx's NavButton: the page you are on fills with accent;
// its section, under a detail page, is lit without the fill. It reports a
// click.
func (s *Shell) navRow(label, glyph string, caps shortcutID, rail, active, ancestor bool) bool {
	k := &s.k
	// text-sm is the button's, so the key caps in it take its line too.
	b := textSM.on(ui.ButtonBase().Key("nav-"+label)).Style(style.Padding(6, 0, 6, 0), style.Radius(rounded)).Label(label).Disabled(!s.acct.signedIn)
	if rail {
		// TODO(mygo 1.0): .PaddingX is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		s.tip(b.PaddingX(8), label, true)
	} else {
		// TODO(mygo 1.0): .PaddingX is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		b.PaddingX(12)
	}
	ink := k.MutedForeground
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case active:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.Accent)
		ink = k.Foreground
	case ancestor:
		ink = k.Foreground
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(k.Secondary)
		}
	case b.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.Secondary)
		ink = k.Foreground
	}
	if !s.acct.signedIn {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		b.Style(ui.LiveOpacity(0.3))
	}
	// The selected fill and the glyph with it move on the page stack's
	// clock, not a transition of their own, so a nav-driven change does
	// not read as a separate event from the page sliding in (.nav-row,
	// aria.fm-jkcs).
	if !reduceMotion() {
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		b.Transition(navFill)
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		ink = b.AnimateColor("ink", ink, pageFade)
	}
	b.Children(func() {
		row := ui.Row().Style(style.Grow(1), style.Gap(10), style.Align(style.Center))
		if rail {
			// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
			row.Justify(style.Center)
		}
		row.Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon(glyph)).Style(style.FontSize(16), style.TextColor(ink))
			if !rail {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(style.TextColor(ink))
				// The hotkey hint belongs to the labeled layouts: the rail
				// has no room for it (aria.fm-b0a4).
				// Stats has no hotkey, and so no caps (aria.fm-wl67.4).
				if caps != "" {
					ui.Spacer()
					s.keyCaps("caps", caps)
				}
			}
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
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

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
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
func (s *Shell) gutterWhileOverflowing(key string, el ui.Element) float32 {
	if s.gutters == nil {
		s.gutters = map[string]*overflowScroll{}
	}
	g := s.gutters[key]
	if g == nil {
		g = &overflowScroll{}
		s.gutters[key] = g
	}
	if g.built+1 != s.frame {
		// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
		g.scroll = ui.ScrollState{}
	}
	g.built = s.frame
	return overflowGutter(el, &g.scroll)
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// overflowGutter is gutterWhileOverflowing for a scroller that keeps its
// own ScrollState in st. Whether the content overflows is known once the
// frame is laid out, so the frame is built with the last frame's answer,
// and one whose layout says otherwise asks for another frame at once: the
// gutter follows the content one frame late, where Chromium lays the bar
// out with it.
func overflowGutter(el ui.Element, st *ui.ScrollState) float32 {
	c := ui.Current()
	el.TrackScroll(st)
	on := st.MaxY > 0.5
	el.Draw(func(*ui.Painter, ui.Rect) {
		if (st.MaxY > 0.5) != on {
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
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
func (s *Shell) backBar(w float32, controls bool) {
	k := &s.k
	// TODO(mygo 1.0): .Background(k.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(theme.WithAlpha(k.Border, 0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Row().Style(style.Height(bandH), style.NoShrink(true), style.Padding(0, 12, 0, 12), style.Gap(4), style.Align(style.Center), style.Background(k.Background), style.BorderColor(theme.WithAlpha(k.Border, 0.4)), style.BorderWidth(0, 0, 1, 0))
	if s.lightsOn {
		// The title band (darwin.go): its height, a drag handle the Back
		// control paints over, and clear of the lights where it starts at
		// the window's left edge.
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		bar.Height(titleBandH).DragWindow()
		if s.stripOn || w < bpXS {
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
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
			// TODO(mygo 1.0): this handler changes s.navOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.glyphPad("open-nav", "menu", "Navigation", 16, 4, k.MutedForeground).Label("Open navigation").Style(style.MarginStart(-4)).OnClick(func() {
				s.navOpen = true
			})
		}
		// Back and Forward stand in the strip whatever the page, dimmed
		// with nowhere to go, so neither moves as pages come and go
		// (aria.fm-0hrx.11). They are the strip's and not the sidebar's:
		// the strip is there at every width and beside the rail, and a
		// second Back in the sidebar would say the same thing twice.
		s.backForward()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if w < bpXS {
			ui.Spacer()
			s.glyphPad("bar-search", "search", "Search", 16, 4, k.MutedForeground).OnClick(func() {
				s.openPalette()
			})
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
func (s *Shell) tip(e ui.Element, text string, beside bool) ui.Element {
	if !beside {
		return e.Tooltip(text)
	}
	k := &s.k
	e.Description(text)
	// Tooltip's look: the theme's inverse, its padding, radius and shadow.
	// TODO(mygo 1.0): ui.TooltipBase takes the tip's text in 1.0, which also names the anchor for assistive technology: ui.TooltipBase(anchor, text, fn)
	ui.TooltipBase(e, func(tip ui.Element) {
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
		textPx(13).on(tip.MaxWidth(320).Padding(5, 8).Radius(5).Background(k.Foreground).TextColor(k.Background)).
			Shadow(0, 2, 8, 0, style.RGBA(0, 0, 0, 0.2))
		tip.Children(func() { ui.Text(text) })
		// TODO(mygo 1.0): .MarginStart is an attribute now: put s.MarginStart(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
		tip.AttachTo(e, style.AnchorRight, style.AnchorLeft).MarginStart(6)
	})
	return e
}
