package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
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
)

// shell is App.tsx: the signed-in layout — Sidebar | BackBar over the page
// stack, NowPlayingBar under both — and the providers every page reaches
// (nav, toasts, the context menu, the library set). All of it belongs to
// the window's main thread; work beside it comes back through update.
type shell struct {
	b      Backend
	update func(func())
	k      tokens
	art    *artwork

	nav   nav
	cache map[string]*loaded
	// frame counts the views built and asker names who is asking load for
	// what, which together tell a failed fetch's new askers from the ones
	// still showing it (load.go, aria.fm-i24e.19.1).
	frame      uint64
	asker      string
	pageStates map[string]any
	lib        librarySet
	toasts     toasts
	menu       menuState

	// rig is the rig log's probe, nil unless $ARIA_RIG_LOG is set (rig.go).
	rig *rigProbe

	// gutters are the scrollers gutterWhileOverflowing keeps (chrome.go).
	gutters map[string]*overflowScroll

	// now is the clock of the frame being built, which the handlers that
	// run inside it anchor to.
	now time.Time
	// navTransitioning is lib/nav's transitioning, which App.tsx passes to
	// PageStack as `animating`: true while a push or pop is in flight. The
	// 0.8.x app read it to drop the cards' scrollbars while they
	// translated, which MyGo's scrollers have no switch for
	// (aria.fm-epux.9), so it is the one place that knows a slide is
	// running and nothing drawn reads it. The test harness waits on it.
	navTransitioning bool
	st               nowPlaying
	acct             account
	songs            likedSongs
	tab              string
	// conn is the link to aria.fm's service and the two connectivity axes,
	// which the stages, ConnectionBanner and the bar's transport read
	// (reach.go, aria.fm-epux.8).
	conn conn

	// sidebarMode is App.tsx's: "auto" (a rail below md, expanded above,
	// the default) until the user picks "rail" or "expanded", which then
	// holds at every width — so the rail's expand button expands even a
	// narrow window (aria.fm-b0a4). Kept in ui.json (uiprefs.go), where
	// the 0.8.x app kept it in localStorage (aria.fm-epux.12).
	sidebarMode string
	navOpen     bool
	moreOpen    bool
	queueOpen   bool
	lyricsOpen  bool
	// pendingPlayURI is the row a play was asked for and hasn't started,
	// which shows a spinner; pendingPlay is what clears it (bar.go).
	pendingPlayURI string
	pendingPlay    pendingPlay
	// playTog is the play/pause toggle's in-flight guard (playtoggle.go).
	playTog playToggle
	// wheelMS and wheelAt are the seek a wheel over the seek line will
	// send, and when (wheelSeek); wheelAt is zero with none pending.
	wheelMS int
	wheelAt time.Time
	// lightsOn and lightsLeft are this frame's traffic lights (readLights).
	lightsOn   bool
	lightsLeft float32
	// stripOn is this frame's titleStrip: the back bar runs across the top
	// and the rail's band needs no inset.
	stripOn bool
	// uiPrefs is ui.json, the sidebar and zoom choices (uiprefs.go); nil
	// keeps them for this run only.
	uiPrefs *uiPrefs
	// relaunch restarts the app (MyGo's App.Relaunch), lib/shellRestart's
	// restartShell; nil where there is no shell to ask (canRestart false).
	relaunch func()
	// wasSignedIn is the account as the last frame found it, and epoch
	// counts the sessions ended (session.go): what was asked of the backend
	// for one must not land in the next.
	wasSignedIn bool
	epoch       int
	// profileAsked and avatarWarmed are warmAccount's: the profile was
	// asked for this sign-in, and its avatar after it landed.
	profileAsked, avatarWarmed bool
	// queued is how many tracks the listener queued by hand (queue:state's
	// Queued), the queue button's badge.
	queued int
	// radioOn and radioSeed are lib/radioState: radio:started and
	// radio:stopped.
	radioOn   bool
	radioSeed string

	paletteOpen     bool
	preferencesOpen bool
	confirmSignOut  bool
	// newPlaylistOpen asks playlistOps' dialog to create a playlist holding
	// newPlaylistURIs; creditsFor asks the credits modal for a track.
	newPlaylistOpen bool
	newPlaylistURIs []string
	creditsFor      *types.Track
	// pendingClipboard is written to the clipboard at the next frame: menu
	// actions run without the frame's context.
	pendingClipboard string
	// spacePressed is Space this frame, claimed on the root (view), and
	// space what tells a press from a held key's repeats (shortcuts.go).
	spacePressed bool
	space        spaceLatch
	// barNow is the bar's height this frame, 80 down to 40 as it collapses
	// (nowPlayingBar), which the nav drawer stops at.
	barNow float32
	// seekBox and volumeBox are the bar's two sliders, which the keymap
	// asks about the focus (arrow, shortcuts.go).
	seekBox, volumeBox ui.Handle
	// windowBlurred is whether the window has lost the keyboard focus, as
	// its OnBlur and OnFocus say (watchWindowFocus): what moves only to be
	// looked at stops for it (shader.go).
	windowBlurred bool
	// uiTheme is MyGo's theme as the app sets it each frame (focusTheme).
	uiTheme ui.Theme
}

func (s *shell) queueCount() int   { return s.queued }
func (s *shell) radioActive() bool { return s.radioOn }

// formatQueueCount is lib/queueCount's: past 99 it stops counting.
func formatQueueCount(n int) string {
	if n > 99 {
		return "99+"
	}
	return itoa(n)
}

func itoa(n int) string { return strconv.Itoa(n) }

func newShell(b Backend, update func(func())) *shell {
	s := &shell{
		b:          b,
		update:     update,
		k:          ariaTokens,
		art:        newArtwork(update),
		nav:        newNav(),
		cache:      map[string]*loaded{},
		pageStates: map[string]any{},
		lib:        newLibrarySet(),
		tab:        "songs",
	}
	s.st.volume = 100
	return s
}

// background runs fn beside the main thread: work that ends, as a backend
// call whose answer comes back through update does. Goroutines that live
// as long as the app (a ticker, a watcher) are started with go instead. A
// variable so the tests count what is in flight and settle waits for
// exactly that, not for a stretch of quiet (aria.fm-lbce).
var background = func(fn func()) { go fn() }

// run makes a backend call beside the main thread, so the network never
// holds a frame, and logs its failure.
func (s *shell) run(name string, fn func() error) {
	background(func() {
		if err := fn(); err != nil {
			logQuiet(name, err)
		}
	})
}

// do is run with a toast for the failure, prefixed as formatError does.
func (s *shell) do(name, failMsg string, fn func() error) {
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

func (s *shell) view(c *ui.Context) {
	k := &s.k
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
	s.stepThemeFade(c)
	themeForeground = s.k.foreground
	if s.pendingClipboard != "" {
		c.WriteClipboard(s.pendingClipboard)
		s.pendingClipboard = ""
	}
	s.warmAccount()
	s.evictPendingPlay(c)
	// The bar's clock moves only while something plays; paused, the window
	// asks for no frames at all. The seek line glides from its own Draw,
	// which paints without building the view, so the only thing a frame is
	// needed for here is the timestamp beside it — once a second, which is
	// the finest anything legible there changes (aria.fm-yvdb).
	s.syncGlide(c.Now())
	if s.st.clk.running && !s.st.dragging {
		c.After(s.st.clk.untilTick(c.Now(), float64(s.st.durationMs())))
	}
	root := s.body(ui.Column(c).Fill().Background(k.background))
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
	s.spacePressed = s.acct.signedIn && (bare(root, ui.KeySpace) || bare(c, ui.KeySpace))
	s.globalShortcuts(c)
	s.focusTheme(c)
	s.readLights(c)
	root.Children(func() {
		// Signed out, or with no credential for the service, the stage
		// takes the whole window with no chrome (stages.go). Toasts live
		// above App, so they survive.
		if s.stage(c, w) {
			// Zoom works before sign-in, so its chords and its readout do
			// too: App.tsx binds them outside the signed-in keymap and
			// renders ZoomHud on both stages, over the toasts.
			s.drawToasts(c)
			s.zoomHud(c, w)
			return
		}
		// On macOS with the rail, the back bar is one title strip across
		// the top, clear of the traffic lights (darwin.go).
		on := s.titleStrip(w)
		s.stripOn = on
		if on {
			s.backBar(c, w, !s.lyricsOpen)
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
		ui.Row(c.Key("content-row")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			if w >= bpXS {
				s.sidebar(c, s.sidebarCollapsed(w), false)
			}
			ui.Column(c.Key("content")).Grow(1).MinWidth(0).Children(func() {
				s.connectionBanner(c, w)
				if !s.lyricsOpen {
					if !on {
						s.backBar(c, w, true)
					}
					s.pageStack(c, w)
				} else if fn := pages["lyrics"]; fn != nil {
					fn(s, c, route{kind: "lyrics"}, w)
				}
			})
		})
		s.nowPlayingBar(c, w)
		// The queue is fixed h-full z-20: the window's full height, over
		// the bar, under the dialogs, menus and toasts (aria.fm-epux.11).
		if fn := panels["queue"]; fn != nil {
			fn(s, c, w)
		}
		// The off-canvas nav is z-50 over the queue's z-20, so it is drawn
		// after it (aria.fm-i24e.19.47).
		s.navDrawer(c, w)
		// Toast.tsx's stack is z-50: over the dialogs, and under the palette
		// (z-60), the sign-out confirm and the zoom readout (z-70) and the
		// context menu (z-60), which dim it or cover it
		// (aria.fm-i24e.19.50).
		for _, over := range []bool{false, true} {
			for _, name := range overlayOrder {
				if fn := overlays[name]; fn != nil && overToasts[name] == over {
					fn(s, c, w)
				}
			}
			if !over {
				s.drawToasts(c)
			}
		}
		s.drawMenu(c)
	})
}

// overToasts names the overlays drawn after the toasts.
var overToasts = map[string]bool{"palette": true, "sign-out": true, "zoom-hud": true}

// panels are side panels beside the page (the queue); overlays are the
// dialogs and stages drawn over everything (preferences, credits, sign-out,
// what's new), in overlayOrder. Their files register them in init.
var (
	panels       = map[string]func(s *shell, c *ui.Context, w float32){}
	overlays     = map[string]func(s *shell, c *ui.Context, w float32){}
	overlayOrder []string
)

func registerPanel(name string, fn func(s *shell, c *ui.Context, w float32)) { panels[name] = fn }

func registerOverlay(name string, fn func(s *shell, c *ui.Context, w float32)) {
	overlays[name] = fn
	overlayOrder = append(overlayOrder, name)
}

// pageStack is PageStack.tsx with App.tsx's base under it: the detail
// routes stacked above the persisted Library/Search base, which stays
// built so its scroll and its loaded data survive a detail page. A push
// cross-fades the new card in with a short nudge from the right and fades
// the base out; a pop reverses it. Both ride one clock, so the opacities
// always sum to one (aria.fm-epux.9).
func (s *shell) pageStack(c *ui.Context, w float32) {
	details := s.nav.details()
	covered := len(details) > 0
	m := featureState(s, "stack", func() *stackMotion { return &stackMotion{} })
	s.navTransitioning = false
	ui.Box(c.Key("page-stack")).Grow(1).MinHeight(0).Clip().Children(func() {
		// The base fades only; only the cards move (App.tsx). Once it has
		// finished fading out it is hidden rather than merely transparent,
		// which is what the 0.8.x app's cover did for the pointer and for
		// assistive technology both, and it keeps its state either way.
		blocked := s.blockedState()
		base := s.card(c, "base")
		base.Opacity(base.AnimateTo("fade", at(covered, 0, 1), pageFade))
		settled := base.Settled("fade")
		s.navTransitioning = s.navTransitioning || !settled
		base.Disabled(covered || blocked != "").Hidden(covered && settled).
			Children(func() { s.page(c, s.nav.stack[0], w) })

		// The hero photo behind the detail pages, painted once for the
		// whole stack rather than per page (aria.fm-epux.3, hero.go), and
		// over the base, as HeroBackdropLayer sits over <main>. It takes
		// the page stack's own clock — the 0.8.x app passed it the same
		// `transition` and `visible` the cards rode — so a push does not
		// cut an opaque backdrop in over the base halfway through its
		// fade. The route it draws is held while it leaves, as
		// PageStack's backdropKey is, or it would lose its photo on the
		// way out.
		if covered {
			m.backdrop = s.nav.current()
		}
		if m.backdrop.kind != "" {
			hero := ui.Box(c).Key("hero-layer").Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough()
			hero.Opacity(hero.AnimateTo("fade", at(covered, 1, 0), pageFade))
			gone := !covered && hero.Settled("fade")
			hero.Hidden(gone).Children(func() { s.heroBackdrop(c, m.backdrop) })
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

		// The front card is the topmost one: it is interactive, opaque and
		// at rest. Everything under it has faded out.
		for i, r := range details {
			front := i == len(details)-1
			card := s.card(c, r.slot())
			if !reduceMotion(c) {
				card.Transition(pageTransition)
			}
			card.Opacity(card.AnimateTo("fade", at(front, 1, 0), pageFade))
			settled := card.Settled("fade") && !card.Transitioning()
			s.navTransitioning = s.navTransitioning || !settled
			card.Disabled(!front).Hidden(!front && settled)
			// A card that has faded out under another is hidden, and its
			// page isn't built: a long page one down the stack cost every
			// frame of the one in front (aria.fm-i24e.19.9). What it keeps
			// is in its pageState, its scroll with it, so it comes back as
			// it was left.
			if front || !settled {
				card.Children(func() { s.page(c, r, w) })
			}
		}

		// A terminal account state covers the page stack rather than
		// hiding it, so the library underneath keeps its scroll
		// (aria.fm-qdud). It is a sibling drawn last, as App.tsx gives it
		// z-30 against the card group's z-1: it covers the detail pages
		// too, and a child of the base would fade out with it.
		if blocked != "" {
			s.accountBlocked(c, blocked)
		}
	})
}

// stackMotion is what the page stack keeps between frames: the route the
// hero layer draws, held while that layer fades out, as PageStack holds
// its backdropKey for the card it is losing.
type stackMotion struct{ backdrop route }

// card is one layer of the page stack: the whole content area, clipped,
// drawing nothing of its own — the window's background is the background.
func (s *shell) card(c *ui.Context, key string) ui.Element {
	return ui.Column(c).Key(key).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip()
}

// page draws a route, or says that nothing draws it yet.
func (s *shell) page(c *ui.Context, r route, w float32) {
	if fn := pages[r.kind]; fn != nil {
		// The page's slot asks for its loads, so a page opened anew fetches
		// again what failed for an earlier one (load.go).
		defer s.asking(r.slot())()
		fn(s, c, r, w)
		return
	}
	s.detailPlaceholder(c, r)
}

// detailPlaceholder is App.tsx's DetailPlaceholder: a route no page draws.
func (s *shell) detailPlaceholder(c *ui.Context, r route) {
	k := &s.k
	ui.Column(c).Padding(24, 24+scrollGutter, 24, 24).Children(func() {
		ui.Column(c).Margin(0, 0, 24, 0).Children(func() {
			text10.on(ui.Text(c, strings.ToUpper(r.kind))).LetterSpacing(0.1 * text10.px).TextColor(withAlpha(k.mutedForeground, 0.6))
			text2XL.on(ui.Text(c, "Coming soon")).FontWeight(300).Margin(4, 0, 0, 0)
			textXS.on(ui.Text(c, "id: "+r.id).Font(fontMono)).TextColor(withAlpha(k.mutedForeground, 0.8)).Margin(4, 0, 0, 0)
		})
		textSM.on(ui.Text(c, "This "+r.kind+" page lands in a follow-up. Press Esc or Alt+← to go back.")).TextColor(k.mutedForeground)
	})
}

// globalShortcuts is lib/useGlobalShortcuts.ts's keys that need no page,
// ported whole in shortcuts.go beside the table they come from
// (aria.fm-epux.4).
func (s *shell) globalShortcuts(c *ui.Context) { s.keymap(c) }

// navArtist and the rest are the one place the menus and links navigate
// from, as the 0.8.x app's callbacks were.
func (s *shell) navArtist(id string)   { s.navigate(route{kind: "artist", id: id}) }
func (s *shell) navAlbum(id string)    { s.navigate(route{kind: "album", id: id}) }
func (s *shell) navPlaylist(id string) { s.navigate(route{kind: "playlist", id: id}) }
func (s *shell) navRadio(seed string)  { s.navigate(route{kind: "station", id: seed}) }
func (s *shell) navigate(r route) {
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
//     (chrome.go).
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
func (s *shell) focusTheme(c *ui.Context) {
	k := &s.k
	t := &s.uiTheme
	*t = *ui.DarkTheme()
	t.FontSize = c.Theme().FontSize
	t.Font, t.Text, t.Background = fontSans, k.foreground, k.background
	t.Focus = withAlpha(k.ring, 0.6)
	t.Inverse, t.InverseText = k.foreground, k.background
	t.Scrollbar = k.border
	t.TextMuted = withAlpha(k.mutedForeground, 0.6)
	t.Accent, t.Border = k.foreground, k.border
	c.SetTheme(t)
}

// sidebarCollapsed is App.tsx's: derived, so a resize moves an "auto"
// sidebar without touching the preference.
func (s *shell) sidebarCollapsed(w float32) bool {
	return s.sidebarMode == "rail" || (s.sidebarMode != "expanded" && w < bpMD)
}

// navDrawer is App.tsx's off-canvas nav below xs: the full sidebar over the
// content row — not the bar, which stays live under it — at the row's full
// height, so its footer sits at the bottom, behind a scrim that closes it.
// Past xs the open state drops, or the drawer springs back on the next
// narrowing.
//
// It is `absolute inset-0 z-50` in the content row, and the queue panel is
// z-20, so where the two overlap the drawer and its scrim are on top. MyGo
// stacks by drawing order alone, and the queue has to be drawn after the
// bar it covers, so the drawer is drawn after both, at the window's root,
// and stops where the bar starts this frame (barNow) instead of being a
// child of the row. Nothing is above the row below xs: the title strip
// needs xs.
func (s *shell) navDrawer(c *ui.Context, w float32) {
	if w >= bpXS {
		s.navOpen = false
	}
	if !s.navOpen {
		return
	}
	k := &s.k
	ui.Row(c).Key("nav-drawer").Absolute().Top(0).Left(0).Right(0).Bottom(s.barNow).AlignItems(ui.Stretch).Children(func() {
		scrim := ui.ButtonBase(c.Key("scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Background(withAlpha(k.scrim, 0.6)).Label("Close navigation")
		if scrim.Clicked() {
			s.navOpen = false
		}
		// Absolute too, so it stacks over the scrim; stretched by its own
		// top and bottom.
		ui.Row(c).Key("drawer").Absolute().Top(0).Left(0).Bottom(0).AlignItems(ui.Stretch).
			Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Children(func() {
			s.sidebar(c, false, true)
		})
	})
}

// refreshCache re-reads the sidebar's cache readout (App.tsx's
// refreshCache), beside the main thread.
func (s *shell) refreshCache() {
	b := s.b
	background(func() {
		cs := b.GetCacheStats()
		s.update(func() { s.acct.setCache(cs) })
	})
}
