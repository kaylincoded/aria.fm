package window

import (
	"context"
	"os"
	"time"

	"aria.fm/app"
	"aria.fm/internal/signinproof"
	"aria.fm/internal/tick"
	"aria.fm/pkg/types"
)

// loadLive fills the sidebar's diagnostics and the Library's first page,
// beside the main thread.
func loadLive(ctx context.Context, a *app.App, s *Shell, update func(func())) {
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
	// cacheTimer), until the app quits.
	go tick.Run(ctx, uiLog, tick.Tick{Name: "cache readout", Every: 30 * time.Second, Run: func() { update(s.refreshCache) }})
	// The backend owns the What's New gate; nothing pending means stay
	// silent (aria.fm-7lx1).
	s.pendingWhatsNew()
	s.seedQueue()
	background(func() {
		if seed := a.ActiveRadioSeed(); seed != "" {
			update(func() { s.radioOn, s.radioSeed = true, seed })
		}
	})
	// autoplay:started does not come again for a window opened while its
	// picks play (aria.fm-0hrx.20).
	background(func() {
		if on, name := a.ActiveAutoplay(); on {
			update(func() { s.autoplayOn, s.autoplayName = true, name })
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
func (s *Shell) seedQueue() {
	b := s.b
	background(func() {
		if q, err := b.GetQueue(); err == nil && q != nil {
			s.update(func() { s.queued = q.Queued; s.setQueue(q) })
		}
	})
}

// applySession takes a session:state payload. The lifecycle's own clock
// starts over only when the lifecycle changes, which is what reveals the
// connecting and reconnecting strips; the countdown's restarts whenever the
// backend names a new wait (component_banner.go).
func (s *Shell) applySession(p app.SessionStatePayload, at time.Time) {
	if s.acct.session != string(p.State) {
		s.acct.session, s.conn.stateSince = string(p.State), at
	}
	// A load on a session that went away never settles: the player that
	// would have said so is gone, and the reconnect loads the song anew
	// (resumeAfterReconnect). The bar is not held for it (aria.fm-dpa4.2).
	if p.State != app.SessionConnected {
		s.st.loadSettled()
	}
	if s.conn.nextRetryMs != p.NextRetryInMs {
		s.conn.nextRetryMs, s.conn.retrySince = p.NextRetryInMs, at
	}
	s.conn.attempt, s.conn.maxAttempts = p.Attempt, p.MaxAttempts
	if s.blockedState() != "" {
		// Soloist is no way on for an account without Premium
		// (aria.fm-gwa7). Shut, not skipped: nobody said no to it.
		soloistSetup(s).open = false
	}
}

// seedPlayback is App.tsx's mount-time seed: it never clobbers a live event
// that arrived first (setPlayback(prev => prev ?? ps)), the fresher of the
// two.
func (s *Shell) seedPlayback(ps *types.PlaybackState, at time.Time) {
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
		rigLog.Warn("no event capture", signinproof.EventsEnv, path, "err", err)
		return e
	}
	rigLog.Info("capturing events", "path", path)
	return captureEmitter{e, sink}
}

type captureEmitter struct {
	next app.Emitter
	sink *signinproof.EventSink
}

func (c captureEmitter) Emit(ev app.Event) {
	c.sink.Record(ev.EventName(), ev.Payload())
	c.next.Emit(ev)
}
