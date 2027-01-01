package window

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// sidebar is Sidebar.tsx: 224px with labels, a 56px rail of icons, or the
// drawer below xs. Its width follows the listener's drag pixel by pixel;
// what is in it is made again as it turns rail or labels (aria.fm-gt8g).
func (s *Shell) sidebar(rail func() bool, drawer bool) {
	k := &s.k
	width := bind(s, func() float32 {
		switch {
		case rail():
			return railW
		case !drawer:
			return s.sidebarWidth()
		}
		return sidebarW
	})
	ui.Column().Style(style.Width(width), style.NoShrink(true), style.Background(s.color(func() style.Color { return k.Chrome })),
		style.BorderColor(s.color(func() style.Color { return k.Border })), style.BorderWidth(0, 1, 0, 0)).Children(func() {
		ui.DynamicOn(rail, func(rail bool) { s.sidebarIn(rail, drawer) })
	})
}

// sidebarRows is what the sidebar's three rows and its whole footer take
// below the brand band.
const sidebarRows = 240

// roomForDiagnostics is whether the sidebar is tall enough for the footer's
// readouts below every row. Shorter, they go first: the rows, Sign out and
// Preferences are what the sidebar is for (aria.fm-305e).
func (s *Shell) roomForDiagnostics() bool {
	band := float32(bandH)
	if s.lightsOn {
		band = titleBandH
	}
	return s.winH-s.barTop() >= band+sidebarRows
}

// sidebarIn is what the sidebar holds, as a rail or with its labels.
func (s *Shell) sidebarIn(rail, drawer bool) {
	k := &s.k
	// Brand band: BackBar's geometry, so both share one rule.
	band := ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.BorderColor(s.color(s.frameRule)), style.BorderWidth(0, 0, 1, 0))
	// Under the title strip the rail's band is no longer at the
	// window's top.
	if rail {
		s.brandBand(band, 0, func() bool { return !s.titleStrip() }).Style(style.Justify(style.Center))
	} else {
		s.brandBand(band, 16, func() bool { return true }).Style(style.Justify(style.SpaceBetween))
	}
	band.Children(func() {
		if !rail {
			ui.Row().Children(func() {
				textXL.on(ui.Text("aria")).Style(style.Font(fontWordmark), style.LetterSpacing(-0.5))
				textXL.on(ui.Text(".fm")).Style(style.Font(fontWordmark), style.LetterSpacing(-0.5), style.TextColor(s.color(func() style.Color { return s.theme().base.Primary })))
			})
		}
		switch {
		case drawer:
			s.glyph("close-nav", "x", "Close navigation", 16, s.tokenOf(&k.MutedForeground), false).OnClick(s.act(func() {
				s.navOpen = false
			}))
		case rail:
			b := ui.ButtonBase().Key("expand").Style(style.MarginLeft(1), style.Width(32), style.Height(32), style.Radius(roundMD),
				s.chromeFill(nil, func() style.Color { return s.frameFill(k.Secondary, 0.55) })).Label("Expand sidebar")
			s.tip(b, "Expand sidebar", true)
			b.OnClick(s.act(func() {
				if s.sidebarMode != "expanded" {
					s.sidebarMode = "expanded"
					s.saveUIPrefs()
				}
				// Too narrow for the labels beside the page: they
				// come over it (aria.fm-0hrx.33).
				if s.sidebarCollapsed() {
					s.navOpen = true
				}
			}))
			// Rail brand: the mark IS the toggle. At 56px there is room
			// for one control, so the monogram becomes the expand glyph
			// on hover and keyboard focus.
			hovered, keyed := ui.NewSignal(false), ui.NewSignal(false)
			b.OnHover(hovered.Set)
			b.OnFocus(func(in bool) { keyed.Set(in && b.FocusVisible()) })
			b.Children(func() {
				ui.Show(func() bool { return hovered.Get() || keyed.Get() }, func() {
					ui.Icon(icon("panel-left")).Style(style.FontSize(16), style.TextColor(s.color(func() style.Color { return k.Foreground })))
				}, func() {
					mark := ui.Box().Key("monogram").Style(style.Width(22), style.Height(22)).Draw(func(p *ui.Painter, r ui.Rect) {
						p.Image(monogram(k.Foreground, k.Primary, 0), r, ui.FillBox)
					})
					repaintOnTokens(mark, bind(s, func() [2]style.Color { return [2]style.Color{k.Foreground, k.Primary} }))
				})
			})
		default:
			b := ui.ButtonBase().Key("collapse").Style(style.Width(28), style.Height(28), style.Radius(roundMD),
				s.chromeFill(nil, func() style.Color { return s.frameFill(k.Secondary, 0.55) })).Label("Collapse sidebar").Tooltip("Collapse sidebar").Group()
			b.OnClick(s.act(func() {
				s.sidebarMode = "rail"
				s.saveUIPrefs()
			}))
			b.Children(func() {
				ui.Icon(icon("panel-left")).Style(style.FontSize(16), s.groupInk(func() style.Color { return k.MutedForeground }, func() style.Color { return k.Foreground }))
			})
		}
	})

	// In a short window the rows scroll rather than run under the footer
	// (aria.fm-305e).
	nav := ui.ScrollView().Key("nav").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(12, 0, 12, 0), style.Gap(2))
	// The rail is 55 wide inside its border, so what is centered in that sits
	// on a half pixel. Centered on the whole 56 its glyphs are on whole ones,
	// and the rows' are where they are with their labels (aria.fm-c9rw).
	if rail {
		nav.Style(style.PaddingLeft(6), style.PaddingRight(5))
	} else {
		nav.Style(style.PaddingX(8))
	}
	deep := func() bool { return s.nav.inside() }
	on := func(section string) (active, ancestor func() bool) {
		return s.when(func() bool { return s.nav.primary() == section && !deep() }),
			s.when(func() bool { return s.nav.primary() == section && deep() })
	}
	nav.Children(func() {
		active, ancestor := on("library")
		s.navRow("Library", "library", scLibrary, rail, active, ancestor, func() {
			s.lyricsOpen, s.navOpen = false, false
			s.nav.reset("library")
		})
		// The Search row opens the command palette (aria.fm-6ze).
		// The caps name the same action the click performs.
		active, ancestor = on("search")
		s.navRow("Search", "search", scPalette, rail, active, ancestor, func() {
			s.navOpen = false
			s.openPalette()
		})
		// Stats is the third primary (aria.fm-wl67.4).
		active, ancestor = on("stats")
		s.navRow("Stats", "chart-no-axes-column", "", rail, active, ancestor, func() {
			s.lyricsOpen, s.navOpen = false, false
			s.nav.reset("stats")
		})
	})

	foot := ui.Column().Style(style.NoShrink(true), style.Padding(12, 0, 12, 0), style.Gap(8), style.BorderColor(s.color(s.frameRule)), style.BorderWidth(1, 0, 0, 0))
	if rail {
		foot.Style(style.PaddingLeft(9), style.PaddingRight(8), style.Align(style.Center))
	} else {
		foot.Style(style.PaddingX(16))
	}
	foot.Children(func() {
		diagnostics := func() {
			diag := func(t func() string, a float32) {
				text10.on(ui.Text(s.text(func() string { return strings.ToUpper(t()) }))).Style(style.Font(fontMono)).
					Style(style.LetterSpacing(1), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, a) })), style.SingleLine(true))
			}
			diag(func() string {
				auth := "—"
				if s.acct.signedIn {
					auth = "ok"
				}
				return "auth:" + auth + " · " + sessionLabel(s.acct.session)
			}, 0.8)
			ui.Show(s.when(func() bool { return s.acct.signedIn && s.acct.cacheOn }), func() {
				diag(func() string { return "cache " + fmtBytes(s.acct.cacheUsed) + " / " + fmtBytes(s.acct.cacheCap) }, 0.6)
			})
			text10.on(ui.Text(s.text(func() string { return "v" + strings.TrimPrefix(s.acct.version, "v") }))).Style(style.Font(fontMono)).
				Style(style.LetterSpacing(1), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.5) })))
		}
		if !rail {
			ui.Show(s.when(s.roomForDiagnostics), diagnostics)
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
			out := ui.ButtonBase().Key("sign-out").Label("Sign out").Group()
			if rail {
				out.Style(style.Padding(4))
			}
			s.tip(out, "Sign out", rail)
			ink := s.groupInk(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) }, func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })
			out.OnClick(s.act(func() {
				s.confirmSignOut = true
			}))
			out.Children(func() {
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Icon(icon("log-out")).Style(style.FontSize(12), ink)
					if !rail {
						textXS.on(ui.Text("sign out")).Style(ink)
					}
				})
			})
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				if !rail {
					s.keyCaps("preferences-caps", scPreferences)
				}
				s.glyphInLine("preferences", "settings", "Preferences ("+modKeyName()+"+,)", 13, 4, s.tokenAlpha(&k.MutedForeground, 0.7), rail).OnClick(s.act(func() {
					// The drawer's every action closes it (App.tsx:
					// setPreferencesOpen(true); setNavOpen(false)); a
					// docked sidebar has no navOpen to drop.
					s.preferencesOpen, s.navOpen = true, false
				}))
			})
		})
	})
}

// chromeFill is a fill that moves with the theme, rest (nil for none) and
// the one it takes under the pointer: a style state's values are
// constants, so the pair is made again as the tokens change
// (aria.fm-gt8g).
func (s *Shell) chromeFill(rest, hover func() style.Color) style.Attr {
	return style.Dynamic(bind(s, func() style.Attr {
		under := style.Hover(style.Background(hover()))
		if rest == nil {
			return under
		}
		return style.Of(style.Background(rest()), under)
	}))
}

// frameFill is a fill on the frame, the sidebar or a side panel: dark on a
// dark ground, and on a light one, whose frame is as deep as the ramp's
// fills, the card's near-white at alpha a (aria.fm-4vgw.5).
func (s *Shell) frameFill(dark style.Color, a float32) style.Color {
	if s.lightGround() {
		return theme.WithAlpha(s.k.Card, a)
	}
	return dark
}

// frameRule is the line under a side panel's header, and the sidebar's two.
// On a light frame the theme's border is a groove cut in it, which drew the
// eye to the header (aria.fm-4vgw.5); there it is a trace of the ink.
func (s *Shell) frameRule() style.Color {
	if s.lightGround() {
		return theme.WithAlpha(s.k.Foreground, frameRuleLight)
	}
	return s.k.Border
}

// frameRuleLight is how much of the ink that trace is.
const frameRuleLight = 0.022

// barTrack is a quiet fill on the player bar, the volume's track and a count:
// on a light theme the bar is as deep as the ramp's own, which vanished on
// it (aria.fm-4vgw.5).
func (s *Shell) barTrack() style.Color {
	if s.lightGround() {
		return theme.WithAlpha(s.k.Foreground, 0.16)
	}
	return s.k.Secondary
}

// groupInk is a text color that moves with the theme, rest and the one it
// takes while the group around it (Element.Group) is hovered.
func (s *Shell) groupInk(rest, hover func() style.Color) style.Attr {
	return style.Dynamic(bind(s, func() style.Attr {
		return style.Of(style.TextColor(rest()), style.GroupHover(style.TextColor(hover())))
	}))
}

// backForward is the strip's pair: Back with its word, as it has always
// read, and Forward as its chevron.
func (s *Shell) backForward() {
	k := &s.k
	step := func(key, label, tip string, can func() bool) ui.Element {
		b := ui.ButtonBase().Key(key).Style(style.Padding(4, 0, 4, 0), style.Radius(rounded)).Label(label).Disabled(func() bool { return !can() }).DimDisabled(false).Group()
		b.Tooltip(func() string {
			if can() {
				return tip
			}
			return ""
		})
		b.Style(style.Opacity(func() float32 { return dim(!can(), 0.3) }))
		return b
	}
	// The ink brightens under the pointer only where there is somewhere
	// to go.
	ink := func(can func() bool) style.Attr {
		return style.Dynamic(bind(s, func() style.Attr {
			if !can() {
				return style.TextColor(k.MutedForeground)
			}
			return style.Of(style.TextColor(k.MutedForeground), style.GroupHover(style.TextColor(k.Foreground)))
		}))
	}
	canBack := s.when(func() bool { return s.nav.canBack() })
	back := step("back", "Back", "Back (Esc)", canBack).Style(style.PaddingX(8), style.MarginStart(-4))
	back.OnClick(s.act(func() { s.nav.back() }))
	back.Children(func() {
		at := ink(canBack)
		ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
			ui.Icon(icon("chevron-left")).Style(style.FontSize(16), at)
			textXS.on(ui.Text("Back")).Style(at)
		})
	})
	canForward := s.when(func() bool { return s.nav.canForward() })
	fwd := step("forward", "Forward", "Forward (Alt+Right)", canForward).Style(style.PaddingX(4))
	fwd.OnClick(s.act(func() { s.nav.forward() }))
	fwd.Children(func() {
		ui.Icon(icon("chevron-right")).Style(style.FontSize(16), ink(canForward))
	})
}

// navRow is Sidebar.tsx's NavButton: the page you are on fills with accent;
// its section, under a detail page, is lit without the fill. onClick runs
// for a click.
func (s *Shell) navRow(label, glyph string, caps shortcutID, rail bool, active, ancestor func() bool, onClick func()) {
	k := &s.k
	signedIn := s.when(func() bool { return s.acct.signedIn })
	// text-sm is the button's, so the key caps in it take its line too.
	b := textSM.on(ui.ButtonBase().Key("nav-" + label)).Style(style.Radius(rounded)).Label(label).
		Disabled(func() bool { return !signedIn() }).Group()
	if rail {
		s.tip(b.Style(style.Padding(6, 8, 6, 8)), label, true)
	} else {
		// A label's line is 4 taller than the glyph, so less padding makes
		// the row the rail's height: toggling the sidebar moves no glyph
		// (aria.fm-c9rw).
		b.Style(style.Padding(4, 12, 4, 12))
	}
	b.Style(style.Dynamic(bind(s, func() style.Attr {
		if active() {
			fill := style.Background(s.frameFill(k.Accent, 1))
			if s.lightGround() {
				return style.Of(fill, style.Shadow(tileShadow))
			}
			return fill
		}
		return style.Of(style.Background(style.Transparent), style.Hover(style.Background(s.frameFill(k.Secondary, 0.55))))
	})), style.Opacity(func() float32 { return dim(!signedIn(), 0.3) }))
	ink := style.Dynamic(bind(s, func() style.Attr {
		if active() || ancestor() {
			return style.TextColor(k.Foreground)
		}
		return style.Of(style.TextColor(k.MutedForeground), style.GroupHover(style.TextColor(k.Foreground)))
	}))
	// The selected fill and the glyph with it move on the page stack's
	// clock, not a transition of their own, so a nav-driven change does
	// not read as a separate event from the page sliding in (.nav-row,
	// aria.fm-jkcs).
	moves := style.Of()
	if !reduceMotion() {
		moves = navFill
	}
	b.Style(moves)
	b.OnClick(s.act(onClick))
	b.Children(func() {
		row := ui.Row().Style(style.Grow(1), style.Gap(10), style.Align(style.Center))
		if rail {
			row.Style(style.Justify(style.Center))
		}
		row.Children(func() {
			ui.Icon(icon(glyph)).Style(style.FontSize(16), ink, moves)
			if !rail {
				ui.Text(label).Style(ink, moves)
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

// gutterWhileOverflowing is the room the 0.8.x app's other scrollers gave
// their 10px scrollbar: `overflow-y-auto` without `scrollbar-gutter`, so the
// bar took room only while there was something to scroll (the queue panel,
// the palette's list, the Preferences pane, credits, What's New, lyrics).
// MyGo's bar floats and takes none, so the content was 10 wider than the
// 0.8.x app's whenever it overflowed (aria.fm-i24e.33). It returns what to
// add to el's right padding, a binding that follows el's content as it
// comes to overflow and stops (style.PaddingEnd(func() float32 { return 8 +
// g() })). el's scrolling is its own while it is mounted, from the top as a
// mounted element starts; key names it, as it did when the state outlived
// the element (aria.fm-gt8g). release, if given, is overflowGutter's.
func (s *Shell) gutterWhileOverflowing(key string, el ui.Element, release ...func() any) func() float32 {
	_ = key
	return overflowGutter(el, ui.NewScrollState(), release...)
}

// overflowGutter is gutterWhileOverflowing for a scroller that keeps its
// own ScrollState in st. Whether the content overflows is known once the
// frame is laid out, so the gutter follows the content one frame late,
// where Chromium lays the bar out with it.
//
// Once on, the gutter holds while the scroller's size stays, and while
// release's value, if given, stays: content that overflows by less than
// the gutter takes from it (a square cover that the gutter narrows, and so
// shortens) fits once the gutter is there, and a gutter that went with the
// overflow brought it back, flipping the two on every frame. Chromium
// keeps the bar it laid out in that case. What the content shows (a song,
// a page) is release's to say; its value must be comparable (aria.fm-gt8g).
func overflowGutter(el ui.Element, st *ui.ScrollState, release ...func() any) func() float32 {
	el.TrackScroll(st)
	size := el.Size()
	var held bool
	var heldAt ui.Size
	var heldFor any
	// fresh says the overflow read is of a layout since the release key
	// last changed: as it changes, the scroller still reports the last
	// frame's overflow, the old content's, which must not hold the gutter
	// for the new (aria.fm-gt8g).
	fresh, staleMax := true, float32(0)
	return func() float32 {
		sz := size.Get()
		var key any
		for _, r := range release {
			key = r()
		}
		maxY := st.MaxY()
		if key != heldFor {
			fresh, staleMax = false, maxY
		}
		if sz != heldAt || key != heldFor {
			held, heldAt, heldFor = false, sz, key
		}
		if !fresh && maxY != staleMax {
			fresh = true
		}
		if maxY > 0.5 {
			held = held || fresh
			return scrollGutter
		}
		if held {
			return scrollGutter
		}
		return 0
	}
}

// backBar is BackBar.tsx: its height is always reserved, so the page never
// jumps as Back appears; below xs it holds the way to the off-canvas
// sidebar, and a second door to search.
//
// As the title strip (titleStrip) it spans the window, its controls right
// of the traffic lights; controls is false while lyrics cover the page,
// when the strip stays and is empty.
func (s *Shell) backBar(controls func() bool) {
	k := &s.k
	narrow := s.when(func() bool { return s.winW < bpXS })
	bar := ui.Row().Style(style.NoShrink(true), style.Gap(4), style.Align(style.Center), style.Background(s.color(func() style.Color { return k.Background })),
		style.BorderColor(s.color(func() style.Color { return theme.WithAlpha(k.Border, 0.4) })), style.BorderWidth(0, 0, 1, 0))
	// The title band (darwin.go): its height, a drag handle the Back
	// control paints over, and clear of the lights where it starts at the
	// window's left edge.
	plain := style.Of(style.Height(bandH), style.Padding(0, 12, 0, 12))
	bar.Style(style.Dynamic(bind(s, func() style.Attr {
		if !s.lightsOn {
			return plain
		}
		left := float32(12)
		if s.titleStrip() || s.winW < bpXS {
			left += s.lightsLeft
		}
		return style.Of(style.Height(titleBandH), style.Padding(0, 12, 0, left))
	})))
	if darwinShell {
		bar.DragWindow()
	}
	bar.Children(func() {
		ui.Show(controls, func() {
			ui.Show(narrow, func() {
				// aria-label "Open navigation", title "Navigation". -ml-1, as
				// Back below: the glyph, not the button's padding, stands on
				// the strip's px-3 (aria.fm-i24e.23). Padded evenly, so the
				// glyph centers on the bar, and on macOS on the traffic
				// lights; glyphInLine stood it on a text baseline, 3px high
				// (aria.fm-3btp).
				s.glyphPad("open-nav", "menu", "Navigation", 16, 4, s.tokenOf(&k.MutedForeground)).Label("Open navigation").Style(style.MarginStart(-4)).OnClick(s.act(func() {
					s.navOpen = true
				}))
			})
			// Back and Forward stand in the strip whatever the page, dimmed
			// with nowhere to go, so neither moves as pages come and go
			// (aria.fm-0hrx.11). They are the strip's and not the
			// sidebar's: the strip is there at every width and beside the
			// rail, and a second Back in the sidebar would say the same
			// thing twice.
			s.backForward()
			ui.Show(narrow, func() {
				ui.Spacer()
				s.glyphPad("bar-search", "search", "Search", 16, 4, s.tokenOf(&k.MutedForeground)).OnClick(s.act(func() {
					s.openPalette()
				}))
			})
		})
	})
}

func sessionLabel(state string) string {
	switch state {
	case "", "idle":
		return "off"
	case "connected":
		return "ready"
	case "premium-required", "owner-not-premium":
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
	// Tooltip's look: the theme's inverse, its padding, radius and shadow.
	// The text names e for assistive technology too.
	ui.TooltipBase(e, text, func(tip ui.Element) {
		textPx(13).on(tip).Style(style.MaxWidth(320), style.Padding(5, 8, 5, 8), style.Radius(5),
			style.Background(s.color(func() style.Color { return k.Foreground })), style.TextColor(s.color(func() style.Color { return k.Background })),
			style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: style.RGBA(0, 0, 0, 0.2)}))
		ui.Text(text)
	})
	return e.TooltipPlacement(ui.Placement{Side: ui.SideRight, Align: style.Center, Offset: 6})
}
