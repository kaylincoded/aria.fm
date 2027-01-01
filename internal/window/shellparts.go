package window

import (
	"time"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
	"github.com/egoist/mygo/ui"
)

// The parts of shell, one per owner (aria.fm-supe.3). shell embeds each, so
// s.st and the rest read as they did; the declaration says who writes what.

// shellServices is what the shell works through: made once by newShell and
// main, and not reassigned after the first frame, so a goroutine may read it.
// What it points at keeps its own rules (artwork locks its cache; the backend
// is safe from any goroutine).
type shellServices struct {
	b      Backend
	update func(func())
	art    *artwork
	// rev is the revision of the Shell's state, bumped by every write
	// through update or act and read by every binding that shows the
	// state (reactive.go, aria.fm-gt8g).
	rev *ui.Signal[uint64]
	// layerOpens counts the overlays' openings, which the shell's own
	// layers open again over (layers.go, aria.fm-gt8g.18).
	layerOpens *ui.Signal[layerOpens]
	// post runs a function on the window's main thread as a handler runs
	// (the window's Context.Post), set when the root is made.
	post func(func())
	// rig is the rig log's probe, nil unless $ARIA_RIG_LOG is set (rig.go).
	rig *rigProbe
	// uiPrefs is ui.json, the sidebar and zoom choices (uiprefs.go); nil
	// keeps them for this run only.
	uiPrefs *uiPrefs
	// libLast is library.json, what the Library last had (library_last.go);
	// nil as uiPrefs is.
	libLast *libraryLast
	// relaunch restarts the app (MyGo's App.Relaunch), lib/shellRestart's
	// restartShell; nil where there is no shell to ask (canRestart false).
	relaunch func()
}

// sessionView is the account and the link to aria.fm's service as the
// window knows them, from the backend's session and reach events.
type sessionView struct {
	acct account
	// conn is the link to aria.fm's service and the two connectivity axes,
	// which the stages, ConnectionBanner and the bar's transport read
	// (reach.go, aria.fm-epux.8).
	conn conn
	// wasSignedIn is the account as the last frame found it, and epoch
	// counts the sessions ended (session.go): what was asked of the backend
	// for one must not land in the next.
	wasSignedIn bool
	epoch       int
	// profileAsked and avatarWarmed are warmAccount's: the profile was
	// asked for this sign-in, and its avatar after it landed.
	profileAsked, avatarWarmed bool
}

// playingView is what is playing and what the listener asked to play, from
// playback, queue and radio events and the transport's own in-flight
// guards.
type playingView struct {
	st nowPlaying
	// queued is how many tracks the listener queued by hand (queue:state's
	// Queued), the queue button's badge.
	queued int
	// radioOn and radioSeed are lib/radioState: radio:started and
	// radio:stopped.
	radioOn   bool
	radioSeed string
	// autoplayOn is whether what plays was picked to follow a list that
	// ran out, and autoplayName what those picks are based on, "" while it
	// is not known: autoplay:started and autoplay:stopped (aria.fm-0hrx.20).
	autoplayOn   bool
	autoplayName string
	// pendingPlayURI is the row a play was asked for and hasn't started,
	// which shows a spinner; pendingPlay is what clears it (component_bar.go).
	pendingPlayURI string
	pendingPlay    pendingPlay
	// loadSeen is the load revealLoad last armed its timer for, and
	// loadRevealAt when that load shows (aria.fm-a3xu).
	loadSeen     string
	loadRevealAt time.Time
	// readTries is how many times each read retryReads looks after has been
	// made again, and retrying the ones it is waiting to make again.
	readTries map[string]int
	retrying  map[string]bool
	// pressSeen is the press count revealLoad last saw, and pressAt when,
	// by the window's clock.
	pressSeen int
	pressAt   time.Time
	// askedTrack is the song a list row's play was last pressed for. The
	// player can refuse it before any playback state or queue names it, and
	// the toast still names it (aria.fm-aziy).
	askedTrack *types.Track
	// windowOpening is set when a window is made and cleared by its first
	// frame, which sets spaceFrom, when Space starts to answer (spaceKey).
	windowOpening bool
	spaceFrom     time.Time
	// playTog is the play/pause toggle's in-flight guard (component_playtoggle.go).
	playTog playToggle
	// timeLeft is the bar's readout counting down to the end where it
	// would show the duration, for as long as the window is open
	// (positionReadout, aria.fm-0hrx.18).
	timeLeft bool
	// wheelMS and wheelAt are the seek a wheel over the seek line will
	// send, and when (wheelSeek); wheelAt is zero with none pending.
	wheelMS int
	wheelAt time.Time
}

// contentView is the pages: where navigation is, what each page loaded and
// keeps between frames, and the lists and toasts drawn over them.
type contentView struct {
	nav nav
	// navTransitioning is lib/nav's transitioning, which App.tsx passes to
	// PageStack as `animating`: true while a push or pop is in flight. The
	// 0.8.x app read it to drop the cards' scrollbars while they
	// translated, which MyGo's scrollers have no switch for
	// (aria.fm-epux.9), so it is the one place that knows a slide is
	// running and nothing drawn reads it. The test harness waits on it.
	navTransitioning bool
	cache            map[string]*loaded
	pageStates       map[string]any
	lib              librarySet
	songs            likedSongs
	tab              string
	toasts           toasts
	menu             menuState
	// statsView is the period and the order the Stats pages show
	// (page_stats.go).
	statsView statsView
	// recorded counts the plays written to the history since the window
	// opened: a page that shows the history reads it again when this moves
	// (aria.fm-wl67.26).
	recorded int
	// importing is that a history is being read in from files, whichever
	// of the places that offer it was used (aria.fm-wl67.5).
	importing bool
	// dates is the calendar that chooses dates (component_datepicker.go).
	dates datePicker
	// focus is the album row the next album page centers once
	// (hintFocusTrack, page_album.go).
	focus focusTrack
}

// chromeView is the window around the pages: the theme, the sidebar, and
// which panels, dialogs and drawers are open.
type chromeView struct {
	k theme.Tokens
	// uiTheme is MyGo's theme as the app last set it (focusTheme).
	uiTheme ui.Theme
	// sidebarMode is App.tsx's: "auto" (a rail below md, expanded above,
	// the default) until the user picks "rail" or "expanded", which then
	// holds at every width — so the rail's expand button expands even a
	// narrow window (aria.fm-b0a4). Kept in ui.json (uiprefs.go), where
	// the 0.8.x app kept it in localStorage (aria.fm-epux.12).
	sidebarMode string
	// sidebarWide is the labeled sidebar's width as the listener left it,
	// 0 for the width it came with (sidebar.go, aria.fm-0hrx.11). It is
	// kept in ui.json with the mode.
	sidebarWide float32
	// sidebarPressed is whether the sidebar's edge is held, sidebarPressX
	// the pointer's x in the window when it was pressed, sidebarGrab how
	// far right of the pointer the edge stood then, and sidebarPulling
	// whether the press has moved far enough to be a drag.
	sidebarPressed bool
	sidebarPressX  float32
	sidebarGrab    float32
	sidebarPulling bool
	navOpen        bool
	moreOpen       bool
	queueOpen      bool
	// The queue's neighbors in its place (panels.go): showPanel keeps one
	// of the three open at most.
	devicesOpen    bool
	nowPlayingOpen bool
	lyricsOpen     bool
	// artistOwnOpen: the narrow artist header's Your listening is open,
	// which every artist and the next launch find as it was left
	// (aria.fm-0hrx.30).
	artistOwnOpen bool
	// lyricsFrom is the side panel that was open when lyrics opened, which
	// closing them with their X or Escape opens again (aria.fm-0hrx.28).
	lyricsFrom      string
	paletteOpen     bool
	preferencesOpen bool
	confirmSignOut  bool
	// openNowOnPlay: the Now playing panel opens when a play asked for
	// here starts (panel_nowplaying.go, aria.fm-0hrx.7). A preference of
	// the window's, kept in ui.json.
	openNowOnPlay bool
	// newPlaylistOpen asks playlistOps' dialog to create a playlist holding
	// newPlaylistURIs; creditsFor asks the credits modal for a track.
	newPlaylistOpen bool
	newPlaylistURIs []string
	creditsFor      *types.Track
	// pendingClipboard is written to the clipboard at the next frame: menu
	// actions run without the frame's context.
	pendingClipboard string
	// clip is the system clipboard, for the Client ID setup to read; nil,
	// there is none.
	clip clipboardSource
	// reportLogPath and reportDraftPath are aria.log and the bug report's
	// draft file (overlay_report.go); empty, there is no log to attach and
	// no draft is kept.
	reportLogPath, reportDraftPath string
	// captureWindow takes a PNG of the window as it is, for the report's
	// screenshot; nil, there is none to offer. It blocks, so it is called
	// beside the main thread.
	captureWindow func() ([]byte, error)
	// windowBlurred is whether the window has lost the keyboard focus, as
	// its OnBlur and OnFocus say (watchWindowFocus): what moves only to be
	// looked at stops for it (shader.go).
	windowBlurred bool
}

// frameView is what the frame being built measured or read, which the
// handlers that run inside it use; each frame sets it again.
type frameView struct {
	// inTouch guards touch against the writes housekeep makes.
	inTouch bool
	// winW is the window's width, which the root keeps from c.Size and
	// which bindings read through the revision (aria.fm-gt8g).
	winW float32
	// winH is its height, kept the same way.
	winH float32
	// anchors are what a page's scroll is held by across a change of
	// width (scrollanchor.go, aria.fm-gt8g.2).
	anchors anchors
	// now is the clock of the frame being built, which the handlers that
	// run inside it anchor to.
	now time.Time
	// asker names who is asking load for what (load.go,
	// aria.fm-i24e.19.1).
	asker string
	// presented counts the frames the window has presented (ui.AfterFrame,
	// shell.go): what tells a failed load's holder that let go in an
	// earlier frame, gone, from one running again in this one (load.go).
	presented uint64
	// lightsOn and lightsLeft are this frame's traffic lights (readLights).
	lightsOn   bool
	lightsLeft float32
	// stripOn is this frame's titleStrip: the back bar runs across the top
	// and the rail's band needs no inset.
	stripOn bool
	// barNow is the bar's height this frame, 80 down to 40 as it collapses
	// (nowPlayingBar), which the nav drawer stops at.
	barNow float32
	// spacePressed is Space this frame, claimed on the root (view), and
	// space what tells a press from a held key's repeats (shortcuts.go).
	spacePressed bool
	space        spaceLatch
	// seekBox and volumeBox are the bar's two sliders, which the keymap
	// asks about the focus (arrow, shortcuts.go), kept with .Ref.
	seekBox, volumeBox ui.Element
}
