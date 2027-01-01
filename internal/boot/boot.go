// Package boot wires app.App to its provider, the playback session, the
// audio output, the caches and settings, as every in-process host of the app
// needs it: the window (cmd/aria.fm) and the perf gate (cmd/perf-harness).
package boot

import (
	"aria.fm/internal/logx"
	"aria.fm/internal/profile"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"

	"aria.fm/app"
	"aria.fm/internal/audio"
	"aria.fm/internal/cache"
	"aria.fm/internal/history"
	"aria.fm/internal/imgproxy"
	"aria.fm/internal/librespot"
	"aria.fm/internal/secretstore"
	"aria.fm/internal/settings"
	"aria.fm/internal/webapi"
	"aria.fm/provider/spotify"
	"aria.fm/sdk/host"
	"aria.fm/sdk/manifest"
)

// linkedSigner is the fingerprint of aria-fm-release.pub, which official
// linked providers are bound to.
const linkedSigner = "sha256:477280596d2ec0723fe539f395ada2831bfcf9920d09a01475049a36e5ac3a7d"

// Open builds app.App with its provider registry, playback session, audio
// output, caches and settings, and returns it with the cover-art service.
// The caller installs an emitter for App's events and calls Startup.
// cmd/aria.fm and cmd/perf-harness both open it here, so the harness
// measures the app the window runs (aria.fm-i24e.8).
func Open() (*app.App, *imgproxy.Service, error) {
	if err := profile.Check(os.Getenv(profile.Env)); err != nil {
		return nil, nil, err
	}
	// Before the cdylib starts threads of its own (aria.fm-0in3). A no-op on
	// Windows, which raises no SIGPIPE.
	signal.Ignore(syscall.SIGPIPE)

	official := map[string]string{spotify.ID: linkedSigner}
	bindings, _, err := manifest.NewBindings(official, nil)
	if err != nil {
		return nil, nil, err
	}
	registry, err := host.NewRegistry(host.Config{Bindings: bindings, Secrets: secretstore.Keyring{}, Log: logx.Area("provider")})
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
	// webapi.New takes a source that can't renew without a word, and then a
	// refused token stays in use (aria.fm-kw5t.6).
	var _ webapi.TokenRenewer = authMgr
	var lrs *librespot.Session
	if s, err := librespot.Open(); err != nil {
		bootLog.Error("librespot.Open", "err", err)
	} else {
		lrs = s
	}
	var out *audio.Player
	if p, err := audio.New(); err != nil {
		bootLog.Error("audio.New", "err", err)
	} else {
		out = p
	}
	cacheRoot, err := cache.Resolve()
	if err != nil {
		cacheRoot = ""
	}
	a := app.New(authMgr, sessionAuthMgr, webapi.New(authMgr), lrs, out, cacheRoot, openSettings(""))
	if signIn, ok := spH.Auth(); ok {
		app.ConnectSignIn(a, signIn, sp.Credentials)
	}
	connectHistory(a)
	connectIntegrations(a)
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

// openSettings is the settings store, which always exists: a settings.json
// that does not load is set aside and the app starts from the defaults,
// where a nil store took it down at every launch (aria.fm-i24e.19.13). The
// window tells the user what happened, from App.SettingsRecovery.
func openSettings(configDir string) *settings.Store {
	store := settings.Open(configDir)
	if rec := store.Recovery(); rec != nil {
		switch {
		case rec.MovedTo != "":
			bootLog.Warn("settings unreadable; kept aside, starting from the defaults", "err", rec.Err, "kept_as", rec.MovedTo)
		case rec.Unreadable:
			bootLog.Warn("settings unreadable and could not be moved aside, so left untouched; settings are not saved this run", "err", rec.Err)
		default:
			bootLog.Warn("settings are not saved this run", "err", rec.Err)
		}
	}
	return store
}

// connectHistory opens the listener's play log and hands it to the app
// (aria.fm-wl67.13). Without one the app runs as it did before and records
// nothing, and says so here.
//
// ARIA_HISTORY=off records nothing, and ARIA_HISTORY=<file> keeps the log
// in that file: a rig or a development build plays tracks nobody chose to
// listen to, and those do not belong in the listener's own history.
func connectHistory(a *app.App) {
	path := os.Getenv("ARIA_HISTORY")
	if path == "off" {
		bootLog.Info("history: ARIA_HISTORY=off; plays are not recorded")
		return
	}
	if path == "" {
		p, err := history.DefaultPath()
		if err != nil {
			bootLog.Warn("history: no data directory; plays are not recorded", "err", err)
			return
		}
		path = p
	}
	h, err := history.Open(path)
	if err != nil {
		bootLog.Warn("history: could not open the play log; plays are not recorded", "path", path, "err", err)
		return
	}
	app.ConnectHistory(a, h, webapi.ProviderID)
}

// connectIntegrations sets up scrobbling and the Discord presence
// (aria.fm-becq, aria.fm-o7x6), their outboxes beside the play log. A run
// with its own play log (ARIA_HISTORY) is a rig or a development build
// playing tracks nobody chose: it sends no scrobbles unless
// ARIA_SCROBBLE=on says to.
func connectIntegrations(a *app.App) {
	dir := ""
	if p, err := history.DefaultPath(); err == nil {
		dir = filepath.Dir(p)
	}
	custom := os.Getenv("ARIA_HISTORY")
	if custom != "" && custom != "off" {
		dir = filepath.Dir(custom)
	}
	if dir == "" {
		bootLog.Warn("integrations: no data directory; plays waiting to send are kept in memory only")
	}
	scrobbling := custom == "" || os.Getenv("ARIA_SCROBBLE") == "on"
	if !scrobbling {
		bootLog.Info("integrations: ARIA_HISTORY is set, so no plays are scrobbled (ARIA_SCROBBLE=on sends them)")
	}
	app.ConnectIntegrations(a, dir, scrobbling)
}
