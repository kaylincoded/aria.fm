package window

import (
	"strconv"
	"strings"

	"aria.fm/internal/theme"
	"aria.fm/internal/work"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Tailwind's breakpoints as the 0.8.x app used them, against the window's
// width: xs is aria.fm's own (32.5rem, aria.fm-b0a4).
const (
	bpXS = 520
	bpSM = 640
	bpMD = 768
	bpLG = 1024
)

// Tailwind's radii and the shell's fixed measures, in DIPs. The text
// sizes are in textsize.go, with the line heights they carry.
const (
	// The theme sets --radius to 1rem, and plain `rounded` reads it
	// (compiled: .rounded{border-radius:var(--radius)}), so it is 16px,
	// a pill on anything short; the steps derive from it.
	rounded   = 16 // rounded, rounded-lg: --radius
	roundMD   = 12 // rounded-md: --radius - 0.25rem
	roundSM   = 8  // rounded-sm: --radius - 0.5rem
	roundXL   = 20 // rounded-xl: --radius + 0.25rem
	roundFull = 999
	barH      = 80
	stripH    = 40
	bandH     = 40 // BackBar's h-10, which the sidebar's brand band matches
	sidebarW  = 224
	railW     = 56
	// The labeled sidebar's width is the listener's, between these
	// (aria.fm-0hrx.11): no narrower than it came, which its footer's
	// readouts were set for and a longer one would be cut under, and no
	// wider than anything in it. What they add to it gives way before the
	// page is left less than sidebarPageMin, and a press of the arrows
	// moves it by sidebarStep.
	sidebarMin     = sidebarW
	sidebarMax     = 360
	sidebarPageMin = 480
	sidebarStep    = 16
)

// Shell is App.tsx: the signed-in layout — Sidebar | BackBar over the page
// stack, NowPlayingBar under both — and the providers every page reaches
// (nav, toasts, the context menu, the library set). All of it belongs to
// the window's main thread; work beside it comes back through update.
type Shell struct {
	// Each part says who writes it (aria.fm-supe.3). Everything but
	// shellServices is the window's, written on the main thread: from a
	// frame, or from a function handed to update by a goroutine.
	shellServices
	sessionView
	playingView
	contentView
	chromeView
	frameView
}

func (s *Shell) queueCount() int   { return s.queued }
func (s *Shell) radioActive() bool { return s.radioOn }

// formatQueueCount is lib/queueCount's: past 99 it stops counting.
func formatQueueCount(n int) string {
	if n > 99 {
		return "99+"
	}
	return itoa(n)
}

func itoa(n int) string { return strconv.Itoa(n) }

func newShell(b Backend, update func(func())) *Shell {
	s := &Shell{
		b:          b,
		rev:        newRev(),
		layerOpens: newLayerOpens(),
		k:          theme.AriaTokens,
		nav:        newNav(),
		cache:      map[string]*loaded{},
		pageStates: map[string]any{},
		lib:        newLibrarySet(),
		tab:        "songs",
	}
	s.st.volume = 100
	// What a goroutine hands to update changes the state on the main
	// thread, and the revision after it shows the change (aria.fm-gt8g).
	s.update = func(fn func()) {
		update(func() {
			fn()
			s.touch()
		})
	}
	s.art = newArtwork(s.update)
	return s
}

// background runs fn beside the main thread: work that ends, as a backend
// call whose answer comes back through update does. Goroutines that live
// as long as the app (a ticker, a watcher) are started with go instead. A
// variable so the tests count what is in flight and settle waits for
// exactly that, not for a stretch of quiet (aria.fm-lbce). It is one-shot
// work, so a panic in it is reported and the window goes on (aria.fm-supe.4).
var background = func(fn func()) { work.Go(uiLog, "background work", fn) }

// run makes a backend call beside the main thread, so the network never
// holds a frame, and logs its failure.
func (s *Shell) run(name string, fn func() error) {
	background(func() {
		if err := fn(); err != nil {
			logQuiet(name, err)
		}
	})
}

// do is run with a toast for the failure, prefixed as formatError does, or
// what playFailed shows in its place.
func (s *Shell) do(name, failMsg string, fn func() error) {
	epoch := s.epoch
	background(func() {
		if err := fn(); err != nil {
			logQuiet(name, err)
			s.update(func() {
				// The session that made the call: one that has ended
				// toasts over nobody (aria.fm-i24e.33).
				if s.epoch == epoch {
					s.playFailed(err, failMsg)
				}
			})
		}
	})
}

func (s *Shell) view() {
	c := ui.Current()
	s.post = c.Post
	if viewMade != nil {
		viewMade(s)
	}
	// The window's size is Shell state: what branches on it follows it
	// through the revision (PORTING.md, aria.fm-gt8g).
	size := c.Size()
	at := ui.Untrack(size.Get)
	s.winW, s.winH = at.Width, at.Height
	ui.Watch(size.Get, func(at, _ ui.Size) {
		s.winW, s.winH = at.Width, at.Height
		s.touch()
	})
	// The stored theme is the app's, whoever is signed in: it is applied
	// before anything reads the tokens, the stages included, as App.tsx
	// applies it on mount (aria.fm-i24e.19.30).
	s.bootTheme()
	s.followCover()
	themeInk = &s.k
	// The clock: set now, moved by every handler (act) and, while
	// something plays, once a second (tickClock).
	s.now = c.Now()
	ui.Watch(s.when(func() bool { return s.st.clk.running && !s.st.dragging }), func(on, _ bool) {
		if on {
			s.tickClock()
		}
	})
	// What the v0.11 root did every frame runs after every write instead,
	// before the revision that shows it (reactive.go's housekeep).
	s.housekeep()
	// After each frame the window presents, the bookkeeping that v0.11 did
	// as a frame began and ended: the rig log's readings become the last
	// frame drawn (rig.go), the artwork cache says what it holds when
	// ARIA_ART_LOG asks (artlog.go), and the count of presented frames that
	// tells a failed load's holders apart moves on (load.go). It asks for
	// no frames itself.
	ui.AfterFrame(func() {
		s.presented++
		s.rig.frame(c.Now(), s.acct.signedIn)
		s.art.report()
	})
	// The ground, washed by the cover playing (covercolor.go).
	root := s.body(ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), s.groundFill()))
	// The painter tells the artwork cache the window's scale (artsize.go).
	s.art.watch(root)
	// Space is the transport's wherever the focus is, as the 0.8.x app's
	// window keydown handler took it before any button: claimed on the
	// root, an element around every focus, it reaches no focused button or
	// slider. A text input still types it. Only signed in: signed out the
	// 0.8.x app bound no keys at all, and Space presses the stage's focused
	// button (aria.fm-i24e.19.47). shortcuts.go's spaceKey answers it.
	s.spaceKey(root)
	s.globalShortcuts()
	s.focusTheme()
	s.readLights()
	root.Children(func() {
		s.evenly(s.groundStops)
		// Signed out the stage takes the whole window with no chrome
		// (stages.go). Toasts live above App, so they survive, and zoom
		// works before sign-in, its chords and its readout too: both are
		// the shell's own layers, over either (layers.go).
		// An account the Client ID in use doesn't let in isn't signed in to
		// anything: no app is drawn around the way on (aria.fm-gq6v).
		ui.DynamicOn(bind(s, s.stage), func(at string) {
			switch at {
			case stageSignIn:
				s.signInStage()
			case stageTurnedAway:
				s.turnedAwayStage()
			default:
				s.signedInView()
			}
		})
		s.clientIDOverlay()
		s.shellLayers()
	})
}

// signedInView is App.tsx's shell: the title strip or back bar, the
// sidebar beside the content column, the bar under both, then the panels,
// the drawer, the dialogs and menus over them. The toasts and the zoom
// readout are the root's, and stack among the dialogs by their ranks
// (layers.go).
func (s *Shell) signedInView() {
	// On macOS with the rail, the back bar is one title strip across the
	// top, clear of the traffic lights (darwin.go).
	strip := s.when(func() bool { return s.titleStrip() })
	ui.Show(strip, func() {
		s.backBar(s.when(func() bool { return !s.lyricsOpen }))
	})
	// The row, the content column and the page stack inside it are keyed,
	// so each is the same element whatever is drawn before it: by position
	// the column moved as the sidebar came and went, and MyGo dropped all
	// it kept under it, a page's scroll and the keyboard focus with it
	// (aria.fm-i24e.19.41).
	ui.Row().Key("content-row").Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch)).Children(func() {
		ui.Show(s.when(func() bool { return s.winW >= bpXS }), func() {
			s.sidebar(s.when(func() bool { return s.sidebarCollapsed() }), false)
		})
		ui.Column().Key("content").Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			s.connectionBanner()
			ui.Show(s.when(func() bool { return !s.lyricsOpen }), func() {
				ui.Show(s.when(func() bool { return !s.titleStrip() }), func() {
					s.backBar(func() bool { return true })
				})
				s.pageStack()
			}, func() {
				if fn := pages["lyrics"]; fn != nil {
					fn(s, route{kind: "lyrics"})
				}
			})
		})
		// Placed by hand, the sidebar's edge stands over the column beside
		// it, so the edge is pressed and not what is under. Made after the
		// column, it comes after the page in Tab order, as the 0.8.x app's
		// handle did, not before it (aria.fm-gt8g).
		ui.Show(s.when(func() bool { return s.winW >= bpXS }), s.sidebarEdge)
		// A docked panel's room: the page ends at the panel's left edge
		// and nothing of it lies under the panel (panels.go, aria.fm-krzw).
		ui.Show(s.when(s.docked), func() {
			ui.Box().Key("panel-dock").Style(style.Width(panelW), style.NoShrink(true))
		})
	})
	s.nowPlayingBar()
	// The side panels stand over the page down to the bar's top, under the
	// dialogs, menus and toasts (panels.go, aria.fm-0hrx.25).
	for _, name := range panelOrder {
		if fn := panels[name]; fn != nil {
			fn(s)
		}
	}
	// The off-canvas nav is z-50 over the queue's z-20, so it is made
	// after it (aria.fm-i24e.19.47).
	s.navDrawer()
	// The dialogs, each stacked by its rank among the toasts and the zoom
	// readout, which the root makes (layers.go, aria.fm-i24e.19.50).
	for _, name := range overlayOrder {
		if fn := overlays[name]; fn != nil {
			fn(s)
		}
	}
	s.drawDates()
	s.drawMenu()
}

// viewMade hears each Shell's root made; nil but in tests, whose harness
// lands background work through the window's post.
var viewMade func(s *Shell)

// panels are side panels beside the page (the queue); overlays are the
// dialogs and stages drawn over everything (preferences, credits, sign-out,
// what's new), in overlayOrder. Their files register them in init.
var (
	panels       = map[string]func(s *Shell){}
	overlays     = map[string]func(s *Shell){}
	overlayOrder []string
)

func registerPanel(name string, fn func(s *Shell)) { panels[name] = fn }

func registerOverlay(name string, fn func(s *Shell)) {
	overlays[name] = fn
	overlayOrder = append(overlayOrder, name)
}

// pageStack is PageStack.tsx with App.tsx's base under it: the detail
// routes stacked above the persisted Library/Search base, which stays
// built so its scroll and its loaded data survive a detail page. A push
// fades the new card in with a short nudge from the right and fades the
// base out; a pop reverses it (aria.fm-epux.9). In 1.0 the base and each
// card are made once and kept while their route is in the stack; what
// changes is their opacity, which stackFade animates, and whether they
// take input (aria.fm-gt8g).
func (s *Shell) pageStack() {
	m := featureState(s, "stack", func() *stackMotion { return &stackMotion{baseWhole: ui.NewSignal(false)} })
	covered := s.when(func() bool { return len(s.nav.details()) > 0 })
	blocked := s.when(func() bool {
		at := s.blockedState()
		return at == sessionPremiumRequired || at == sessionOwnerNotPremium
	})
	ui.Box().Key("page-stack").Style(style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
		// The hero photo behind the detail pages, painted once for the
		// whole stack rather than per page (aria.fm-epux.3,
		// component_hero.go). The route it draws is held while the last
		// card leaves, as PageStack's backdropKey is, or it would lose its
		// photo on the way out. It never fades itself: it holds the
		// living-color field, which MyGo paints flat when faded; the
		// opaque base carries the cross-fade over it instead, and the
		// backdrop is hidden once the base is whole again (aria.fm-8gdy).
		backdrop := bind(s, func() route {
			if covered() {
				m.backdrop = s.nav.current()
			}
			return m.backdrop
		})
		ui.Show(func() bool { return backdrop().kind != "" }, func() {
			ui.Box().Key("hero-layer").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true).
				Hidden(func() bool { return !covered() && m.baseWhole.Get() }).
				Children(func() { s.heroBackdrop(backdrop) })
		})

		// The base fades only; only the cards move (App.tsx). Once it has
		// finished fading out it is hidden rather than merely transparent,
		// for the pointer and for assistive technology both, and it keeps
		// its state either way.
		fade := stackFade(func() bool { return !covered() })
		// The fade and the opaque ground are the section box's, below, not
		// the base's: a LiveOpacity layer kept painting what it held before
		// the DynamicOn inside it swapped the section, until the fade ended,
		// so the old section showed through the whole fade-in. A box made
		// with the section has no such picture (aria.fm-gt8g.29).
		base := s.card("base")
		ui.Watch(func() bool { return !covered() && fade.Settled() }, func(whole, _ bool) {
			m.baseWhole.Set(whole)
			if whole && !covered() {
				// The last card has left: PageStack renders nothing and
				// its HeroBackdropLayer unmounts, fade state and all, so
				// the next hero shows at once rather than rising out of
				// the last page's.
				m.backdrop = route{}
				h := s.hero()
				h.fade, h.shown = heroFade{}, ""
				s.touch()
			}
		})
		// 1.0 dims a disabled element; the covered base was never dimmed.
		base.Disabled(func() bool { return covered() || blocked() }).DimDisabled(false).
			Hidden(func() bool { return covered() && fade.Settled() }).
			Children(func() {
				// The base is the section's primary page; a section switch
				// makes the new one (nav.go's reset).
				//
				// The page that leaves stays in the tree while MyGo plays
				// out what leaves with it, and stayed painted: a section
				// switch from a detail page flashed the old section as the
				// base faded back in (aria.fm-gt8g.29). Each page sits in a
				// box of the card's size that hides once its section is no
				// longer the stack's, so the old one is never drawn again.
				ui.DynamicOn(bind(s, func() route { return s.nav.stack[0] }), func(r route) {
					s.card("section").
						Style(s.groundFill(), ui.LiveOpacity(fade)).
						Hidden(s.when(func() bool { return s.nav.stack[0].key() != r.key() })).
						Children(func() {
							s.evenly(s.groundStops)
							s.page(r)
						})
				})
			})

		// The cards have a layer of their own over the hero's, so a card
		// that leaves goes under the other cards and not under the photo
		// (aria.fm-xgg0). The layer lets the pointer through to the base
		// where no card is.
		ui.Box().Key("cards").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true).Children(func() {
			ui.For(bind(s, s.nav.details), route.slot, func(r route) {
				front := s.when(func() bool {
					d := s.nav.details()
					return len(d) > 0 && d[len(d)-1].slot() == r.slot()
				})
				card := s.card(r.slot())
				if !reduceMotion() {
					card.Style(pageCard)
				}
				fade := cardFade(front)
				card.Style(ui.LiveOpacity(fade))
				// A card that has faded out under another is hidden, and
				// takes no input; it keeps its page, scroll and all, so it
				// comes back as it was left (aria.fm-i24e.19.9).
				card.Disabled(func() bool { return !front() }).DimDisabled(false).
					Hidden(func() bool { return !front() && fade.Settled() }).
					Children(func() { s.page(r) })
			})
		})

		// A terminal account state covers the page stack rather than
		// hiding it, so the library underneath keeps its scroll
		// (aria.fm-qdud): drawn last, it covers the detail pages too.
		ui.Show(blocked, s.accountBlocked)
	})
}

// stackMotion is what the page stack keeps across its life: the route the
// hero layer draws, held while the last card leaves, as PageStack holds
// its backdropKey for the card it is losing, and whether the base stands
// fully faded in, uncovered, which hides the hero under it.
type stackMotion struct {
	backdrop  route
	baseWhole *ui.Signal[bool]
}

// card is one layer of the page stack: the whole content area, clipped,
// drawing nothing of its own — the window's background is the background.
func (s *Shell) card(key string) ui.Element {
	return ui.Column().Key(key).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Overflow(style.Clip))
}

// page draws a route, or says that nothing draws it yet.
func (s *Shell) page(r route) {
	if fn := pages[r.kind]; fn != nil {
		// The page's slot asks for its loads, so a page opened anew fetches
		// again what failed for an earlier one (load.go).
		defer s.asking(r.slot())()
		fn(s, r)
		return
	}
	s.detailPlaceholder(r)
}

// detailPlaceholder is App.tsx's DetailPlaceholder: a route no page draws.
func (s *Shell) detailPlaceholder(r route) {
	k := &s.k
	ui.Column().Style(style.Padding(24, 24+scrollGutter, 24, 24)).Children(func() {
		ui.Column().Style(style.Margin(0, 0, 24, 0)).Children(func() {
			text10.on(ui.Text(strings.ToUpper(r.kind))).Style(style.LetterSpacing(0.1*text10.px), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.6) })))
			text2XL.on(ui.Text("Coming soon")).Style(style.FontWeight(300), style.Margin(4, 0, 0, 0))
			textXS.on(ui.Text("id: "+r.id)).Style(style.Font(fontMono)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })), style.Margin(4, 0, 0, 0))
		})
		textSM.on(ui.Text("This " + r.kind + " page lands in a follow-up. Press Esc or Alt+← to go back.")).Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
	})
}

// globalShortcuts is lib/useGlobalShortcuts.ts's keys that need no page,
// ported whole in shortcuts.go beside the table they come from
// (aria.fm-epux.4).
func (s *Shell) globalShortcuts() { s.keymap() }

// navArtist and the rest are the one place the menus and links navigate
// from, as the 0.8.x app's callbacks were.
func (s *Shell) navArtist(id string)   { s.navigate(route{kind: "artist", id: id}) }
func (s *Shell) navAlbum(id string)    { s.navigate(route{kind: "album", id: id}) }
func (s *Shell) navPlaylist(id string) { s.navigate(route{kind: "playlist", id: id}) }
func (s *Shell) navRadio(seed string)  { s.navigate(route{kind: "station", id: seed}) }
func (s *Shell) navigate(r route) {
	s.lyricsOpen = false
	// A navigation asked for from the palette (a row's menu, an artist link)
	// closes it, as the TSX's run() does, whether or not the stack then
	// changes (aria.fm-i24e.19.26).
	s.paletteOpen = false
	s.nav.navigate(r)
}

// focusTheme puts the app's look on MyGo's theme, which is what anything
// outside the root draws with: ui.Overlay builds the palette, the dialogs,
// the context menu and the toasts above the window, not inside the root,
// so the root's Font and TextColor never reached them and they fell back
// to the theme's — the system sans. Creato Display and the foreground go
// on the theme for them, and keyboard focus rings in --color-ring at 60%
// as globals.css rings it, not MyGo's blue. MyGo already rings only focus
// that came from the keyboard and drops it on a click, which is main.tsx's
// data-keyboard-nav gate.
//
// It is also everything MyGo draws itself, and none of that may come from
// the desktop (aria.fm-i24e.19.7). The theme a frame starts with is MyGo's
// light or dark one, by the system's appearance, with the desktop's accent
// and contrast settings on top; the app is dark-only (globals.css pins
// color-scheme: dark) and paints from its own tokens. Copying that theme
// and overriding three fields left the rest to the desktop: on a light one
// a tooltip was the app's near-white ink on MyGo's white, a scroll bar
// thumb black at 32% on black, a placeholder the desktop's secondary gray,
// and a caret, a selection and an input's border took the desktop's accent.
// So the theme is built from one fixed base and the tokens, every frame (a
// frame always starts from MyGo's own):
//
//   - Inverse and InverseText, Element.Tooltip's fill and ink: the
//     foreground and the background, the pair the rail's own tip wears
//     (component_chrome.go).
//   - Scrollbar: --color-border, globals.css's ::-webkit-scrollbar-thumb.
//     Its 10px less the 2px transparent border each side is MyGo's 6.
//   - TextMuted, a placeholder's ink: `placeholder:text-muted-foreground/60`
//     on all three inputs that have one.
//   - Accent, the caret: the 0.8.x app's caret-color was the input's own
//     color.
//   - Border, which an input's border mixes from on hover.
//   - Background, the window's own before the root is painted over it.
//
// Selection has no rule in globals.css, so it stays MyGo's dark highlight
// on every desktop. The desktop's text size is not appearance and still
// arrives, in FontSize.
//
// v0.11 set it every frame; here it is set again as the tokens move (a
// theme change, each step of a fade), as a new value, which is how the
// window tells a change (aria.fm-gt8g). The desktop's text size is the
// window's as the root mounts, before this theme replaces the system's:
// read once, on purpose.
func (s *Shell) focusTheme() {
	c := ui.Current()
	k := &s.k
	size := ui.Untrack(func() float32 { return c.Theme().FontSize })
	ui.Watch(bind(s, func() theme.Tokens { return *k }), func(_, _ theme.Tokens) {
		t := new(ui.Theme)
		*t = *ui.DarkTheme()
		t.FontSize = size
		t.Font, t.Text, t.Background = fontSans, k.Foreground, k.Background
		t.Focus = focusColor(k)
		t.Inverse, t.InverseText = k.Foreground, k.Background
		t.Scrollbar = k.Border
		t.TextMuted = theme.WithAlpha(k.MutedForeground, 0.6)
		t.Accent, t.Border = k.Foreground, k.Border
		s.uiTheme = *t
		c.SetTheme(t)
	})
}

// focusColor is the keyboard focus ring's color: the theme's ring, whole.
// At 60% it was 2.5:1 on the default dark ground, under the 3:1 a focus
// indicator needs (WCAG 1.4.11, 2.4.7; aria.fm-sqdo).
func focusColor(k *theme.Tokens) style.Color { return k.Ring }

// sidebarPageNeed is the least room the labeled sidebar leaves the page:
// what it leaves at the md breakpoint, where an "auto" sidebar folds.
// Less, and a track row's title is a letter or two (aria.fm-0hrx.33).
const sidebarPageNeed = bpMD - sidebarW

// sidebarCollapsed is App.tsx's: derived, so a resize moves the sidebar
// without touching the preference. The labels stand only where the page
// keeps sidebarPageNeed beside them, whether the listener chose them or
// "auto" did; where it can't, Expand lays them over the page as the
// drawer (aria.fm-0hrx.33).
func (s *Shell) sidebarCollapsed() bool {
	return s.sidebarMode == "rail" || s.winW-s.sidebarWidth() < sidebarPageNeed
}

// pageWidth is the width a primary page is drawn in: the window's, less
// the sidebar beside it and a side panel docked beside it (docked). A
// page's breakpoints are the window's, as the TSX's are; this is for what
// has to fit.
func (s *Shell) pageWidth() float32 {
	if s.docked() {
		return s.pageWidthUndocked() - panelW
	}
	return s.pageWidthUndocked()
}

// pageWidthUndocked is pageWidth with no panel docked.
func (s *Shell) pageWidthUndocked() float32 {
	w := s.winW
	switch {
	case w < bpXS:
		return w
	case s.sidebarCollapsed():
		return w - railW
	}
	return w - s.sidebarWidth()
}

// navDrawer is App.tsx's off-canvas nav below xs: the full sidebar over the
// content row — not the bar, which stays live under it — at the row's full
// height, so its footer sits at the bottom, behind a scrim that closes it.
// Past xs the open state drops, or the drawer springs back on the next
// narrowing.
//
// It is `absolute inset-0 z-50` in the content row, and the queue panel is
// z-20, so where the two overlap the drawer and its scrim are on top. MyGo
// stacks by drawing order alone, and the panels are drawn at the window's
// root after the bar, whose top they stop at, so the drawer is drawn after
// them, at the root too, and stops where the bar starts this frame
// (barTop) instead of being a child of the row. Nothing is above the row below xs: the title strip
// needs xs.
func (s *Shell) navDrawer() {
	// The drawer also stands over the page where the labels can't stand
	// beside it (aria.fm-0hrx.33); it closes once they can.
	ui.Watch(s.when(func() bool { return s.winW >= bpXS && !s.sidebarCollapsed() }), func(roomy, _ bool) {
		if roomy && s.navOpen {
			s.navOpen = false
			s.touch()
		}
	})
	k := &s.k
	ui.Show(s.when(func() bool { return s.navOpen }), func() {
		ui.Row().Key("nav-drawer").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
			style.Bottom(s.barTop), style.Align(style.Stretch)).Children(func() {
			ui.ButtonBase().Key("scrim").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
				style.Background(bind(s, func() style.Color { return theme.WithAlpha(k.Scrim, 0.6) }))).Label("Close navigation").
				OnClick(s.act(func() { s.navOpen = false }))
			// Absolute too, so it stacks over the scrim; stretched by its
			// own top and bottom.
			ui.Row().Key("drawer").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Bottom(0), style.Align(style.Stretch), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Children(func() {
				s.sidebar(func() bool { return false }, true)
			})
		})
	})
}

// refreshCache re-reads the sidebar's cache readout (App.tsx's
// refreshCache), beside the main thread.
func (s *Shell) refreshCache() {
	b := s.b
	background(func() {
		cs := b.GetCacheStats()
		s.update(func() { s.acct.setCache(cs) })
	})
}
