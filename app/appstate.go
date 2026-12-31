package app

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"aria.fm/internal/radio"
	"aria.fm/internal/soloist"
	"aria.fm/pkg/types"
)

// The parts of App's state, one per area (aria.fm-supe.3). App embeds each,
// so a.lastState and the rest read as they did.

// accountState is what App caches about the signed-in account.
type accountState struct {
	// Cached Spotify user ID, for the Liked Songs context URI
	// (spotify:user:<id>:collection). Lazy-fetched on first use.
	spotifyUserID string
	// Cached country code from /v1/me, required by
	// /v1/artists/{id}/top-tracks. Filled by the same fetch.
	spotifyUserCountry string
	// accountVerified is set once the pre-flight account check passes
	// (registered + premium), so reconnects skip the /v1/me round-trip.
	// Cleared on sign-out. (aria.fm-i31)
	accountVerified bool
}

// volumeState is the volume in effect and the persisting and pinning of it.
type volumeState struct {
	// Trailing-edge throttle for persisting the slider's volume to
	// settings.json — a 60Hz drag would otherwise hammer the disk.
	// volumeSet: SetVolume ran this run, and pendingVolume is the volume in
	// effect, saved yet or not.
	pendingVolume      int
	volumeSet          bool
	volumePersistTimer *time.Timer
	// lastVolumePin is when the Spotify-side volume was last pinned, so a
	// device that refuses the change is not asked on every 2s poll
	// (aria.fm-zcpt).
	lastVolumePin time.Time
}

// playbackTrack is what is playing, as the cloud and the local player
// report it, and the corrections App makes to those reports.
type playbackTrack struct {
	lastState *types.PlaybackState
	// lastStateJSON is lastState's encoding, so the change check marshals
	// only the new snapshot (aria.fm-lsf). Write both via setLastStateLocked.
	lastStateJSON []byte
	// explicit is the skipping of songs marked explicit (explicit.go).
	explicit explicitState
	// unplayableRun is how many songs in a row the player library could
	// not load (unplayable.go, aria.fm-onez).
	unplayableRun int
	// playbackProven is that the account can play here: a song has, or the
	// check said so (refused.go).
	playbackProven bool
	// soloLast is what Soloist last said, and soloStateAt when it last went
	// from one state to another (soloist.go). Guarded by mu.
	soloLast    soloist.Status
	soloStateAt time.Time
	// soloPlayed is whether this Soloist has played yet: until then what it
	// says is what an earlier one saved. soloSeek is the play it still has to
	// be moved to the position of, and soloResume the song an earlier one was
	// playing when it stopped. Both nil for none (soloist_restart.go).
	soloPlayed bool
	soloSeek   *soloSpot
	soloResume *issuedPlay
	// soloSettling is until when a stopped Soloist may be coming back.
	soloSettling time.Time
	// When the service was last asked what plays and what it said, until when
	// it is asked again soon, and until when its quota is used up
	// (poll_pace.go). pollBurst numbers reconcilePlayback's runs. Guarded by
	// mu.
	polledAt, pollQuickUntil, quotaUntil time.Time
	polled                               *types.PlaybackState
	pollBurst                            atomic.Int64
	// probe tries the service without asking it anything, nil for never, and
	// probeAt is when it is next due. Guarded by mu.
	probe   func(context.Context) error
	probeAt time.Time
	// soloState is what the window shows of it (soloist_run.go), and refused
	// that the account gets no audio here. Guarded by mu.
	soloState SoloistState
	refused   bool
	// soloWall is the firewall in Soloist's way, nil for none known, and
	// soloShut shuts what the listener had it open, nil when it is not
	// (soloist_firewall.go). Guarded by mu.
	soloWall *SoloistFirewall
	soloShut func()
	firewall firewalls
	// soloStop ends the running Soloist, nil while there is none. Guarded by mu.
	soloStop func()
	// soloVolumeMu is held while Soloist is given a volume, and
	// soloVolumeAgain asks whoever holds it to give one more.
	soloVolumeMu    sync.Mutex
	soloVolumeAgain atomic.Bool
	lastTrackURI    string
	ariaDeviceID    string
	// resolvingDevice counts the lookups of ariaDeviceID under way.
	resolvingDevice atomic.Int32
	// cloudActive is whether Spotify reports a live playback session on THIS
	// device. Not derived from lastState, which survives a freeze
	// (aria.fm-2ve) exactly when the session is gone. Guarded by mu.
	cloudActive bool
	// queueMeta is the tracks queue snapshots have named, by URI
	// (queue_edit.go).
	queueMeta sync.Map
	// playerStopped tracks whether the LOCAL player is stopped rather than
	// paused, as when librespot runs off the end of its track list. The cloud
	// still reports a track, but a plain resume has nothing loaded and plays
	// no audio. Guarded by mu.
	playerStopped bool
	// advanceAt is when playback was last asked to move to another track (a
	// Next, or a track playing out). A stop right after one is a list running
	// out; a stop without one is the silent stop (aria.fm-2ve). Guarded by mu.
	advanceAt time.Time
	// listEnded latches once a track list runs out. The cloud keeps reporting
	// the finished track as PLAYING for a poll or two, so its state is
	// ignored while this is set (aria.fm-bq4w). Guarded by mu.
	listEnded bool
	// stoppedURI is the track that was loaded when the local player stopped.
	// The cloud answers an exhausted list by resetting its cursor to the
	// FIRST track of that list, paused at 0 — a different URI, and not
	// playback at all. Guarded by mu.
	stoppedURI string
	// playbackFrozen marks lastState as a synthetic paused snapshot, pinned
	// when playback stopped out from under us with a track loaded
	// (aria.fm-2ve). Resume restarts the pinned track at the pinned position.
	// Cleared whenever a real cloud state lands in pollPlayback.
	playbackFrozen bool
	// localPos is librespot's own position reading for the local player.
	// Resume prefers it over lastState.ProgressMs, a poll of the cloud's
	// view that can lag by hundreds of ms (aria.fm-bcl6). Guarded by mu.
	localPos localPosition
	// unplayed is the last play issued that has not reached player:playing
	// yet. A session that drops in between replays it after the reconnect
	// (aria.fm-llxm.2).
	unplayed *issuedPlay
	// resuming is the resume whose song is yet to start, resumeNext one about
	// to be issued, and loadedTrack and loadedName the song the player has
	// (resume_song.go).
	resuming, resumeNext    *resumeCheck
	loadedTrack, loadedName string
	// skip is presses on Next and Previous ahead of the player, played the
	// songs Previous steps back through, queueSnap the queue last read,
	// which a press walks, and loadingURI the song the player says it is
	// loading (skip.go, aria.fm-dpa4.1). Guarded by mu. skipAfter runs the
	// rest of a burst later; nil is time.AfterFunc, tests replace it.
	skip       skipIntent
	played     []played
	queueSnap  *types.Queue
	loadingURI string
	skipAfter  func(time.Duration, func())
	// skipAheadGo runs the read of the player's songs ahead (skip_ahead.go);
	// nil is work.Go, tests run it at once.
	skipAheadGo func(func())
	skipSerial  uint64
	// keysWatch: watchKeysHeld is asking the player while a load is on.
	keysWatch bool
	// left is the songs the player last moved off, newest last, and
	// engineSong the song it plays as the service describes it
	// (engine_truth.go, aria.fm-dpa4.11). Guarded by mu.
	left       []leftSong
	engineSong *types.Track
	// skipLanded: the history was written up to the song an intent landed
	// on, so the bar's move to it adds nothing (landSkipLocked).
	skipLanded bool
	// elsewhere is the device the last poll found the sound on, when that
	// is not this one (devices.go, aria.fm-0hrx.5). Guarded by mu.
	elsewhere *types.Device
	// remote is the other device the last poll found active, playing or
	// paused, that aria.fm is the remote of (remote.go, aria.fm-0hrx.42).
	// Guarded by mu.
	remote *types.Device
	// remoteVolumeSetAt is when the slider last set remote's volume
	// (remote.go, aria.fm-0hrx.43). Guarded by mu.
	remoteVolumeSetAt time.Time
}

// queueTrack is the queue as App reports it: what was parked with nothing
// playing, and what this app queued on purpose.
type queueTrack struct {
	// pendingQueue holds tracks queued while no playback session was live.
	// Spotify's queue belongs to an ACTIVE session: a queue POST with nothing
	// playing gets 200 and is dropped (aria.fm-bq4w). Parked tracks are
	// replayed in order once a session exists. Guarded by mu.
	pendingQueue []types.Track
	// flushing keeps two polls from replaying the parked queue at once.
	// Guarded by mu.
	flushing bool
	// queueRetired marks a finished track list. Spotify keeps answering
	// /me/player/queue with the whole finished list, so no queue is reported
	// until something plays again or a new add arrives. Guarded by mu.
	queueRetired bool
	// userQueued counts, by URI, the tracks this app put in the queue on
	// purpose. Spotify's queue endpoint can't tell a hand-queued track from
	// the next track of the album you started, so aria.fm remembers its own
	// adds and reports only those. Cleared whenever a new context supersedes
	// the queue. Guarded by mu.
	userQueued map[string]int
	// queueSettleUntil / queueSettleTarget suppress the transient empty queue
	// between "play from here" and Spotify reporting the new context. Once
	// the cloud plays the target track, its answer stands even if empty.
	// Guarded by mu.
	queueSettleUntil  time.Time
	queueSettleTarget string
	// queueContext is the last context a queue was said to go on from, with
	// the name read for it, so a name is read once for an album or a
	// playlist and not on every snapshot (aria.fm-0hrx.15). A name that
	// could not be read is kept as no name until queueContextRetry, so a
	// playlist the service will not show is not asked for at every poll.
	// Guarded by mu.
	queueContext      types.QueueContext
	queueContextRetry time.Time
}

// radioTrack is the active radio station.
type radioTrack struct {
	// Active radio station, non-nil while a "Start radio" session is
	// playing. pollPlayback tops up the Spotify queue from it as the queue
	// drains; any explicit Play clears it. Guarded by mu.
	radioStation *radio.Station
	// Seed URI of the active station; "" when no radio is active. Guarded by
	// mu.
	radioSeed string
	// autoplaying is whether what plays was picked to follow a list that
	// ran out (continueWithAutoplay); autoplaySeed is the ref of that list,
	// or of its last track, and autoplayName its name once looked up. Any
	// playback asked for ends it, as does playback ending here
	// (aria.fm-0hrx.20). Guarded by mu.
	autoplaying  bool
	autoplaySeed string
	autoplayName string
}

// sessionTrack is the player session's lifecycle: connecting, reconnecting,
// restarting and signing out.
type sessionTrack struct {
	// sessionState is where the session's lifecycle is, as
	// GetSessionState and session:state report it.
	sessionState SessionLifecycle
	// reconnectGen is bumped whenever the reconnect intent changes (retry,
	// sign-in, sign-out, connect) so an in-flight backoff goroutine can see
	// it is stale and bail.
	reconnectGen     uint64
	reconnectAttempt int
	// connectedAt is when the live session came up, zero with none.
	connectedAt time.Time
	signingOut  bool
	// credentialStartUnproven is set while a session started from a stored
	// credential has not yet been accepted by the Access Point. See
	// noteCredentialStartUnproven for why an async rejection needs a flag.
	credentialStartUnproven bool
	// Playback captured when a session drop is first detected, consumed on
	// the next EventSessionConnected to resume at the saved position.
	resumeOnReconnect *resumeSnapshot
	// pendingApplyRestart is set while a user-initiated session restart is
	// in flight; the next EventPlaybackEnded goes to fastRestart instead of
	// the reconnect backoff. pendingClearAudio also wipes the audio dir
	// between Stop and the next Start.
	pendingApplyRestart bool
	pendingClearAudio   bool
}

// reachTrack is whether the music service answers this process at all, apart from
// whether the session is up (app/reachability.go, aria.fm-o8dt).
type reachTrack struct {
	// Reachability: whether Spotify answers this process at all, separate
	// from whether the librespot session is up. See app/reachability.go
	// (aria.fm-o8dt).
	reachState ReachState
	// reachLastOK is when a poll last got an answer from Spotify.
	reachLastOK time.Time
	// reachAskedAt is when the first poll since then went out, zero while
	// none is waiting for its answer.
	reachAskedAt time.Time
	// reachPollingSince is when polling last became expected, so a session
	// that has just connected is not declared unreachable for not having
	// replied yet.
	reachPollingSince time.Time
	reachFailures     int
	reachLastErr      string
}
