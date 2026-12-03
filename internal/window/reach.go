package window

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// lib/reachability.ts: what the top strip and the now-playing bar show
// during a connectivity outage, kept pure so it can be asserted
// (aria.fm-o8dt, aria.fm-a8t).
//
// session:state tracks the librespot session, which can stay connected for
// minutes after the network is gone. The backend reports reachability as a
// second axis (app/reachability.go). "The backend cannot reach Spotify" is
// not "the librespot session dropped"; nothing blanks and nothing unmounts;
// a reading that cannot be vouched for says so rather than echoing the last
// thing it heard.

// conn is the two connectivity axes and the one busy flag App.tsx's run()
// holds while a sign-in, sign-out or retry is in flight. It belongs to the
// main thread.
//
// The 0.8.x app also tracked its link to the aria-server process: no
// credential for it (CredentialStage), the process gone, and playback
// carried over from a process that died (aria.fm-hl3n.6, aria.fm-ry1t).
// The backend is in-process now, so none of the three can happen and none
// is kept (aria.fm-i24e.34).
type conn struct {
	reach app.ReachStatePayload
	// attempt, maxAttempts and nextRetryMs are the rest of
	// SessionStatePayload, which the reconnecting strip counts down.
	attempt, maxAttempts int
	nextRetryMs          int64
	// stateSince is when the session lifecycle last changed, which the
	// connecting and reconnecting strips are revealed after; retrySince is
	// when nextRetryMs last changed, which the countdown runs from. The two
	// are separate because useDelayedFlag keys on the state and Countdown
	// on the number, so a fresh attempt restarts the clock but not the
	// reveal.
	stateSince, retrySince time.Time
	// busy is App.tsx's: a sign-in, sign-out or retry in flight.
	busy bool
}

// The strips ConnectionBanner can show, in the severity order stripKind
// returns them in; "" is no strip at all.
const (
	stripReconnecting = "reconnecting"
	stripDisconnected = "disconnected"
	stripConnecting   = "connecting"
	stripUnreachable  = "unreachable"
)

// stripKind is which strip wins. revealedConnecting and revealedReconnecting
// carry ConnectionBanner's delays for the session states, so a fast bring-up
// or reconnect never flashes; the unreachable strip is deliberately not
// delayed, since the backend already waits 10s against a ~15s budget from
// the cable. Session states describe a link that is actually down, so they
// come first.
func stripKind(session string, reach app.ReachState, revealedConnecting, revealedReconnecting bool) string {
	switch {
	case session == string(app.SessionDisconnected):
		return stripDisconnected
	case session == string(app.SessionReconnecting) && revealedReconnecting:
		return stripReconnecting
	case session == string(app.SessionConnecting) && revealedConnecting:
		return stripConnecting
	case reach == app.ReachLost:
		return stripUnreachable
	}
	return ""
}

// stripIsUnambiguous is whether the backend can be reporting an outage at
// the same time as a session state that also describes one. It only polls
// while the session is connected, so a lost reading beside any other state
// would mean both axes describe one event.
func stripIsUnambiguous(session string, reach app.ReachState) bool {
	if reach != app.ReachLost {
		return true
	}
	return session == string(app.SessionConnected)
}

// reachAgeMs is how long ago Spotify last answered; known is false when it
// never has.
func reachAgeMs(reach app.ReachStatePayload, now time.Time) (ms int64, known bool) {
	if reach.LastOKUnixMs == 0 {
		return 0, false
	}
	return max(0, now.UnixMilli()-reach.LastOKUnixMs), true
}

// reachBannerLabel is the sentence on the strip, verbatim, as the 0.8.x app
// had it: the outage harness that classified by matching it went with that
// app (aria.fm-i24e.4), but a rebuilt one would match the same line. It
// says "retrying" because the backend is, every two seconds; a retry button
// would offer what is already happening.
func reachBannerLabel(ageMs int64, known bool) string {
	if !known {
		return "Can't reach Spotify — retrying."
	}
	return "Can't reach Spotify — retrying. Last response " + fmtAge(ageMs) + " ago."
}

// fmtAge renders an age in whole seconds under a minute, then m/s.
func fmtAge(ms int64) string {
	total := ms / 1000
	if total < 60 {
		return fmt.Sprintf("%ds", total)
	}
	m, s := total/60, total%60
	if s == 0 {
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%dm %ds", m, s)
}

// === the transport reading ===

// transportMode is what the transport is allowed to do (aria.fm-o8dt):
//
//	live  — the backend reaches Spotify; everything works.
//	stale — the backend cannot reach Spotify. The track stays; the
//	        position is withheld, since it was last confirmed earlier.
type transportMode string

const (
	transportLive  transportMode = "live"
	transportStale transportMode = "stale"
)

// transportFor reads the mode off reachability.
func transportFor(reachLost bool) transportMode {
	if reachLost {
		return transportStale
	}
	return transportLive
}

// unvouchedTime is what the elapsed-time readout shows when it cannot be
// vouched for.
const unvouchedTime = "--:--"

// progressReading is the elapsed position, or nothing when nothing can vouch
// for it. Staleness comes from the backend rather than frame timing, so
// there is no freshness window to tune; displayMs is still returned, as
// lastKnown, a name no caller can read as the present tense.
func progressReading(displayMs int, t transportMode) (ms, lastKnown int, vouched bool) {
	vouched = t != transportStale
	if vouched {
		ms = displayMs
	}
	return ms, displayMs, vouched
}

// progressTitle is the tooltip on the withheld readout. It names the last
// confirmed position: the value is not wrong, merely not current.
func progressTitle(lastKnownMs int, ageMs int64, known bool, fmtMs func(int) string) string {
	at := fmtMs(lastKnownMs)
	if !known {
		return "Position unconfirmed — last known " + at
	}
	return "Position unconfirmed for " + fmtAge(ageMs) + " — last known " + at
}

// transportMode is the shell's reading of reachability.
func (s *Shell) transportMode() transportMode {
	return transportFor(s.conn.reach.State == app.ReachLost)
}

// parked is NowPlayingBar's: every control that needs a player with this
// track loaded.
func (s *Shell) parked() bool { return s.transportMode() != transportLive }

// positionReadout is the bar's elapsed/duration. Withheld, it goes italic
// and dimmer, and names the last confirmed position in its tooltip
// (aria.fm-a8t, aria.fm-tebo).
func (s *Shell) positionReadout(c *ui.Context, t *types.Track) {
	k := &s.k
	ms, lastKnown, vouched := progressReading(s.st.positionMs(c.Now()), s.transportMode())
	label, ink := fmtTime(ms), theme.WithAlpha(k.MutedForeground, 0.8)
	if !vouched {
		label, ink = unvouchedTime, theme.WithAlpha(k.MutedForeground, 0.45)
	}
	readout := label + " / " + fmtTime(t.DurationMs)
	s.rig.readout(readout)
	el := text10.on(ui.Text(c, readout).Font(fontMono)).
		FontFeatures("tnum").TextColor(ink).Margin(0, 4, 0, 0).SingleLine()
	if !vouched {
		// App.tsx passes no age here, so the tooltip names the position
		// alone rather than how long it has gone unconfirmed.
		el.Italic().Tooltip(progressTitle(lastKnown, 0, false, fmtTime))
	}
}

// retryConnect asks the backend to reconnect now, under the busy flag
// (App.tsx's handleRetryConnect).
func (s *Shell) retryConnect() { s.runBusy("retry-connect", s.b.RetryConnect) }

// runBusy is App.tsx's run(): the one busy flag every stage, dialog and
// strip disables itself with, and a bare toast for the failure.
func (s *Shell) runBusy(name string, fn func() error) {
	s.conn.busy = true
	s.do(name, "", func() error {
		err := fn()
		s.update(func() { s.conn.busy = false })
		return err
	})
}
