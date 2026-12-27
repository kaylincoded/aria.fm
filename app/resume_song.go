package app

import (
	"encoding/json"
	"time"

	"aria.fm/internal/webapi"
	"aria.fm/internal/work"
)

// A song goes on after an interruption inside the list the service says it
// is in. For a song autoplay added after that list it says the same, and a
// play that asks a list for a song it does not hold is taken without a word
// and starts the list from its top (aria.fm-o92y). So the liked songs are
// asked first, and for any other list the song that starts is compared with
// the one asked for, which is then played by itself. Autoplay goes on after
// it as after any list.

// resumeCheck is a resume whose song has not started yet.
type resumeCheck struct {
	uri, name string
	opts      webapi.PlayOptions
	at        time.Time
}

// resumeCheckFor is how long after a resume a song that starts is still its
// answer.
const resumeCheckFor = 15 * time.Second

// resumeSong issues opts, a resume from resumeOptions.
func (a *App) resumeSong(opts webapi.PlayOptions) error {
	c := &resumeCheck{opts: opts, at: a.now()}
	if opts.ContextURI == "" || opts.Offset == nil || opts.Offset.URI == "" {
		return a.playWithRetry(opts)
	}
	c.uri = opts.Offset.URI
	a.mu.RLock()
	if st := a.lastState; st != nil && st.Item != nil && st.Item.URI == c.uri {
		c.name = st.Item.Name
	}
	liked := a.lastState != nil && a.lastState.Context != nil &&
		a.lastState.Context.Type == "collection" && a.lastState.Context.URI == opts.ContextURI
	a.mu.RUnlock()
	if liked {
		if saved, err := a.api.CheckSavedTracks(a.ctx, []string{trackID(c.uri)}); err == nil && len(saved) == 1 && !saved[0] {
			playbackLog.Info("resume: the song is not among the liked ones, played by itself", "track", c.uri)
			return a.playWithRetry(alone(opts))
		}
	}
	a.mu.Lock()
	a.resumeNext = c
	a.mu.Unlock()
	return a.playWithRetry(opts)
}

// alone is opts with its song and without its list.
func alone(opts webapi.PlayOptions) webapi.PlayOptions {
	return webapi.PlayOptions{URIs: []string{opts.Offset.URI}, PositionMs: opts.PositionMs, DeviceID: opts.DeviceID}
}

// takeResumeLocked makes the resume being issued, if this play is one, the
// one to check; any other play ends that. Caller holds mu.
func (a *App) takeResumeLocked() { a.resuming, a.resumeNext = a.resumeNext, nil }

// noteLoadedName keeps what the player calls the song it has.
func (a *App) noteLoadedName(payload string) {
	var p struct{ Track, Name string }
	if json.Unmarshal([]byte(payload), &p) != nil {
		return
	}
	a.mu.Lock()
	a.loadedTrack, a.loadedName = p.Track, p.Name
	a.mu.Unlock()
}

// checkResumed plays the song a resume asked for by itself when another one
// began in its place. The service may name a song by the id it has in the
// listener's country, so one of the same name is the same.
func (a *App) checkResumed(payload string) {
	var p playerPositionPayload
	if json.Unmarshal([]byte(payload), &p) != nil || p.Track == "" {
		return
	}
	a.mu.Lock()
	c := a.resuming
	a.resuming = nil
	same := c == nil || p.Track == c.uri || c.name != "" && a.loadedTrack == p.Track && a.loadedName == c.name
	late := c != nil && a.now().Sub(c.at) > resumeCheckFor
	a.mu.Unlock()
	if same || late {
		return
	}
	playbackLog.Warn("resume: the list started another song, the one asked for is played by itself",
		"asked", c.uri, "started", p.Track, "list", c.opts.ContextURI)
	work.Go(playbackLog, "resumeAlone", func() {
		opts := alone(c.opts)
		if id := a.deviceID(); id != "" {
			opts.DeviceID = id
		}
		if err := a.playWithRetry(opts); err != nil {
			playbackLog.Warn("resume: the song by itself", "err", err)
		}
	})
}
