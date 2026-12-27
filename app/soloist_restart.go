package app

import (
	"errors"
	"time"

	"aria.fm/internal/soloist"
	"aria.fm/internal/webapi"
	"aria.fm/internal/work"
)

// soloSpot is a song and where in it a play was asked to start.
type soloSpot struct {
	track string
	ms    int
	at    time.Time
}

// soloSeekFor is how long that song has to begin in.
const soloSeekFor = 15 * time.Second

// soloSettles is how long after Soloist stopped the service may tell of a
// device not known here, or of no song, without that being the end of the
// music (aria.fm-o92y).
const soloSettles = 20 * time.Second

// soloResumeWindow is how long after Soloist stops its song may still go on
// by itself. Later than that it would start out of nowhere.
const soloResumeWindow = time.Minute

// noteSoloSeek keeps the position opts asks for. Soloist started a song sent
// by itself at the beginning instead, and one in a playlist where it was
// asked to (aria.fm-hlxw.7).
func (a *App) noteSoloSeek(opts webapi.PlayOptions) {
	var spot *soloSpot
	if opts.PositionMs > 0 && a.standIn() != nil {
		spot = &soloSpot{ms: opts.PositionMs, at: a.now()}
		switch o := opts.Offset; {
		case o != nil && o.URI != "":
			spot.track = o.URI
		case o != nil && o.Position > 0 && o.Position < len(opts.URIs):
			spot.track = opts.URIs[o.Position]
		case len(opts.URIs) > 0:
			spot.track = opts.URIs[0]
		}
	}
	a.mu.Lock()
	a.soloSeek = spot
	a.mu.Unlock()
}

// moveSoloist takes the song that began to play to the position its play
// asked for, once. Another song can begin before it (resume_song.go).
func (a *App) moveSoloist(p soloPlayer, s soloist.Status) {
	a.mu.Lock()
	spot := a.soloSeek
	late := spot != nil && a.now().Sub(spot.at) > soloSeekFor
	if spot != nil && (late || spot.track == s.Track) {
		a.soloSeek = nil
	}
	a.mu.Unlock()
	if spot == nil || late || spot.track != s.Track || s.PositionMs >= spot.ms {
		return
	}
	work.Go(playbackLog, "moveSoloist", func() {
		if err := p.Seek(spot.ms); err != nil {
			playbackLog.Warn("soloist: go to the position asked for", "ms", spot.ms, "err", err)
		}
	})
}

// soloistStopped puts the engine back after Soloist ended by itself, and
// keeps the song it was playing for the next one to go on with.
func (a *App) soloistStopped() {
	a.pinLocalPosition()
	a.mu.Lock()
	s, st := a.soloLast, a.lastState
	sounding := a.soloSoundingLocked()
	if sounding {
		a.soloSettling = a.now().Add(soloSettles)
	}
	if sounding &&
		st != nil && st.Item != nil && st.Item.URI == s.Track {
		ms, ok := a.localPositionForLocked(s.Track, st.Item.DurationMs)
		if !ok {
			ms = s.PositionMs
		}
		a.soloResume = &issuedPlay{opts: resumeOptions(s.Track, ms, resumeContext(st)), at: a.now()}
	}
	a.mu.Unlock()
	a.setStandIn(nil)
	if sounding {
		a.sayStopped()
	}
}

// soloSoundingLocked is whether Soloist has a song going here. Caller holds
// mu.
func (a *App) soloSoundingLocked() bool {
	s := a.soloLast
	return s.Active && (s.State == soloist.Playing || s.State == soloist.Buffering)
}

// sayStopped tells the window the music stopped, in the player's own voice:
// for some seconds after the player said it plays, the window takes nobody
// else's word (aria.fm-hlxw.13).
func (a *App) sayStopped() {
	a.emitEvent(PlayerReported{Name: "player:stopped", Data: "{}"})
}

// dropSoloResume forgets that song: the listener chose something since.
func (a *App) dropSoloResume() {
	a.mu.Lock()
	a.soloResume = nil
	a.mu.Unlock()
}

// resumeOnSoloist goes on with the song the last Soloist stopped in, as the
// engine does after a dropped session.
func (a *App) resumeOnSoloist() {
	p := a.standIn()
	a.mu.Lock()
	r := a.soloResume
	a.soloResume = nil
	a.mu.Unlock()
	if r == nil || p == nil || a.now().Sub(r.at) > soloResumeWindow || a.remoteID() != "" {
		return
	}
	work.Go(playbackLog, "resumeOnSoloist", func() {
		if a.carryOnSoloist(r.track(), r.opts.PositionMs) {
			return
		}
		if a.standIn() != p {
			// It went too, before the song did: the next one's to go on with.
			a.mu.Lock()
			if a.soloResume == nil {
				a.soloResume = r
			}
			a.mu.Unlock()
			return
		}
		opts := r.opts
		if opts.DeviceID = a.waitForDevice(5 * time.Second); opts.DeviceID == "" {
			playbackLog.Warn("soloist: back, but not in the device list; the song stays paused")
			return
		}
		if err := a.resumeSong(opts); err != nil {
			playbackLog.Warn("soloist: go on with the song", "err", err)
		}
	})
}

// track is the song p starts at, "" when it does not name one.
func (p *issuedPlay) track() string {
	switch o := p.opts.Offset; {
	case o != nil:
		return o.URI
	case len(p.opts.URIs) > 0:
		return p.opts.URIs[0]
	}
	return ""
}

// How long a new Soloist gets to say which song it has, and then to play it.
const (
	soloLoads = 2 * time.Second
	soloPlays = 3 * time.Second
)

// carryOnSoloist has Soloist go on with track at ms, and reports whether it
// did. One that starts loads the song it was in by itself, paused, in the
// list it was in. That list cannot be asked for by a play: of a similar song
// added after one the service names a list that does not hold it, and starts
// that from its top (aria.fm-hlxw.6).
func (a *App) carryOnSoloist(track string, ms int) bool {
	p := a.standIn()
	if p == nil || track == "" {
		return false
	}
	is := func(within time.Duration, ok func(soloist.Status) bool) bool {
		for end := time.Now().Add(within); ; time.Sleep(20 * time.Millisecond) {
			a.mu.RLock()
			s := a.soloLast
			a.mu.RUnlock()
			if a.standIn() != p {
				return false
			}
			if ok(s) {
				return true
			}
			if a.ctx.Err() != nil || time.Now().After(end) {
				return false
			}
		}
	}
	if !is(soloLoads, func(s soloist.Status) bool { return s.Track == track }) {
		return false
	}
	playbackLog.Info("soloist: goes on with the song it has", "position", ms)
	a.setPlayerStopped(false)
	a.readyStandIn()
	if err := errors.Join(p.Seek(ms), p.Play()); err != nil {
		playbackLog.Warn("soloist: go on with the song it has", "err", err)
		return false
	}
	// Another song by now is one the listener chose.
	return is(soloPlays, func(s soloist.Status) bool {
		return s.Track != track || s.State == soloist.Playing || s.State == soloist.Buffering
	})
}
