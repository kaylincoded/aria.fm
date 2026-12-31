package window

import (
	"encoding/json"
	"reflect"
	"strconv"
	"time"

	"github.com/pkg/browser"

	"aria.fm/app"
	"aria.fm/internal/work"
)

// The window's side of App's events (aria.fm-supe.5): what each event
// does, in one list, listenAll, the way Laravel lists its listeners. A
// listener takes the event's own type, so nothing is asserted out of an
// any; it runs on the main thread, through update, with the time the
// event arrived.
//
// An event with no listener is logged at debug and dropped. Most of the
// player library's events are like that on purpose: App acts on them
// itself (reconnects, credentials, track changes), and the window learns
// the outcome from the event App emits after.

// listener is one event's handler, as the table holds it.
type listener func(e *emitter, ev app.Event, at time.Time)

// listenerTable is App's typed events by type, and the player library's
// pass-through events (app.PlayerReported) by name.
type listenerTable struct {
	byType map[reflect.Type]listener
	byName map[string]listener
}

// on registers fn for events of type E.
func on[E app.Event](t listenerTable, fn func(e *emitter, ev E, at time.Time)) {
	t.byType[reflect.TypeFor[E]()] = func(e *emitter, ev app.Event, at time.Time) { fn(e, ev.(E), at) }
}

// onPlayer registers fn for the player library's events with these names.
func onPlayer(t listenerTable, fn func(e *emitter, ev app.PlayerReported, at time.Time), names ...string) {
	for _, n := range names {
		t.byName[n] = func(e *emitter, ev app.Event, at time.Time) { fn(e, ev.(app.PlayerReported), at) }
	}
}

// windowListeners is listenAll's table, built once.
var windowListeners = listenAll()

// emitter is app.Emitter delivering App's events to the window's main
// thread, to the listener the table has for each.
type emitter struct {
	update func(func())
	s      *Shell
	a      *app.App
}

func (e *emitter) Emit(ev app.Event) {
	var fn listener
	if p, ok := ev.(app.PlayerReported); ok {
		fn = windowListeners.byName[p.Name]
	} else {
		fn = windowListeners.byType[reflect.TypeOf(ev)]
	}
	if fn == nil {
		uiLog.Debug("no window listener", "event", ev.EventName())
		return
	}
	at := time.Now()
	// The event changes Shell state: the revision after it shows it, whatever
	// update the emitter was given (aria.fm-gt8g).
	e.update(func() {
		fn(e, ev, at)
		e.s.touch()
	})
}

// listenAll is every event the window acts on, and what it does.
func listenAll() listenerTable {
	t := listenerTable{byType: map[reflect.Type]listener{}, byName: map[string]listener{}}

	on(t, func(e *emitter, ev app.PlaybackChanged, at time.Time) {
		e.s.st.apply(ev.State, at)
		e.s.syncGlide(at)
		e.s.settlePendingPlay()
	})
	// The player's own word, at once; the next polls wait on it
	// (nowPlaying.apply). Stopped is paused to the bar: playback ended out
	// from under the app (a dropped session) and the backend froze it as
	// paused (aria.fm-2ve), which, landing inside the window player:playing
	// opened, the bar would otherwise ignore.
	onPlayer(t, func(e *emitter, ev app.PlayerReported, at time.Time) {
		e.s.st.playerEvent(ev.Name == "player:playing", at)
		e.s.syncGlide(at)
	}, "player:paused", "player:playing", "player:stopped")
	on(t, func(e *emitter, ev app.SessionChanged, at time.Time) {
		e.s.applySession(ev.SessionStatePayload, at)
		e.s.acct.signedIn = e.a.IsSignedIn()
	})
	// A song marked explicit was moved off, with explicit content off; and
	// the player library could not play one (aria.fm-0hrx.14).
	on(t, func(e *emitter, ev app.ExplicitSkipped, _ time.Time) {
		e.s.sayBlocked(ev.Track.Name, blockedExplicit)
	})
	onPlayer(t, func(e *emitter, ev app.PlayerReported, _ time.Time) {
		e.s.st.loadSettled()
		e.s.playerUnavailable(ev.Data)
	}, "player:unavailable")
	// The player is loading a song: the bar shows it loading until the
	// player plays it or gives up, however the polls read (aria.fm-a3xu).
	onPlayer(t, func(e *emitter, ev app.PlayerReported, at time.Time) {
		var p struct {
			Kind, Track string
			PositionMs  string `json:"position_ms"`
		}
		if json.Unmarshal([]byte(ev.Data), &p) != nil || p.Track == "" {
			return
		}
		from, err := strconv.Atoi(p.PositionMs)
		switch {
		case p.Kind == "loading":
			e.s.st.playerLoading(p.Track, from, at)
		case p.Kind == "seeked" && err == nil:
			// A seek from anywhere, and Previous starting the song again,
			// which says nothing else (aria.fm-dpa4.1).
			e.s.st.playerSeeked(p.Track, from, at)
		default:
			return
		}
		e.s.syncGlide(at)
	}, "player:other")
	// A press on Next or Previous went to a song the player does not have
	// yet: it shows loading from the press, its clock held at the start
	// (aria.fm-dpa4.1).
	on(t, func(e *emitter, ev app.SkipShown, at time.Time) {
		e.s.st.playerLoading(ev.URI, 0, at)
		e.s.syncGlide(at)
	})
	// The service holds audio keys back, or no longer: a load waiting says so at
	// once (aria.fm-dpa4.8).
	on(t, func(e *emitter, _ app.SkipPressed, _ time.Time) {
		e.s.st.presses++
	})
	on(t, func(e *emitter, ev app.KeysHeld, _ time.Time) {
		e.s.st.keyHeld = ev.Held
	})
	// Song after song would not load, so App paused instead of letting the
	// library skip on through the list (aria.fm-onez).
	on(t, func(e *emitter, _ app.PlaybackHeld, _ time.Time) {
		s := e.s
		s.toastAction("Spotify isn't loading songs right now, so playback paused.", toastInfo, "warn",
			"Check for outages", func() {
				openLink(outageStatusURL)
				// Only once the outage page has been looked at: the first
				// thing someone whose music stopped needs is one obvious
				// step (docs/bug-reports.md, aria.fm-gxdu.5).
				s.toastAction("Spotify looks fine?", toastInfo, "warn",
					"Report a problem", func() { s.openReport("playback") })
			})
	})
	// This account gets no sound here. Its other devices still do, and
	// aria.fm still controls them (aria.fm-c7r6).
	on(t, func(e *emitter, ev app.AccountRefused, _ time.Time) {
		s := e.s
		switch {
		case ev.Soloist && (!ev.Asked || ev.Played):
			// A press on play wants music, whatever was said to it before
			// (aria.fm-hlxw.11).
			if !soloistSetup(s).open {
				s.openSoloist()
			}
			return
		case ev.Soloist:
			s.toastAction(refusedMessage, toastInfo, "warn", "Set up Soloist", s.openSoloist)
			return
		}
		s.toastAction(refusedMessage, toastInfo, "warn", "Choose a device", func() { s.devicesOpen = true })
	})
	on(t, func(e *emitter, ev app.SignInStepped, _ time.Time) { clientIDSetup(e.s).done = ev.Done })
	on(t, func(e *emitter, ev app.SoloistChanged, _ time.Time) { e.s.soloistMoved(ev.SoloistState) })
	// A play was written to the history: what shows it reads it again
	// (aria.fm-wl67.26).
	on(t, func(e *emitter, _ app.PlayRecorded, _ time.Time) {
		e.s.recorded++
	})
	// A scrobbling service or the Discord presence moved: Preferences
	// reads the status again behind the one it shows (aria.fm-becq).
	on(t, func(e *emitter, _ app.IntegrationsChanged, _ time.Time) {
		e.s.refreshIntegrations()
	})
	on(t, func(e *emitter, ev app.ReachChanged, _ time.Time) {
		e.s.conn.reach = ev.ReachStatePayload
	})
	// Refresh on session bring-up so the readout shows the warm-cache size
	// from the previous run.
	onPlayer(t, func(e *emitter, _ app.PlayerReported, _ time.Time) {
		e.s.refreshCache()
	}, "connect:connected")
	// The refresh token is dead (revoked, or a password change). Drop to
	// the sign-in stage and say so — retrying cannot recover it.
	on(t, func(e *emitter, ev app.SessionRevoked, _ time.Time) {
		msg := "Session expired — please sign in again."
		if ev.Message != "" {
			msg = ev.Message
		}
		e.s.acct.signedIn = false
		e.s.toast(msg, toastError, "")
	})
	// ConnectionBanner covers the transient states; toast only when idle or
	// connected, where the error is genuinely unexpected.
	onPlayer(t, func(e *emitter, ev app.PlayerReported, _ time.Time) {
		if cur := e.s.acct.session; cur != "" && cur != "idle" && cur != "connected" {
			return
		}
		msg := ev.Data
		if msg == "" {
			msg = "connect error"
		}
		e.s.toast(msg, toastError, "")
	}, "connect:error")
	// Auto-check-on-launch found a newer release. An unobtrusive nudge; the
	// install itself lives in Preferences ▸ About.
	on(t, func(e *emitter, ev app.UpdateAvailable, _ time.Time) {
		v := ""
		if ev.Info != nil && ev.Info.Version != "" {
			v = ev.Info.Version + " "
		}
		e.s.toast("Update "+v+"available — Preferences ▸ About", toastInfo, "")
	})
	on(t, func(e *emitter, ev app.QueueChanged, _ time.Time) {
		e.s.queued = 0
		if ev.Queue != nil {
			e.s.queued = ev.Queue.Queued
		}
		// The queue panel shows the snapshot itself, not just its count.
		e.s.setQueue(ev.Queue)
	})
	on(t, func(e *emitter, ev app.RadioStarted, _ time.Time) {
		e.s.radioOn, e.s.radioSeed = true, ev.Seed
	})
	on(t, func(e *emitter, _ app.RadioStopped, _ time.Time) {
		e.s.radioOn, e.s.radioSeed = false, ""
	})
	on(t, func(e *emitter, ev app.AutoplayStarted, _ time.Time) {
		e.s.autoplayOn, e.s.autoplayName = true, ev.Name
	})
	on(t, func(e *emitter, _ app.AutoplayStopped, _ time.Time) {
		e.s.autoplayOn, e.s.autoplayName = false, ""
	})
	on(t, func(e *emitter, ev app.VolumeChanged, at time.Time) {
		e.s.takeVolume(ev.Percent, at)
	})
	// Where the sound is when it is not here (aria.fm-0hrx.5).
	on(t, func(e *emitter, ev app.PlayingElsewhere, _ time.Time) {
		e.s.setElsewhere(ev.Device)
	})
	return t
}

// outageStatusURL is where the held-playback toast sends the listener to see
// whether the service is down for everyone (aria.fm-onez).
const outageStatusURL = "https://downdetector.com/status/spotify/"

// openLink opens u in the system browser, beside the main thread: xdg-open
// can block until the browser exits. A variable so tests see what opened.
var openLink = func(u string) {
	work.Go(uiLog, "open link", func() {
		if err := browser.OpenURL(u); err != nil {
			uiLog.Warn("open link", "url", u, "err", err)
		}
	})
}

// refusedMessage is for an account that gets no sound here: whose doing it
// is, and what still works.
const refusedMessage = "Spotify doesn't let this account play music in aria.fm. You can still use aria.fm to control Spotify on another device."
