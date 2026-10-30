package main

import (
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// Tailwind's breakpoints as the frontend uses them, against the window's
// width: xs is aria.fm's own (32.5rem, aria.fm-b0a4).
const (
	bpXS = 520
	bpSM = 640
	bpMD = 768
	bpLG = 1024
)

// Tailwind sizes the ported classes name, in DIPs.
const (
	text10   = 10
	textXS   = 12
	textSM   = 14
	textBase = 16
	textLG   = 18
	textXL   = 20
	text2XL  = 24
	text3XL  = 30
	text4XL  = 36
	text5XL  = 48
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

	nav        nav
	cache      map[string]*loaded
	pageStates map[string]any
	lib        librarySet
	toasts     toasts
	menu       menuState

	st    nowPlaying
	acct  account
	songs likedSongs
	tab   string
	// conn is the link to aria.fm's service and the two connectivity axes,
	// which the stages, ConnectionBanner and the bar's transport read
	// (reach.go, aria.fm-epux.8).
	conn conn

	// sidebarRail is the user's collapse preference; under md the sidebar
	// is a rail regardless.
	sidebarRail bool
	navOpen     bool
	moreOpen    bool
	queueOpen   bool
	lyricsOpen  bool
	// pendingPlayURI is the row a play was asked for and hasn't started,
	// which shows a spinner.
	pendingPlayURI string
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

// run makes a backend call beside the main thread, so the network never
// holds a frame, and logs its failure.
func (s *shell) run(name string, fn func() error) {
	go func() {
		if err := fn(); err != nil {
			log.Printf("native: %s: %v", name, err)
		}
	}()
}

// do is run with a toast for the failure, prefixed as formatError does.
func (s *shell) do(name, failMsg string, fn func() error) {
	go func() {
		if err := fn(); err != nil {
			log.Printf("native: %s: %v", name, err)
			s.update(func() { s.toast(formatError(err, failMsg), toastError, "") })
		}
	}()
}

func (s *shell) view(c *ui.Context) {
	k := &s.k
	w, _ := c.Size()
	s.globalShortcuts(c)
	if s.pendingClipboard != "" {
		c.WriteClipboard(s.pendingClipboard)
		s.pendingClipboard = ""
	}
	// The bar's clock moves only while something plays; paused, the window
	// asks for no frames at all.
	if s.st.playing && !s.st.dragging {
		c.After(250 * time.Millisecond)
	}
	ui.Column(c).Fill().Background(k.background).TextColor(k.foreground).Font(fontSans).Children(func() {
		// Signed out, or with no credential for the service, the stage
		// takes the whole window with no chrome (stages.go). Toasts live
		// above App, so they survive.
		if s.stage(c, w) {
			s.drawToasts(c)
			return
		}
		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			if w >= bpXS {
				s.sidebar(c, s.sidebarRail || w < bpMD, false)
			}
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				s.connectionBanner(c, w)
				if !s.lyricsOpen {
					s.backBar(c, w)
					s.pageStack(c, w)
				} else if fn := pages["lyrics"]; fn != nil {
					fn(s, c, route{kind: "lyrics"}, w)
				}
			})
			if fn := panels["queue"]; fn != nil {
				fn(s, c, w)
			}
		})
		s.nowPlayingBar(c, w)
		// Below xs the sidebar opens over everything from the BackBar's
		// hamburger, behind a scrim that closes it.
		if s.navOpen && w < bpXS {
			scrim := ui.ButtonBase(c.Key("scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Background(withAlpha(k.scrim, 0.6)).Label("Close navigation")
			if scrim.Clicked() {
				s.navOpen = false
			}
			ui.Box(c).Absolute().Top(0).Left(0).Bottom(0).Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Children(func() {
				s.sidebar(c, false, true)
			})
		}
		for _, name := range overlayOrder {
			if fn := overlays[name]; fn != nil {
				fn(s, c, w)
			}
		}
		s.drawMenu(c)
		s.drawToasts(c)
	})
}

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

// pageStack draws the current route: the primary under it stays built, as
// the frontend keeps it mounted, so its scroll and state survive a detail
// page. The motion between them is PageStack's (aria.fm-epux.9).
func (s *shell) pageStack(c *ui.Context, w float32) {
	r := s.nav.current()
	ui.Box(c).Grow(1).MinHeight(0).Clip().Children(func() {
		// The hero photo behind the detail pages, painted once for the whole
		// stack rather than per page (aria.fm-epux.3, hero.go).
		s.heroBackdrop(c, r)
		fn := pages[r.kind]
		if fn == nil {
			s.detailPlaceholder(c, r)
			return
		}
		ui.Column(c).Key(r.key()).Absolute().Top(0).Left(0).Right(0).Bottom(0).Children(func() { fn(s, c, r, w) })
		// A terminal account state covers the primary rather than hiding
		// it, so the library underneath keeps its scroll (aria.fm-qdud);
		// a detail page slides over the prompt in turn.
		if blocked := s.blockedState(); blocked != "" && r.primary() {
			s.accountBlocked(c, blocked)
		}
	})
}

// detailPlaceholder is App.tsx's DetailPlaceholder: a route no page draws.
func (s *shell) detailPlaceholder(c *ui.Context, r route) {
	k := &s.k
	ui.Column(c).PaddingX(24).PaddingY(24).Children(func() {
		ui.Column(c).Margin(0, 0, 24, 0).Children(func() {
			ui.Text(c, strings.ToUpper(r.kind)).FontSize(text10).LetterSpacing(1.5).TextColor(withAlpha(k.mutedForeground, 0.6))
			ui.Text(c, "Coming soon").FontSize(text2XL).FontWeight(300).Margin(4, 0, 0, 0)
			ui.Text(c, r.id).Font(fontMono).FontSize(textXS).TextColor(withAlpha(k.mutedForeground, 0.8)).Margin(4, 0, 0, 0)
		})
		ui.Text(c, "This view isn't implemented yet.").FontSize(textSM).TextColor(k.mutedForeground)
	})
}

// globalShortcuts is lib/useGlobalShortcuts.ts's keys that need no page.
func (s *shell) globalShortcuts(c *ui.Context) {
	if c.Shortcut(0, ui.KeySpace) {
		s.togglePlay()
	}
	// Escape pops the nav stack only when no overlay is consuming it
	// (aria.fm-df1h), so one press never closes two things.
	if c.Shortcut(0, ui.KeyEscape) && s.nav.canBack() && !s.menu.open && !s.preferencesOpen {
		s.nav.back()
	}
}

// navArtist and the rest are the callbacks the frontend's menus and links
// take, as one place to navigate from.
func (s *shell) navArtist(id string)   { s.navigate(route{kind: "artist", id: id}) }
func (s *shell) navAlbum(id string)    { s.navigate(route{kind: "album", id: id}) }
func (s *shell) navPlaylist(id string) { s.navigate(route{kind: "playlist", id: id}) }
func (s *shell) navRadio(seed string)  { s.navigate(route{kind: "station", id: seed}) }
func (s *shell) navigate(r route) {
	s.lyricsOpen = false
	s.nav.navigate(r)
}
