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

// do is run with a toast for the failure, prefixed as formatError does.
func (s *Shell) do(name, failMsg string, fn func() error) {
	epoch := s.epoch
	background(func() {
		if err := fn(); err != nil {
			logQuiet(name, err)
			s.update(func() {
				// The session that made the call: one that has ended
				// toasts over nobody (aria.fm-i24e.33).
				if s.epoch == epoch {
					s.toast(formatError(err, failMsg), toastError, "")
				}
			})
		}
	})
}

func (s *Shell) view() {
	c := ui.Current()
	k := &s.k
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	s.beginFrame()
	// The rig log's reading of this frame, when it is on (rig.go).
	s.rig.begin(c.Now(), s.acct.signedIn)
	defer s.rig.commit()
	// The frame's clock, so everything a handler does this frame — pausing
	// the player, seeking — is anchored to the same instant the view was
	// drawn at (aria.fm-epux.9).
	s.now = c.Now()
	// The stored theme is the app's, whoever is signed in: it is applied
	// before anything reads the tokens, the stages included, as App.tsx
	// applies it on mount (aria.fm-i24e.19.30).
	s.bootTheme()
	// A picked theme's cross-fade sets this frame's tokens before anything
	// reads them (themefade.go).
	s.stepThemeFade()
	themeForeground = s.k.Foreground
	if s.pendingClipboard != "" {
		c.WriteClipboard(s.pendingClipboard)
		s.pendingClipboard = ""
	}
	s.warmAccount()
	s.evictPendingPlay()
	// The bar's clock moves only while something plays; paused, the window
	// asks for no frames at all. The seek line glides from its own Draw,
	// which paints without building the view, so the only thing a frame is
	// needed for here is the timestamp beside it — once a second, which is
	// the finest anything legible there changes (aria.fm-yvdb).
	s.syncGlide(c.Now())
	if s.st.clk.running && !s.st.dragging {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(s.st.clk.untilTick(c.Now(), float64(s.st.durationMs())))
	}
	// TODO(mygo 1.0): .Background(k.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	root := s.body(ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(k.Background)))
	// The painter tells the artwork cache the window's scale (artsize.go).
	s.art.watch(root)
	// Space is the transport's wherever the focus is, as the 0.8.x app's
	// window keydown handler took it before any button: claimed on the root, an
	// element around every focus, it reaches no focused button or slider
	// (a focused one would take it before the window's shortcuts, and the
	// last thing clicked would be clicked again). A text input still types
	// it. An element's shortcut answers only with the focus inside it, so
	// with nothing focused — the app just opened, or after a click that
	// keeps no focus, as the seek line's — the window takes it.
	//
	// Only signed in: signed out the 0.8.x app bound no keys at all, and Space
	// presses the stage's focused button (aria.fm-i24e.19.47).
	s.spacePressed = s.acct.signedIn && (bare(root, ui.KeySpace) || bare(ui.KeySpace))
	s.globalShortcuts()
	s.focusTheme()
	s.readLights()
	root.Children(func() {
		// Signed out, or with no credential for the service, the stage
		// takes the whole window with no chrome (stages.go). Toasts live
		// above App, so they survive.
		if s.stage(w) {
			// Zoom works before sign-in, so its chords and its readout do
			// too: App.tsx binds them outside the signed-in keymap and
			// renders ZoomHud on both stages, over the toasts.
			s.drawToasts()
			s.zoomHud(w)
			return
		}
		// On macOS with the rail, the back bar is one title strip across
		// the top, clear of the traffic lights (darwin.go).
		on := s.titleStrip(w)
		s.stripOn = on
		if on {
			s.backBar(w, !s.lyricsOpen)
		}
		// The row, the content column and the page stack inside it are
		// keyed, so each is the same element whatever is drawn before it
		// this frame: the title strip above the row, the sidebar beside the
		// column (gone below xs), the connection banner and the back bar
		// over the stack. By position the column was child 1 above 520px
		// and child 0 below, and MyGo dropped all it kept under it: a
		// page's scroll, the keyboard focus, and the page it had drawn,
		// which lingered beside the new one for its exit
		// (aria.fm-i24e.19.41).
		ui.Row().Key("content-row").Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch)).Children(func() {
			if w >= bpXS {
				s.sidebar(w, s.sidebarCollapsed(w), false)
				// Placed by hand, the sidebar's edge stands over the column
				// beside it, so the edge is pressed and not what is under.
				s.sidebarEdge(w)
			}
			ui.Column().Key("content").Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				s.connectionBanner(w)
				if !s.lyricsOpen {
					if !on {
						s.backBar(w, true)
					}
					s.pageStack(w)
				} else if fn := pages["lyrics"]; fn != nil {
					fn(s, route{kind: "lyrics"}, w)
				}
			})
		})
		s.nowPlayingBar(w)
		// The side panels stand over the page down to the bar's top, under
		// the dialogs, menus and toasts; drawn after the bar, they know
		// where it starts this frame (panels.go, aria.fm-0hrx.25).
		for _, name := range panelOrder {
			if fn := panels[name]; fn != nil {
				fn(s, w)
			}
		}
		// The off-canvas nav is z-50 over the queue's z-20, so it is drawn
		// after it (aria.fm-i24e.19.47).
		s.navDrawer(w)
		// Toast.tsx's stack is z-50: over the dialogs, and under the palette
		// (z-60), the sign-out confirm and the zoom readout (z-70) and the
		// context menu (z-60), which dim it or cover it
		// (aria.fm-i24e.19.50).
		for _, over := range []bool{false, true} {
			for _, name := range overlayOrder {
				if fn := overlays[name]; fn != nil && overToasts[name] == over {
					fn(s, w)
				}
			}
			if !over {
				s.drawToasts()
			}
		}
		s.drawDates()
		s.drawMenu()
	})
}

// overToasts names the overlays drawn after the toasts.
var overToasts = map[string]bool{"palette": true, "sign-out": true, "zoom-hud": true}

// panels are side panels beside the page (the queue); overlays are the
// dialogs and stages drawn over everything (preferences, credits, sign-out,
// what's new), in overlayOrder. Their files register them in init.
var (
	panels       = map[string]func(s *Shell, w float32){}
	overlays     = map[string]func(s *Shell, w float32){}
	overlayOrder []string
)

func registerPanel(name string, fn func(s *Shell, w float32)) { panels[name] = fn }

func registerOverlay(name string, fn func(s *Shell, w float32)) {
	overlays[name] = fn
	overlayOrder = append(overlayOrder, name)
}

// pageStack is PageStack.tsx with App.tsx's base under it: the detail
// routes stacked above the persisted Library/Search base, which stays
// built so its scroll and its loaded data survive a detail page. A push
// cross-fades the new card in with a short nudge from the right and fades
// the base out; a pop reverses it. Both ride one clock, so the opacities
// always sum to one (aria.fm-epux.9).
func (s *Shell) pageStack(w float32) {
	details := s.nav.details()
	covered := len(details) > 0
	m := featureState(s, "stack", func() *stackMotion { return &stackMotion{} })
	s.navTransitioning = false
	ui.Box().Key("page-stack").Style(style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
		// The hero photo behind the detail pages, painted once for the
		// whole stack rather than per page (aria.fm-epux.3,
		// component_hero.go). The route it draws is held while the last
		// card leaves, as PageStack's backdropKey is, or it would lose its
		// photo on the way out.
		//
		// It never fades itself: it holds the living-color field, which
		// reads what is behind it, and MyGo paints a faded element holding
		// such an effect flat, each thing in it faded on its own, not as
		// one layer. Faded as a whole, the photo showed through its own
		// fading scrim, and the backdrop brightened on the way to the
		// library before it went (aria.fm-8gdy). The base, opaque, carries
		// the cross-fade over it instead, on the same clock, and the
		// backdrop is hidden once the base is whole again.
		blocked := s.blockedState()
		if covered {
			m.backdrop = s.nav.current()
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if m.backdrop.kind != "" {
			gone := !covered && m.baseWhole
			hero := ui.Box().Key("hero-layer").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true)
			hero.Hidden(gone).Children(func() { s.heroBackdrop(m.backdrop) })
			if gone {
				// The last card has left: PageStack renders nothing and its
				// HeroBackdropLayer unmounts, fade state and all, so the
				// next hero has nothing to fade from and shows at once,
				// rather than rising out of the last page's.
				m.backdrop = route{}
				h := s.hero()
				h.fade, h.shown = heroFade{}, ""
			}
		}

		// The base fades only; only the cards move (App.tsx). It is opaque,
		// the window's ground, so its fade is the cross-fade with the hero
		// under it. Once it has finished fading out it is hidden rather
		// than merely transparent, which is what the 0.8.x app's cover did
		// for the pointer and for assistive technology both, and it keeps
		// its state either way.
		// TODO(mygo 1.0): .Background(s.k.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		base := s.card("base").Style(style.Background(s.k.Background))
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		base.Style(ui.LiveOpacity(stackFade(base, !covered)))
		// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
		settled := base.Settled("fade")
		m.baseWhole = !covered && settled
		s.navTransitioning = s.navTransitioning || !settled
		base.Disabled(covered || blocked != "").Hidden(covered && settled).
			Children(func() { s.page(s.nav.stack[0], w) })

		// The front card is the topmost one: it is interactive, opaque and
		// at rest. Everything under it has faded out.
		//
		// The cards have a layer of their own over the hero's. A card that
		// leaves (Back, or the sidebar's Library) goes as MyGo's copy of it,
		// which paints under the live elements beside it: beside the hero
		// layer, it went under the photo, itself fading out on the same
		// clock, so the page vanished and then rose back into view as the
		// photo cleared, on its way out (aria.fm-xgg0). In here it has only
		// the other cards beside it. The layer lets the pointer through to
		// the base where no card is.
		ui.Box().Key("cards").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true).Children(func() {
			for i, r := range details {
				front := i == len(details)-1
				card := s.card(r.slot())
				if !reduceMotion() {
					// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
					card.Transition(pageTransition)
				}
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				card.Style(ui.LiveOpacity(stackFade(card, front)))
				// TODO(mygo 1.0): .Transitioning() returns a ui.Reader[bool] in 1.0: read it with Get in a binding
				settled := card.Settled("fade") && !card.Transitioning()
				s.navTransitioning = s.navTransitioning || !settled
				card.Disabled(!front).Hidden(!front && settled)
				// A card that has faded out under another is hidden, and its
				// page isn't built: a long page one down the stack cost every
				// frame of the one in front (aria.fm-i24e.19.9). What it keeps
				// is in its pageState, its scroll with it, so it comes back as
				// it was left.
				if front || !settled {
					card.Children(func() { s.page(r, w) })
				}
			}
		})

		// A terminal account state covers the page stack rather than
		// hiding it, so the library underneath keeps its scroll
		// (aria.fm-qdud). It is a sibling drawn last, as App.tsx gives it
		// z-30 against the card group's z-1: it covers the detail pages
		// too, and a child of the base would fade out with it.
		if blocked != "" {
			s.accountBlocked(blocked)
		}
	})
}

// stackMotion is what the page stack keeps between frames: the route the
// hero layer draws, held while the last card leaves, as PageStack holds
// its backdropKey for the card it is losing.
type stackMotion struct {
	backdrop route
	// baseWhole is whether the base stood fully faded in, uncovered, in
	// the last frame: the hero under it is hidden from then.
	baseWhole bool
}

// card is one layer of the page stack: the whole content area, clipped,
// drawing nothing of its own — the window's background is the background.
func (s *Shell) card(key string) ui.Element {
	return ui.Column().Key(key).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Overflow(style.Clip))
}

// page draws a route, or says that nothing draws it yet.
func (s *Shell) page(r route, w float32) {
	if fn := pages[r.kind]; fn != nil {
		// The page's slot asks for its loads, so a page opened anew fetches
		// again what failed for an earlier one (load.go).
		defer s.asking(r.slot())()
		fn(s, r, w)
		return
	}
	s.detailPlaceholder(r)
}

// detailPlaceholder is App.tsx's DetailPlaceholder: a route no page draws.
func (s *Shell) detailPlaceholder(r route) {
	k := &s.k
	ui.Column().Style(style.Padding(24, 24+scrollGutter, 24, 24)).Children(func() {
		ui.Column().Style(style.Margin(0, 0, 24, 0)).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			text10.on(ui.Text(strings.ToUpper(r.kind))).Style(style.LetterSpacing(0.1*text10.px), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)))
			text2XL.on(ui.Text("Coming soon")).Style(style.FontWeight(300), style.Margin(4, 0, 0, 0))
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text("id: "+r.id).Style(style.Font(fontMono))).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)), style.Margin(4, 0, 0, 0))
		})
		// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textSM.on(ui.Text("This " + r.kind + " page lands in a follow-up. Press Esc or Alt+← to go back.")).Style(style.TextColor(k.MutedForeground))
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
func (s *Shell) focusTheme() {
	c := ui.Current()
	k := &s.k
	t := &s.uiTheme
	*t = *ui.DarkTheme()
	t.FontSize = c.Theme().FontSize
	t.Font, t.Text, t.Background = fontSans, k.Foreground, k.Background
	t.Focus = theme.WithAlpha(k.Ring, 0.6)
	t.Inverse, t.InverseText = k.Foreground, k.Background
	t.Scrollbar = k.Border
	t.TextMuted = theme.WithAlpha(k.MutedForeground, 0.6)
	t.Accent, t.Border = k.Foreground, k.Border
	c.SetTheme(t)
}

// sidebarPageNeed is the least room the labeled sidebar leaves the page:
// what it leaves at the md breakpoint, where an "auto" sidebar folds.
// Less, and a track row's title is a letter or two (aria.fm-0hrx.33).
const sidebarPageNeed = bpMD - sidebarW

// sidebarCollapsed is App.tsx's: derived, so a resize moves the sidebar
// without touching the preference. The labels stand only where the page
// keeps sidebarPageNeed beside them, whether the listener chose them or
// "auto" did; where it can't, Expand lays them over the page as the
// drawer (aria.fm-0hrx.33).
func (s *Shell) sidebarCollapsed(w float32) bool {
	return s.sidebarMode == "rail" || w-s.sidebarWidth(w) < sidebarPageNeed
}

// pageWidth is the width a primary page is drawn in: the window's, less
// the sidebar beside it. A page's breakpoints are the window's, as the
// TSX's are; this is for what has to fit.
func (s *Shell) pageWidth(w float32) float32 {
	switch {
	case w < bpXS:
		return w
	case s.sidebarCollapsed(w):
		return w - railW
	}
	return w - s.sidebarWidth(w)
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
// (barNow) instead of being a child of the row. Nothing is above the row below xs: the title strip
// needs xs.
func (s *Shell) navDrawer(w float32) {
	// The drawer also stands over the page where the labels can't stand
	// beside it (aria.fm-0hrx.33); it closes once they can.
	if w >= bpXS && !s.sidebarCollapsed(w) {
		s.navOpen = false
	}
	if !s.navOpen {
		return
	}
	k := &s.k
	// TODO(mygo 1.0): .Bottom(s.barNow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("nav-drawer").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(s.barNow), style.Align(style.Stretch)).Children(func() {
		// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Scrim, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		scrim := ui.ButtonBase().Key("scrim").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Background(theme.WithAlpha(k.Scrim, 0.6))).Label("Close navigation")
		// TODO(mygo 1.0): this handler changes s.navOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		scrim.OnClick(func() {
			s.navOpen = false
		})
		// Absolute too, so it stacks over the scrim; stretched by its own
		// top and bottom.
		ui.Row().Key("drawer").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Bottom(0), style.Align(style.Stretch), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Children(func() {
			s.sidebar(w, false, true)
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
