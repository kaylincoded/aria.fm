package main

import (
	"time"

	"aria.fm/pkg/types"
)

// nowPlaying is what the bar shows. It belongs to the window's main thread;
// playback events reach it through Window.Update.
type nowPlaying struct {
	track   *types.Track
	playing bool
	shuffle bool
	repeat  string // "off" | "context" | "track"
	liked   bool
	volume  float64
	// clk is the playback clock the seek line is read from, which the poll
	// reconciles rather than overwrites (motion.go, aria.fm-yvdb).
	clk      clock
	seeking  float64 // ms the seek slider holds while dragged
	dragging bool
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
func (s *nowPlaying) apply(ps *types.PlaybackState, at time.Time) {
	if ps == nil || ps.Item == nil {
		*s = nowPlaying{volume: s.volume}
		return
	}
	// A different track is an identity change, not a disagreement: there
	// is no drift to walk off, only a different song.
	hard := s.track == nil || s.track.ID != ps.Item.ID
	if hard {
		s.liked = false
	}
	s.track = ps.Item
	s.playing = ps.IsPlaying
	s.shuffle = ps.ShuffleState
	s.repeat = ps.RepeatState
	s.clk = s.clk.reconcile(float64(ps.ProgressMs), at, ps.IsPlaying, hard, float64(ps.Item.DurationMs))
}

// account is the sidebar footer's diagnostics.
type account struct {
	signedIn  bool
	session   string // the SessionLifecycle string
	version   string
	cacheUsed uint64
	cacheCap  uint64
}

// likedSongs is the Library page's Songs tab: the first page of Liked Songs.
type likedSongs struct {
	tracks []types.Track
	total  int
	loaded bool
	failed bool
	filter string
}
