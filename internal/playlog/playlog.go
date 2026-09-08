// Package playlog turns a stream of playback-state snapshots into finished
// play records (bead aria.fm-wl67). It is the source of aria's local
// listening history.
//
// aria plays through librespot as a Spotify Connect device, and those plays
// never reach Spotify's play history — so aria observes its own playback and
// records each finished stream here rather than trying (and failing) to make
// Spotify record it. Plays made elsewhere, on a phone or the web player, are
// reconciled in from /v1/me/player/recently-played separately.
//
// The Tracker is deliberately pure: it holds no clock and no store. The
// caller feeds it Observe(Snapshot) on each poll and receives finished
// Plays through the sink. That keeps the finalization logic unit-testable
// without a running session.
package playlog

// Snapshot is one observation of playback, as aria's 2s poll already
// produces it. AtUnixMs is the observer's wall clock at this observation.
type Snapshot struct {
	// Active is false when nothing is playing on this device (blank/stop).
	// A blank snapshot finalizes any in-progress play.
	Active bool

	TrackURI   string
	TrackName  string
	ArtistName string
	AlbumName  string
	DurationMs int64
	ProgressMs int64
	IsPlaying  bool
	Shuffle    bool

	AtUnixMs int64
}

// Play is a finished stream. Fields mirror the Spotify endsong schema, which
// makes both importing a Spotify history export and exporting aria's own
// history near-direct translations. It matches store.Play field-for-field
// (the caller copies it across) but this package stays store-free.
type Play struct {
	PlayedAtUnix int64 // stream start, unix seconds
	MsPlayed     int64
	TrackURI     string
	TrackName    string
	ArtistName   string
	AlbumName    string
	DurationMs   int64
	ReasonStart  string
	ReasonEnd    string
	Shuffle      bool
	Skipped      bool
}

// Reason strings, matching the Spotify endsong vocabulary.
const (
	ReasonPlayBtn   = "playbtn"
	ReasonTrackDone = "trackdone"
	ReasonFwdBtn    = "fwdbtn"
	ReasonEndPlay   = "endplay"
	ReasonAppLoad   = "appload"
)

// Tuning constants. maxTickMs caps how much wall-clock one gap can
// contribute: a longer gap means the app was suspended or blocked, which is
// not listening time. endSlackMs is how close to the track end still counts
// as a completed listen (trackdone). completedFraction is the alternative
// completion test for tracks whose duration we never learned.
const (
	maxTickMs         = 5_000
	endSlackMs        = 3_000
	completedFraction = 0.90
)

// Tracker accumulates played time for the current track and emits a Play
// when the track ends, changes, or playback stops. Not safe for concurrent
// use — the caller (aria's poll loop) drives it from one goroutine.
type Tracker struct {
	sink    func(Play)
	cur     *inProgress
	started bool // whether any track has been observed yet (first→playbtn)
	// nextReasonStart carries the start reason for the track that follows
	// the one currently finalizing.
	nextReasonStart string
}

type inProgress struct {
	uri         string
	name        string
	artist      string
	album       string
	durationMs  int64
	shuffle     bool
	reasonStart string

	startedAtUnix int64 // unix seconds
	accumulatedMs int64
	maxProgressMs int64
	lastAtMs      int64
	lastPlaying   bool
}

// New returns a Tracker that calls sink for every finished Play.
func New(sink func(Play)) *Tracker {
	return &Tracker{sink: sink, nextReasonStart: ReasonPlayBtn}
}

// Observe feeds one snapshot. It accumulates played time on the current
// track, and finalizes (emitting a Play) when the track changes, stops, or
// this is a blank snapshot.
func (t *Tracker) Observe(s Snapshot) {
	// Blank / stopped: end whatever was playing.
	if !s.Active || s.TrackURI == "" {
		t.finalize(ReasonEndPlay)
		return
	}

	// Track change (or first track): finalize the previous, start fresh.
	if t.cur == nil || s.TrackURI != t.cur.uri {
		t.finalizeForChange()
		reasonStart := t.nextReasonStart
		if !t.started {
			reasonStart = ReasonAppLoad
		}
		t.cur = &inProgress{
			uri:         s.TrackURI,
			name:        s.TrackName,
			artist:      s.ArtistName,
			album:       s.AlbumName,
			durationMs:  s.DurationMs,
			shuffle:     s.Shuffle,
			reasonStart: reasonStart,
			// Anchor the start time to when the track began, backing out
			// however far into it this first observation already is.
			startedAtUnix: (s.AtUnixMs - s.ProgressMs) / 1000,
			maxProgressMs: s.ProgressMs,
			lastAtMs:      s.AtUnixMs,
			lastPlaying:   s.IsPlaying,
		}
		t.started = true
		t.nextReasonStart = ReasonFwdBtn // default until a trackdone overrides
		return
	}

	// Same track continuing: accumulate wall-clock time while playing.
	cur := t.cur
	if cur.lastPlaying && s.IsPlaying {
		delta := s.AtUnixMs - cur.lastAtMs
		if delta > 0 {
			if delta > maxTickMs {
				delta = maxTickMs
			}
			cur.accumulatedMs += delta
		}
	}
	if s.ProgressMs > cur.maxProgressMs {
		cur.maxProgressMs = s.ProgressMs
	}
	cur.shuffle = s.Shuffle
	cur.lastAtMs = s.AtUnixMs
	cur.lastPlaying = s.IsPlaying
	// Keep metadata fresh if it filled in after the first observation.
	if cur.durationMs == 0 && s.DurationMs > 0 {
		cur.durationMs = s.DurationMs
	}
	if cur.name == "" {
		cur.name = s.TrackName
	}
	if cur.artist == "" {
		cur.artist = s.ArtistName
	}
	if cur.album == "" {
		cur.album = s.AlbumName
	}
}

// Flush finalizes any in-progress play (call on shutdown so the last stream
// isn't lost). reasonEnd is endplay.
func (t *Tracker) Flush() { t.finalize(ReasonEndPlay) }

// finalizeForChange finalizes the current track when a *different* track has
// been observed, choosing trackdone vs fwdbtn from how far the old track got.
func (t *Tracker) finalizeForChange() {
	if t.cur == nil {
		return
	}
	reasonEnd := ReasonFwdBtn
	if t.completed(t.cur) {
		reasonEnd = ReasonTrackDone
	}
	t.emit(reasonEnd)
	if reasonEnd == ReasonTrackDone {
		t.nextReasonStart = ReasonTrackDone
	} else {
		t.nextReasonStart = ReasonFwdBtn
	}
}

// finalize finalizes the current track with an explicit reason_end (used for
// stop/blank/flush).
func (t *Tracker) finalize(reasonEnd string) {
	if t.cur == nil {
		return
	}
	if reasonEnd == ReasonEndPlay && t.completed(t.cur) {
		reasonEnd = ReasonTrackDone
	}
	t.emit(reasonEnd)
	t.nextReasonStart = ReasonPlayBtn // playback stopped; a resume is a fresh press
}

// completed reports whether the track was played essentially to its end.
func (t *Tracker) completed(c *inProgress) bool {
	if c.durationMs <= 0 {
		return false
	}
	if c.maxProgressMs >= c.durationMs-endSlackMs {
		return true
	}
	return float64(c.maxProgressMs) >= float64(c.durationMs)*completedFraction
}

func (t *Tracker) emit(reasonEnd string) {
	c := t.cur
	t.cur = nil
	if c == nil {
		return
	}
	skipped := reasonEnd != ReasonTrackDone && !t.completed(c)
	t.sink(Play{
		PlayedAtUnix: c.startedAtUnix,
		MsPlayed:     c.accumulatedMs,
		TrackURI:     c.uri,
		TrackName:    c.name,
		ArtistName:   c.artist,
		AlbumName:    c.album,
		DurationMs:   c.durationMs,
		ReasonStart:  c.reasonStart,
		ReasonEnd:    reasonEnd,
		Shuffle:      c.shuffle,
		Skipped:      skipped,
	})
}
