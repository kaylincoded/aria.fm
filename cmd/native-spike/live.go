package main

import (
	"fmt"
	"log"
	"log/slog"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"aria.fm/app"
	"aria.fm/internal/audio"
	"aria.fm/internal/cache"
	"aria.fm/internal/imgproxy"
	"aria.fm/internal/librespot"
	"aria.fm/internal/secretstore"
	"aria.fm/internal/settings"
	"aria.fm/internal/updater"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
	"aria.fm/provider/spotify"
	"aria.fm/sdk/host"
	"aria.fm/sdk/manifest"
)

// linkedSigner is cmd/aria-server's: the fingerprint of aria-fm-release.pub,
// which official linked providers are bound to.
const linkedSigner = "sha256:477280596d2ec0723fe539f395ada2831bfcf9920d09a01475049a36e5ac3a7d"

// openApp builds app.App as cmd/aria-server does, minus the HTTP server, the
// WebSocket hub and the shell watchdog: in a native window App's events go
// straight to the view, in-process.
func openApp() (*app.App, *imgproxy.Service, error) {
	// Before the cdylib starts threads of its own (aria.fm-0in3). Unix only;
	// the spike is a Linux and macOS build.
	signal.Ignore(syscall.SIGPIPE)

	official := map[string]string{spotify.ID: linkedSigner}
	bindings, _, err := manifest.NewBindings(official, nil)
	if err != nil {
		return nil, nil, err
	}
	registry, err := host.NewRegistry(host.Config{Bindings: bindings, Secrets: secretstore.Keyring{}, Log: slog.Default()})
	if err != nil {
		return nil, nil, err
	}
	var sp *spotify.Provider
	reg := spotify.Registration(linkedSigner)
	newSpotify := reg.New
	reg.New = func(svc host.Services) (any, error) {
		v, err := newSpotify(svc)
		sp, _ = v.(*spotify.Provider)
		return v, err
	}
	spH, err := registry.Register(reg)
	if err != nil {
		return nil, nil, fmt.Errorf("register %s: %w", spotify.ID, err)
	}

	authMgr, sessionAuthMgr := sp.WebAPI, sp.Session
	var lrs *librespot.Session
	if s, err := librespot.Open(); err != nil {
		log.Printf("native: librespot.Open: %v", err)
	} else {
		lrs = s
	}
	var out *audio.Player
	if p, err := audio.New(); err != nil {
		log.Printf("native: audio.New: %v", err)
	} else {
		out = p
	}
	cacheRoot, err := cache.Resolve()
	if err != nil {
		cacheRoot = ""
	}
	store, err := settings.NewStore("")
	if err != nil {
		store = nil
	}
	a := app.New(authMgr, sessionAuthMgr, webapi.New(authMgr), lrs, out, cacheRoot, store)
	if signIn, ok := spH.Auth(); ok {
		app.ConnectSignIn(a, signIn, sp.Credentials)
	}
	// Cover art comes through imgproxy's disk cache, fetching only from the
	// hosts the providers declare (aria.fm-9mnj); the sweeper caps it, at
	// startup and every few hours (aria.fm-92k).
	var domains []string
	for _, prov := range registry.All() {
		for _, d := range prov.Manifest.GetNetworkDomains() {
			if !slices.Contains(domains, d) {
				domains = append(domains, d)
			}
		}
	}
	images := imgproxy.New(cacheRoot, domains)
	images.StartSweeper(make(chan struct{}), imgproxy.DefaultMaxBytes)
	return a, images, nil
}

// loadLive fills the sidebar's diagnostics and the Library's first page,
// beside the main thread.
func loadLive(a *app.App, s *shell, update func(func())) {
	go func() {
		ss := a.GetSessionState()
		acct := account{
			signedIn: a.IsSignedIn(),
			session:  string(ss.State),
			version:  a.GetVersion(),
		}
		if cs := a.GetCacheStats(); cs.Enabled {
			acct.cacheUsed, acct.cacheCap = cs.UsedBytes, cs.LimitBytes
		}
		// reach:state is emitted only on change, so seed the second axis
		// too or the strip would wait for the next poll (aria.fm-o8dt).
		reach := a.GetReachState()
		at := time.Now()
		update(func() {
			s.acct = acct
			s.conn.reach = reach
			s.applySession(ss, at)
		})
	}()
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
	go func() {
		if q, err := a.GetQueue(); err == nil && q != nil {
			update(func() { s.queued = q.Queued; s.setQueue(q) })
		}
		if seed := a.ActiveRadioSeed(); seed != "" {
			update(func() { s.radioOn, s.radioSeed = true, seed })
		}
	}()
	// Seeded from what the backend last heard, not a fresh Web API call:
	// playback:state is emitted only on a change (aria.fm-31dr).
	go func() {
		if ps, err := a.CurrentPlaybackSnapshot(); err == nil && ps != nil {
			at := time.Now()
			update(func() { s.seedPlayback(ps, at) })
		}
	}()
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
			if t := e.s.st.track; t != nil && e.s.pendingPlayURI == t.URI {
				e.s.pendingPlayURI = ""
			}
		})
	case "player:paused", "player:playing", "player:stopped":
		// The player's own word, at once; the next polls wait on it
		// (nowPlaying.apply). Stopped is paused to the bar: playback ended
		// out from under the app (a dropped session) and the backend froze
		// it as paused (aria.fm-2ve), which, landing inside the window
		// player:playing opened, the bar would otherwise ignore.
		playing := event == "player:playing"
		at := time.Now()
		e.update(func() { e.s.st.playerEvent(playing, at) })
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
			e.update(func() {
				if !e.s.st.dragging {
					e.s.st.volume = float64(v)
				}
			})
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
