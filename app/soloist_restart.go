package app

import (
	"time"

	"aria.fm/internal/soloist"
	"aria.fm/internal/webapi"
	"aria.fm/internal/work"
)

// soloSpot is a song and where in it a play was asked to start.
type soloSpot struct {
	track string
	ms    int
}

// soloResumeWindow is how long after Soloist stops its song may still go on
// by itself. Later than that it would start out of nowhere.
const soloResumeWindow = time.Minute

// noteSoloSeek keeps the position opts asks for. Soloist started a song sent
// by itself at the beginning instead, and one in a playlist where it was
// asked to (aria.fm-hlxw.7).
func (a *App) noteSoloSeek(opts webapi.PlayOptions) {
	var spot *soloSpot
	if opts.PositionMs > 0 && a.standIn() != nil {
		spot = &soloSpot{ms: opts.PositionMs}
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
// asked for, once.
func (a *App) moveSoloist(p soloPlayer, s soloist.Status) {
	a.mu.Lock()
	spot := a.soloSeek
	a.soloSeek = nil
	a.mu.Unlock()
	if spot == nil || spot.track != s.Track || s.PositionMs >= spot.ms {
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
	if s.Active && (s.State == soloist.Playing || s.State == soloist.Buffering) &&
		st != nil && st.Item != nil && st.Item.URI == s.Track {
		ms, ok := a.localPositionForLocked(s.Track, st.Item.DurationMs)
		if !ok {
			ms = s.PositionMs
		}
		a.soloResume = &issuedPlay{opts: resumeOptions(s.Track, ms, resumeContext(st)), at: a.now()}
	}
	a.mu.Unlock()
	a.setStandIn(nil)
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
	a.mu.Lock()
	r := a.soloResume
	a.soloResume = nil
	a.mu.Unlock()
	if r == nil || a.now().Sub(r.at) > soloResumeWindow || a.remoteID() != "" {
		return
	}
	work.Go(playbackLog, "resumeOnSoloist", func() {
		opts := r.opts
		if opts.DeviceID = a.waitForDevice(5 * time.Second); opts.DeviceID == "" {
			playbackLog.Warn("soloist: back, but not in the device list; the song stays paused")
			return
		}
		if err := a.playWithRetry(opts); err != nil {
			playbackLog.Warn("soloist: go on with the song", "err", err)
		}
	})
}
