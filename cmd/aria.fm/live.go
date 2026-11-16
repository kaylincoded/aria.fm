package main

import (
	"log"
	"os"
	"time"

	"aria.fm/app"
	"aria.fm/internal/signinproof"
	"aria.fm/internal/updater"
	"aria.fm/pkg/types"
)

// loadLive fills the sidebar's diagnostics and the Library's first page,
// beside the main thread.
func loadLive(a *app.App, s *shell, update func(func())) {
	background(func() {
		ss := a.GetSessionState()
		acct := account{
			signedIn: a.IsSignedIn(),
			session:  string(ss.State),
			version:  a.GetVersion(),
		}
		acct.setCache(a.GetCacheStats())
		// reach:state is emitted only on change, so seed the second axis
		// too or the strip would wait for the next poll (aria.fm-o8dt).
		reach := a.GetReachState()
		at := time.Now()
		update(func() {
			s.acct = acct
			s.conn.reach = reach
			s.applySession(ss, at)
		})
	})
	// The readout follows the cache as it fills, every 30s (App.tsx's
	// cacheTimer).
	go func() {
		for range time.Tick(30 * time.Second) {
			update(s.refreshCache)
		}
	}()
	// The backend owns the What's New gate; nothing pending means stay
	// silent (aria.fm-7lx1).
	s.pendingWhatsNew()
	s.seedQueue()
	background(func() {
		if seed := a.ActiveRadioSeed(); seed != "" {
			update(func() { s.radioOn, s.radioSeed = true, seed })
		}
	})
	// Seeded from what the backend last heard, not a fresh Web API call:
	// playback:state is emitted only on a change (aria.fm-31dr).
	background(func() {
		if ps, err := a.CurrentPlaybackSnapshot(); err == nil && ps != nil {
			at := time.Now()
			update(func() { s.seedPlayback(ps, at) })
		}
	})
}

// seedQueue is lib/queueCount's one read at mount, "so a queue built in an
// earlier run shows up before the first queue:state event (which only
// fires on a change)": the bar's badge is right as the window opens. Beside
// the main thread, and only loadLive asks: the fixture the tests draw is
// loaded without it, which is why a fixture frame shows no count where the
// web, given the same fixture, shows its two (aria.fm-i24e.19.47).
func (s *shell) seedQueue() {
	b := s.b
	background(func() {
		if q, err := b.GetQueue(); err == nil && q != nil {
			s.update(func() { s.queued = q.Queued; s.setQueue(q) })
		}
	})
}

// emitter is app.Emitter delivering App's events to the window's main
// thread.
type emitter struct {
	update func(func())
	s      *shell
	a      *app.App
}

func (e *emitter) Emit(event string, data any) {
	switch event {
	case "playback:state":
		ps, _ := data.(*types.PlaybackState)
		at := time.Now()
		e.update(func() {
			e.s.st.apply(ps, at)
			e.s.syncGlide(at)
			e.s.settlePendingPlay()
		})
	case "player:paused", "player:playing", "player:stopped":
		// The player's own word, at once; the next polls wait on it
		// (nowPlaying.apply). Stopped is paused to the bar: playback ended
		// out from under the app (a dropped session) and the backend froze
		// it as paused (aria.fm-2ve), which, landing inside the window
		// player:playing opened, the bar would otherwise ignore.
		playing := event == "player:playing"
		at := time.Now()
		e.update(func() {
			e.s.st.playerEvent(playing, at)
			e.s.syncGlide(at)
		})
	case "session:state":
		if p, ok := data.(app.SessionStatePayload); ok {
			at := time.Now()
			e.update(func() {
				e.s.applySession(p, at)
				e.s.acct.signedIn = e.a.IsSignedIn()
			})
		}
	case "reach:state":
		if p, ok := data.(app.ReachStatePayload); ok {
			e.update(func() { e.s.conn.reach = p })
		}
	case "connect:connected":
		// Refresh on session bring-up so the readout shows the warm-cache
		// size from the previous run.
		e.update(e.s.refreshCache)
	case "connect:revoked":
		// The refresh token is dead (revoked, or a password change). Drop to
		// the sign-in stage and say so — retrying cannot recover it.
		msg := "Session expired — please sign in again."
		if t, ok := data.(string); ok && t != "" {
			msg = t
		}
		e.update(func() {
			e.s.acct.signedIn = false
			e.s.toast(msg, toastError, "")
		})
	case "connect:error":
		// ConnectionBanner covers the transient states; toast only when
		// idle or connected, where the error is genuinely unexpected.
		msg, _ := data.(string)
		e.update(func() {
			if cur := e.s.acct.session; cur != "" && cur != "idle" && cur != "connected" {
				return
			}
			if msg == "" {
				msg = "connect error"
			}
			e.s.toast(msg, toastError, "")
		})
	case "update:available":
		// Auto-check-on-launch found a newer release. An unobtrusive nudge;
		// the install itself lives in Preferences ▸ About.
		v := ""
		if info, ok := data.(*updater.UpdateInfo); ok && info != nil && info.Version != "" {
			v = info.Version + " "
		}
		e.update(func() { e.s.toast("Update "+v+"available — Preferences ▸ About", toastInfo, "") })
	case "queue:state":
		q, _ := data.(*types.Queue)
		e.update(func() {
			e.s.queued = 0
			if q != nil {
				e.s.queued = q.Queued
			}
			// The queue panel shows the snapshot itself, not just its count.
			e.s.setQueue(q)
		})
	case "radio:started":
		seed, _ := data.(string)
		e.update(func() { e.s.radioOn, e.s.radioSeed = true, seed })
	case "radio:stopped":
		e.update(func() { e.s.radioOn, e.s.radioSeed = false, "" })
	case "volume:local":
		if v, ok := data.(int); ok {
			at := time.Now()
			e.update(func() { e.s.takeVolume(v, at) })
		}
	}
}

// applySession takes a session:state payload. The lifecycle's own clock
// starts over only when the lifecycle changes, which is what reveals the
// connecting and reconnecting strips; the countdown's restarts whenever the
// backend names a new wait (banner.go).
func (s *shell) applySession(p app.SessionStatePayload, at time.Time) {
	if s.acct.session != string(p.State) {
		s.acct.session, s.conn.stateSince = string(p.State), at
	}
	if s.conn.nextRetryMs != p.NextRetryInMs {
		s.conn.nextRetryMs, s.conn.retrySince = p.NextRetryInMs, at
	}
	s.conn.attempt, s.conn.maxAttempts = p.Attempt, p.MaxAttempts
}

// seedPlayback is App.tsx's mount-time seed: it never clobbers a live event
// that arrived first (setPlayback(prev => prev ?? ps)), the fresher of the
// two.
func (s *shell) seedPlayback(ps *types.PlaybackState, at time.Time) {
	if s.st.track != nil {
		return
	}
	s.st.apply(ps, at)
}

// withEventCapture also appends every event to $ARIA_EVENTS when it is set:
// the sign-in proof rig's witness of which grant made playback happen
// (signinproof.EventsEnv, aria.fm-i24e.9). Unset, e is used as it is.
func withEventCapture(e app.Emitter) app.Emitter {
	path := os.Getenv(signinproof.EventsEnv)
	if path == "" {
		return e
	}
	sink, err := signinproof.OpenEventSink(path)
	if err != nil {
		log.Printf("native: %s: %v — no event capture", signinproof.EventsEnv, err)
		return e
	}
	log.Printf("native: capturing events to %s", path)
	return captureEmitter{e, sink}
}

type captureEmitter struct {
	next app.Emitter
	sink *signinproof.EventSink
}

func (c captureEmitter) Emit(event string, data any) {
	c.sink.Record(event, data)
	c.next.Emit(event, data)
}
