package history

// Snapshot is one observation of playback on this device, as the app's
// playback poll already produces it (aria.fm-wl67.13).
type Snapshot struct {
	// Active is false when nothing is loaded on this device. An inactive
	// snapshot ends whatever play was in progress.
	Active bool

	Provider    string
	TrackRef    string
	TrackName   string
	Artists     []Artist
	AlbumRef    string
	AlbumName   string
	DurationMs  int64
	ISRC        string
	ContextRef  string
	ContextKind string

	ProgressMs int64
	IsPlaying  bool
	Shuffle    bool

	// AtUnixMs is the observer's wall clock at this observation.
	AtUnixMs int64
}

// Why a stream started or ended. The vocabulary is the one streaming-history
// exports use, so an export of this history needs no translation.
const (
	ReasonAppLoad   = "appload"   // the first stream after the app started
	ReasonPlayBtn   = "playbtn"   // playback was started from a stop
	ReasonTrackDone = "trackdone" // the stream before it played to its end
	ReasonFwdBtn    = "fwdbtn"    // the listener moved on before the end
	ReasonEndPlay   = "endplay"   // playback stopped
)

const (
	// maxTickMs caps what one gap between observations can add. A longer
	// gap means the machine slept or the poll was failing, and neither is
	// listening time.
	maxTickMs = 5_000
	// endSlackMs is how close to the end still counts as played through:
	// the poll is coarser than a track's last seconds.
	endSlackMs = 3_000
	// completedFraction is the other test for "played through".
	completedFraction = 0.90
	// restartWindowMs: a stream that had played through and is seen again
	// this close to its start has started over (repeat, or play again).
	restartWindowMs = 5_000
)

// Tracker turns a series of Snapshots into finished Plays. It holds no clock
// and no store, so it can be tested without a session. It is not safe for
// concurrent use; the caller serializes Observe and Flush.
type Tracker struct {
	sink            func(Play)
	cur             *inProgress
	started         bool   // a stream has been seen since the app started
	nextReasonStart string // why the stream after the current one starts
}

type inProgress struct {
	snap          Snapshot // identity and metadata, kept fresh
	reasonStart   string
	startedAtMs   int64
	accumulatedMs int64
	maxProgressMs int64
	lastAtMs      int64
	lastPlaying   bool
}

// NewTracker returns a Tracker that calls sink once per finished Play.
func NewTracker(sink func(Play)) *Tracker {
	return &Tracker{sink: sink, nextReasonStart: ReasonPlayBtn}
}

// Observe feeds one snapshot.
func (t *Tracker) Observe(s Snapshot) {
	if !s.Active || s.TrackRef == "" {
		t.stop()
		return
	}
	if t.cur != nil && s.TrackRef == t.cur.snap.TrackRef && !t.restarted(s) {
		t.accumulate(s)
		return
	}
	// A different track, the same one starting over, or the first one.
	t.moveOn()
	reasonStart := t.nextReasonStart
	if !t.started {
		reasonStart = ReasonAppLoad
	}
	t.started = true
	t.cur = &inProgress{
		snap:        s,
		reasonStart: reasonStart,
		// The stream began before this first observation of it.
		startedAtMs:   s.AtUnixMs - s.ProgressMs,
		maxProgressMs: s.ProgressMs,
		lastAtMs:      s.AtUnixMs,
		lastPlaying:   s.IsPlaying,
	}
	t.nextReasonStart = ReasonFwdBtn // until the stream plays through
}

// Flush ends the play in progress. Call it on shutdown, or the last stream
// of every session is lost.
func (t *Tracker) Flush() { t.stop() }

// Discard forgets the play in progress without emitting it, for a listener
// who turns the history off partway through a track.
func (t *Tracker) Discard() {
	t.cur = nil
	t.nextReasonStart = ReasonPlayBtn
}

// restarted reports whether s is the current track playing again from its
// start after having played through, which is a new stream of the same
// track. A seek back to the start of a track still in progress is not.
func (t *Tracker) restarted(s Snapshot) bool {
	return s.ProgressMs < restartWindowMs && s.ProgressMs < t.cur.maxProgressMs && completed(t.cur)
}

func (t *Tracker) accumulate(s Snapshot) {
	c := t.cur
	if c.lastPlaying && s.IsPlaying {
		if delta := s.AtUnixMs - c.lastAtMs; delta > 0 {
			c.accumulatedMs += min(delta, maxTickMs)
		}
	}
	c.maxProgressMs = max(c.maxProgressMs, s.ProgressMs)
	c.lastAtMs = s.AtUnixMs
	c.lastPlaying = s.IsPlaying
	c.snap.Shuffle = s.Shuffle
	// Metadata can fill in after the first observation.
	if c.snap.DurationMs == 0 {
		c.snap.DurationMs = s.DurationMs
	}
	if c.snap.TrackName == "" {
		c.snap.TrackName = s.TrackName
	}
	if len(c.snap.Artists) == 0 {
		c.snap.Artists = s.Artists
	}
	if c.snap.AlbumRef == "" {
		c.snap.AlbumRef, c.snap.AlbumName = s.AlbumRef, s.AlbumName
	}
	if c.snap.ISRC == "" {
		c.snap.ISRC = s.ISRC
	}
	if c.snap.ContextRef == "" {
		c.snap.ContextRef, c.snap.ContextKind = s.ContextRef, s.ContextKind
	}
}

// moveOn ends the current play because another stream follows it.
func (t *Tracker) moveOn() {
	if t.cur == nil {
		return
	}
	reason := ReasonFwdBtn
	if completed(t.cur) {
		reason = ReasonTrackDone
	}
	t.emit(reason)
	t.nextReasonStart = reason
}

// stop ends the current play because playback stopped.
func (t *Tracker) stop() {
	if t.cur == nil {
		return
	}
	reason := ReasonEndPlay
	if completed(t.cur) {
		reason = ReasonTrackDone
	}
	t.emit(reason)
	t.nextReasonStart = ReasonPlayBtn // what follows a stop was asked for
}

// completed reports whether the stream played essentially to its end.
func completed(c *inProgress) bool {
	d := c.snap.DurationMs
	if d <= 0 {
		return false
	}
	return c.maxProgressMs >= d-endSlackMs || float64(c.maxProgressMs) >= float64(d)*completedFraction
}

// Current is the play in progress as it stands, MsPlayed being the
// listening counted so far, and whether one is in progress. Scrobbling
// reads it after each Observe, so it needs no record of its own
// (aria.fm-becq).
func (t *Tracker) Current() (p Play, playing, ok bool) {
	if t.cur == nil {
		return Play{}, false, false
	}
	return t.cur.play(""), t.cur.lastPlaying, true
}

func (t *Tracker) emit(reasonEnd string) {
	c := t.cur
	t.cur = nil
	t.sink(c.play(reasonEnd))
}

func (c *inProgress) play(reasonEnd string) Play {
	s := c.snap
	return Play{
		Source:      SourceApp,
		Provider:    s.Provider,
		PlayedAtMs:  c.startedAtMs,
		MsPlayed:    c.accumulatedMs,
		TrackRef:    s.TrackRef,
		TrackName:   s.TrackName,
		Artists:     s.Artists,
		AlbumRef:    s.AlbumRef,
		AlbumName:   s.AlbumName,
		DurationMs:  s.DurationMs,
		ISRC:        s.ISRC,
		ContextRef:  s.ContextRef,
		ContextKind: s.ContextKind,
		ReasonStart: c.reasonStart,
		ReasonEnd:   reasonEnd,
		Shuffle:     Known(s.Shuffle),
		Skipped:     Known(reasonEnd != ReasonTrackDone),
	}
}
