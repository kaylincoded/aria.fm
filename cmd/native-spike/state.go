package main

import (
	"time"

	"aria.fm/pkg/types"
)

// nowPlaying is what the bar shows. It belongs to the window's main thread;
// playback events reach it through Window.Update.
type nowPlaying struct {
	track    *types.Track
	playing  bool
	shuffle  bool
	repeat   string // "off" | "context" | "track"
	liked    bool
	volume   float64
	progress int       // ms, as last reported
	at       time.Time // when progress was reported
	seeking  float64   // ms the seek slider holds while dragged
	dragging bool
}

// positionMs extrapolates the reported position to now while playing, as
// lib/progressGlide does for the web bar, clamped to the track.
func (s *nowPlaying) positionMs(now time.Time) int {
	if s.track == nil {
		return 0
	}
	p := s.progress
	if s.playing && !s.at.IsZero() {
		p += int(now.Sub(s.at) / time.Millisecond)
	}
	return min(max(p, 0), s.track.DurationMs)
}

// apply takes a playback:state event.
func (s *nowPlaying) apply(ps *types.PlaybackState, at time.Time) {
	if ps == nil || ps.Item == nil {
		*s = nowPlaying{volume: s.volume}
		return
	}
	if s.track == nil || s.track.ID != ps.Item.ID {
		s.liked = false
	}
	s.track = ps.Item
	s.playing = ps.IsPlaying
	s.shuffle = ps.ShuffleState
	s.repeat = ps.RepeatState
	s.progress = ps.ProgressMs
	s.at = at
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
