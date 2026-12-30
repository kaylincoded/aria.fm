package window

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// nowPlaying is what the bar shows. It belongs to the window's main thread;
// playback events reach it through Window.Update.
type nowPlaying struct {
	// lastPlayerEvent is when librespot last said it paused or played,
	// which opens playerAuthority's window.
	lastPlayerEvent time.Time
	// loading is the song the player said it is loading and has not yet
	// played or given up on, since loadingAt; the bar shows it loading,
	// its clock held, whatever the polls say (aria.fm-a3xu).
	loading   string
	loadingAt time.Time
	// loadingFrom is where in the song the load starts, from the player's
	// word: where a song first seen during its load is shown to be.
	loadingFrom int
	// loadShown is whether the bar shows the load yet: one the player
	// settles within loadShowAfter never shows (revealLoad).
	loadShown bool
	// keyHeld is the player's word that the service is holding back audio keys
	// (the player's back-off after a refusal): a load waits seconds, at
	// least 3 (aria.fm-dpa4.8).
	keyHeld bool
	// presses counts the presses on Next and Previous the skip intent took;
	// a load's wait is the listener's own until they stop (revealLoad,
	// aria.fm-dpa4.8).
	presses int
	// waitShown is whether the bar explains a load's wait: at once while
	// keys are held, or once a load has run waitShowAfter (revealLoad).
	waitShown bool
	track     *types.Track
	playing   bool
	shuffle   bool
	repeat    string // "off" | "context" | "track"
	// shuffleChosen and repeatChosen are when the listener last set each,
	// which opens modeAuthority's window over the polls.
	shuffleChosen, repeatChosen time.Time
	liked                       bool
	volume                      float64
	// volumeTouched is when the listener last moved the volume slider, by
	// the wall clock the events arrive on (NowPlayingBar's
	// volumeInteractRef).
	volumeTouched time.Time
	// audible is the last volume above nothing that the listener settled
	// on, which the speaker's button unmutes to (aria.fm-0hrx.13).
	audible float64
	// clk is the playback clock the seek line is read from, which the poll
	// reconciles rather than overwrites (motion.go, aria.fm-yvdb).
	clk      clock
	seeking  float64 // ms the seek slider holds while dragged
	dragging bool
	// keyScrub is a hold that the arrows on the focused seek line began
	// rather than the pointer (seekLine).
	keyScrub bool
}

func (s *nowPlaying) durationMs() int {
	if s.track == nil {
		return 0
	}
	return s.track.DurationMs
}

// positionMs is the clock read at now, clamped to the track.
func (s *nowPlaying) positionMs(now time.Time) int {
	if s.track == nil {
		return 0
	}
	return int(s.clk.read(now, float64(s.track.DurationMs)))
}

// apply takes a playback:state event.
// playerAuthority is App.tsx's PLAYER_EVENT_AUTH_WINDOW_MS: for this long
// after librespot says it paused or played, its word stands over the Web
// API's, which keeps reporting the old state for one emitLoop tick (2s)
// plus its own propagation (aria.fm-4y6).
const playerAuthority = 5 * time.Second

// modeAuthority is how long a shuffle or repeat the listener chose stands
// over polls that still report the old one: GET /me/player lags a PUT by a
// second or two, and taking its word flipped the button back, so turning
// shuffle off took about three clicks (aria.fm-1772). The same length as
// playerAuthority, for the same lag.
const modeAuthority = playerAuthority

// chooseShuffle and chooseRepeat are the listener's click: shown at once,
// and held over the polls until one agrees or modeAuthority passes.
func (s *nowPlaying) chooseShuffle(on bool, at time.Time) {
	s.shuffle, s.shuffleChosen = on, at
}

func (s *nowPlaying) chooseRepeat(r string, at time.Time) {
	s.repeat, s.repeatChosen = r, at
}

// keepChosen is what a poll leaves of a mode the listener chose: the choice
// while the poll disagrees inside the window, and the poll's word once it
// agrees or the window is over, which also ends the hold, so a change made
// on another device shows on the next poll.
func keepChosen[T comparable](local, polled T, chosen *time.Time, at time.Time) T {
	if chosen.IsZero() {
		return polled
	}
	if polled != local && at.Sub(*chosen) < modeAuthority {
		return local
	}
	*chosen = time.Time{}
	return polled
}

// loadingMax is how long a load the player never settled is believed: an
// event lost on the way leaves the bar to the polls again after it. A load
// held 20 s let the Web API's running clock into a bar with no sound
// (aria.fm-dpa4.2). While the service holds keys back the load is believed
// however long it waits: the player asks for as long as the song is
// chosen (aria.fm-dpa4.10).
const loadingMax = 75 * time.Second

// isLoading reports whether the player is loading a song at at.
func (s *nowPlaying) isLoading(at time.Time) bool {
	return s.loading != "" && (s.keyHeld || at.Sub(s.loadingAt) < loadingMax)
}

// playerLoading takes the player's word that it is loading uri from fromMs:
// not playing yet, whatever the Web API says, and the clock held.
func (s *nowPlaying) playerLoading(uri string, fromMs int, at time.Time) {
	s.loading, s.loadingAt, s.loadingFrom = uri, at, fromMs
	if s.track == nil {
		return
	}
	s.playing = false
	s.clk = s.clk.setRunning(false, at, float64(s.track.DurationMs))
}

// loadSettled ends a load the player gave up on (player:unavailable).
func (s *nowPlaying) loadSettled() { s.loading, s.loadShown, s.waitShown = "", false, false }

// playerSeeked takes the player's word that it moved within uri to ms:
// a seek, from here or another device, or Previous starting the song again.
// Its word stands over the polls for a while, as play and pause do.
func (s *nowPlaying) playerSeeked(uri string, ms int, at time.Time) {
	if s.track == nil || s.track.URI != uri || s.isLoading(at) {
		return
	}
	s.lastPlayerEvent = at
	dur := float64(s.track.DurationMs)
	if math.Abs(s.clk.read(at, dur)-float64(ms)) < snapMS {
		return // the echo of a seek made here: the bar is already there
	}
	s.clk = s.clk.seekTo(float64(ms), at, dur)
}

// playerEvent takes librespot's player:paused or player:playing: the
// player itself, at once, where a poll would take seconds to agree. Either
// settles a load.
func (s *nowPlaying) playerEvent(playing bool, at time.Time) {
	s.lastPlayerEvent = at
	s.loadSettled()
	if s.track == nil {
		return
	}
	s.playing = playing
	s.clk = s.clk.setRunning(playing, at, float64(s.track.DurationMs))
}

func (s *nowPlaying) apply(ps *types.PlaybackState, at time.Time) {
	if ps == nil || ps.Item == nil {
		*s = nowPlaying{volume: s.volume, volumeTouched: s.volumeTouched, audible: s.audible}
		return
	}
	// Inside the authority window keep the local is_playing, and when
	// paused the local position too: Spotify keeps advancing progress_ms
	// for a second or two after a pause, which would step the bar (and the
	// lyrics) on past where the music stopped.
	if s.track != nil && !s.lastPlayerEvent.IsZero() && at.Sub(s.lastPlayerEvent) < playerAuthority {
		local := *ps
		local.IsPlaying = s.playing
		if !s.playing {
			local.ProgressMs = int(s.clk.read(at, float64(s.track.DurationMs)))
		}
		ps = &local
	}
	// A different track is an identity change, not a disagreement: there
	// is no drift to walk off, only a different song.
	hard := s.track == nil || s.track.ID != ps.Item.ID
	// While the player loads, the song is not playing, and a known song's
	// clock stays where it is (aria.fm-a3xu). One first seen during the
	// load is where the load starts: the Web API has had it playing since
	// it was asked for, with no sound yet (aria.fm-dpa4.2).
	if s.loading != "" && !s.isLoading(at) {
		s.loadSettled() // never settled: the polls have the bar again
	}
	if s.isLoading(at) {
		local := *ps
		local.IsPlaying = false
		if hard {
			local.ProgressMs = s.loadingFrom
		} else {
			local.ProgressMs = int(s.clk.read(at, float64(s.track.DurationMs)))
		}
		ps = &local
	}
	if hard {
		s.liked = false
	}
	s.track = ps.Item
	s.playing = ps.IsPlaying
	s.shuffle = keepChosen(s.shuffle, ps.ShuffleState, &s.shuffleChosen, at)
	s.repeat = keepChosen(s.repeat, ps.RepeatState, &s.repeatChosen, at)
	s.clk = s.clk.reconcile(float64(ps.ProgressMs), at, ps.IsPlaying, hard, float64(ps.Item.DurationMs))
}

// account is the sidebar footer's diagnostics.
type account struct {
	signedIn bool
	session  string // the SessionLifecycle string
	version  string
	// cacheOn, cacheUsed and cacheCap are the cache readout (setCache).
	cacheOn   bool
	cacheUsed uint64
	cacheCap  uint64
}

// setCache takes a GetCacheStats answer as Sidebar.tsx reads it: the AUDIO
// part against the audio cap, `cachePart(cacheStats, "audio")?.used_bytes
// ?? cacheStats.used_bytes`. UsedBytes is the total across audio, images
// and metadata, and a total over the audio limit would read as being over
// budget whenever cover art grew (aria.fm-5eld, aria.fm-i24e.19.31). The
// line shows while the cache is enabled, whatever the cap: 0 is unlimited,
// and reads "0 B" as it did in the 0.8.x app.
func (a *account) setCache(cs types.CacheStats) {
	a.cacheOn, a.cacheUsed, a.cacheCap = cs.Enabled, cs.UsedBytes, cs.LimitBytes
	for _, p := range cs.Parts {
		if p.Name == "audio" {
			a.cacheUsed = p.UsedBytes
			break
		}
	}
}

// likedSongs is the Library page's Songs tab and the state the other tabs
// share with it: lib/savedTracksPager.ts's store (the paged Liked Songs
// list, its cursor, total and status), the library filter, and each tab's
// place, which survives a detail page as the 0.8.x app's mounted
// LibraryPage did. Its methods are in component_pager.go and page_library_tabs.go
// (aria.fm-epux.5).
type likedSongs struct {
	tracks []types.Track
	total  int
	loaded bool
	failed bool
	filter string

	// loading is the pager's "loading" status, which shows the footer
	// under a list that already has rows; inFlight guards the fetch and
	// offset is its cursor.
	loading  bool
	inFlight bool
	offset   int
	// seq counts the seedings of the store: a fetch that was out when one
	// happened lands stale, and must not advance the cursor.
	seq int
	// rev counts the changes to tracks, so the filter's pools are built
	// again only when they have to be (LibraryPage's useMemo deps).
	rev int
	// started and visible are the visible effect's (libraryShown): whether
	// the initial fetch has been made, and whether the Library has been
	// the page in front since it last came into view.
	started bool
	visible bool
	// wasConnected is the session state the connect-retry effect last saw.
	wasConnected bool
	// sweptRev is the library set's rev the unsaved sweep last ran at.
	sweptRev int
	// end is the arrival at the list's end that last asked for a page
	// (songsTab), so the end asks once and not on every frame it shows.
	end endMark

	// filterQ is the debounced, normalized query the pools run on — empty
	// is not filtering; pending is the query the pause is counting out and
	// filterAt when it ends. box is the input, kept with .Ref, which "/"
	// focuses.
	filterQ  string
	pending  string
	filterAt time.Time
	box      ui.Element
	// matches is the Songs match pool and picks the indices each grid
	// tab matched, with the pools they were built from.
	matches   []*types.Track
	picks     map[string][]int
	matchedAt matchKey
	// focusList asks the tab's list for the keyboard focus at the end of
	// the frame, as the filter's second Escape does.
	focusList bool
	// shuffling disables the header button while a shuffle play lands.
	shuffling bool

	// list, filtered and grids keep each tab's scroll across remounts
	// (TrackScroll); nil until the list that keeps it is first made, on
	// the main thread (aria.fm-gt8g).
	list     *ui.ScrollState
	filtered *ui.ScrollState
	grids    map[string]*ui.ScrollState
}

// endMark is the Liked Songs list as it stood when its end came into view:
// the rows it had and the pager's cursor. at is false with the end out of
// view.
type endMark struct {
	rows, offset int
	at           bool
}

// matchKey is what the match pools were built from: rebuilding is worth it
// only when one of these moved.
type matchKey struct {
	q         string
	rev       int
	all       int
	lib       int
	built     bool
	albums    int
	artists   int
	playlists int
	shows     int
	episodes  int
}
