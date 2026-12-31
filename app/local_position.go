package app

import (
	"encoding/json"
	"time"
)

// localPosition is librespot's own reading of where the local player is,
// kept because the polled cloud snapshot is not always the fresher of the
// two and Resume has to pick one (aria.fm-bcl6). Only player:paused and
// player:playing carry position_ms; player:stopped does not.
//
// A paused position is exact. A playing position is where playback resumed
// FROM, reported once, so it must be advanced by the wall clock.
type localPosition struct {
	uri     string
	ms      int
	at      time.Time
	playing bool
	// valid is false before the first paused/playing event of a session,
	// which is the case Resume must fall back to the snapshot for.
	valid bool
}

// playerPositionPayload is the shape of a player:paused / player:playing
// payload. position_ms arrives as a STRING ("4623"), not a number; see
// librespot-ffi/src/events.rs.
type playerPositionPayload struct {
	Track      string `json:"track"`
	PositionMs string `json:"position_ms"`
}

// parsePlayerPosition pulls (uri, positionMs) out of a paused/playing
// payload. ok is false for a payload that will not parse or carries no
// position; the caller keeps its previous reading.
func parsePlayerPosition(payload string) (uri string, ms int, ok bool) {
	var p playerPositionPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return "", 0, false
	}
	if p.Track == "" || p.PositionMs == "" {
		return "", 0, false
	}
	// Whole milliseconds only; anything else is an unknown payload shape.
	var n int
	for _, r := range p.PositionMs {
		if r < '0' || r > '9' {
			return "", 0, false
		}
		n = n*10 + int(r-'0')
		if n > maxPositionMs {
			return "", 0, false
		}
	}
	return p.Track, n, true
}

// maxPositionMs (~24 hours) keeps a malformed payload from overflowing the
// accumulator above or handing Resume an absurd offset.
const maxPositionMs = 24 * 60 * 60 * 1000

// noteLocalPosition records a position reading from a paused/playing
// event. Caller must NOT hold mu.
func (a *App) noteLocalPosition(payload string, playing bool) {
	a.noteLocalPositionAt(payload, playing, 0)
}

// noteLocalPositionAt is noteLocalPosition for a position heard lead from
// now: before then the reading holds at it (resolve never goes below it).
func (a *App) noteLocalPositionAt(payload string, playing bool, lead time.Duration) {
	uri, ms, ok := parsePlayerPosition(payload)
	if !ok {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.localPos = localPosition{uri: uri, ms: ms, at: a.now().Add(lead), playing: playing, valid: true}
}

// pinLocalPosition collapses a running reading to a still one: it resolves
// the current extrapolated position and stores it with playing=false.
// Called when the local player stops, so the reading stops advancing while
// the freeze lasts. Caller must NOT hold mu.
func (a *App) pinLocalPosition() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.localPos.valid || !a.localPos.playing {
		return
	}
	a.localPos.ms = a.localPos.resolve(a.now())
	a.localPos.at = a.now()
	a.localPos.playing = false
}

// resolve is the position at instant now: as reported when the player was
// paused, advanced by elapsed time when it was playing. Never negative.
func (p localPosition) resolve(now time.Time) int {
	if !p.playing {
		return p.ms
	}
	elapsed := now.Sub(p.at)
	if elapsed < 0 {
		elapsed = 0
	}
	return p.ms + int(elapsed/time.Millisecond)
}

// localPositionForLocked answers "where does librespot think it is in
// uri?", or ok=false when it has no reading for that track. Caller MUST
// hold at least a read lock on mu.
//
// durationMs, when > 0, clamps the answer: an extrapolated reading can run
// past the end of a track if the player stopped without saying so.
func (a *App) localPositionForLocked(uri string, durationMs int) (int, bool) {
	if !a.localPos.valid || uri == "" || a.localPos.uri != uri {
		return 0, false
	}
	ms := a.localPos.resolve(a.now())
	if durationMs > 0 && ms > durationMs {
		ms = durationMs
	}
	return ms, true
}
