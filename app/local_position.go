package app

import (
	"encoding/json"
	"time"
)

// localPosition is librespot's own reading of where the local player is,
// kept because the polled cloud snapshot is not always the fresher of the
// two and Resume has to pick one (aria.fm-bcl6).
//
// Only player:paused and player:playing carry position_ms; player:stopped
// carries the track and nothing else. So at the moment a silent stop
// freezes the bar there is no position in the stop event itself, and the
// last paused/playing reading is the only local truth available.
//
// playing distinguishes the two, because they mean different things. A
// paused position is exact and stays exact — the player is not moving. A
// playing position is the point playback resumed FROM, not a live
// reading: librespot reports it once and then says nothing until the next
// state change, so it has to be advanced by the wall clock to stay true.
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
// payload. position_ms arrives as a STRING ("4623"), not a number — see
// librespot-ffi/src/events.rs — so it cannot be decoded into an int
// directly and json.Number would still need the string case handled.
type playerPositionPayload struct {
	Track      string `json:"track"`
	PositionMs string `json:"position_ms"`
}

// parsePlayerPosition pulls (uri, positionMs) out of a paused/playing
// payload. ok is false for a payload that will not parse or carries no
// position, which is not an error worth logging: the caller simply keeps
// the reading it already had rather than replacing it with a zero.
func parsePlayerPosition(payload string) (uri string, ms int, ok bool) {
	var p playerPositionPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return "", 0, false
	}
	if p.Track == "" || p.PositionMs == "" {
		return "", 0, false
	}
	// A plain atoi, not ParseFloat: the field is whole milliseconds and a
	// value that is not an integer is a payload shape we do not know.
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

// maxPositionMs is a sanity ceiling on a parsed position — ~24 hours, far
// past any track — so a malformed payload cannot overflow the accumulator
// above or hand Resume an absurd offset.
const maxPositionMs = 24 * 60 * 60 * 1000

// noteLocalPosition records a position reading from a paused/playing
// event. Caller must NOT hold mu.
func (a *App) noteLocalPosition(payload string, playing bool) {
	uri, ms, ok := parsePlayerPosition(payload)
	if !ok {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.localPos = localPosition{uri: uri, ms: ms, at: time.Now(), playing: playing, valid: true}
}

// pinLocalPosition collapses a running reading to a still one: it resolves
// the current extrapolated position and stores it with playing=false.
//
// Called when the local player stops. Without it a reading left in the
// playing state would keep advancing with the wall clock for as long as
// the freeze lasts, and a resume thirty seconds later would ask for a
// position thirty seconds past where the audio actually stopped. Caller
// must NOT hold mu.
func (a *App) pinLocalPosition() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.localPos.valid || !a.localPos.playing {
		return
	}
	a.localPos.ms = a.localPos.resolve(time.Now())
	a.localPos.at = time.Now()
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
// durationMs, when > 0, clamps the answer. An extrapolated reading can
// run past the end of a track if the player stopped without saying so,
// and asking Spotify to resume past the end is a request with no sensible
// answer.
func (a *App) localPositionForLocked(uri string, durationMs int) (int, bool) {
	if !a.localPos.valid || uri == "" || a.localPos.uri != uri {
		return 0, false
	}
	ms := a.localPos.resolve(time.Now())
	if durationMs > 0 && ms > durationMs {
		ms = durationMs
	}
	return ms, true
}
