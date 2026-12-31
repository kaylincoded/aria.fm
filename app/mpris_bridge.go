package app

import (
	"aria.fm/internal/profile"
	"errors"
	"strings"

	"aria.fm/internal/mpris"
	"aria.fm/internal/nowplaying"
	"aria.fm/internal/settings"
	"aria.fm/internal/webapi"
	"aria.fm/internal/work"
	"aria.fm/pkg/types"

	"github.com/godbus/dbus/v5"
)

// MPRIS and macOS Now Playing wiring: owns the MPRIS server, is handed the
// Now Playing presenter, and pushes to both.
// The state mapping lives in mpris_state.go.

// mprisOpen publishes the bridge. A variable so that a test can stand in
// for the session bus.
var mprisOpen = mpris.NewServer

// startMPRIS brings up the MPRIS D-Bus service for media keys and lockscreen
// widgets. Linux-only; failure (no D-Bus session, headless tests) is logged
// and non-fatal. Called with mprisMu held.
func (a *App) startMPRIS() {
	cbs := a.mprisCallbacks()
	server, err := mprisOpen(profile.BusSuffix(), profile.Title(), mpris.State{
		PlaybackStatus: "Stopped",
		LoopStatus:     "None",
		Volume:         1.0,
		CanPlay:        true,
		CanPause:       true,
		CanGoNext:      true,
		CanGoPrevious:  true,
		CanSeek:        true,
	}, cbs)
	if err != nil {
		mprisLog.Info("disabled", "err", err)
		return
	}
	a.mpris = server
	mprisLog.Info("D-Bus service published as org.mpris.MediaPlayer2." + profile.BusSuffix())
}

// mprisCallbacks is what an MPRIS client can ask of the app.
func (a *App) mprisCallbacks() mpris.Callbacks {
	cbs := mpris.Callbacks{
		Play:      func() { go a.runQuietBackground(a.Resume) },
		Pause:     func() { go a.runQuietBackground(a.Pause) },
		PlayPause: func() { go a.runQuietBackground(a.togglePlayback) },
		Stop:      func() { go a.runQuietBackground(a.Pause) },
		Next:      func() { go a.runQuietBackground(a.Next) },
		Previous:  func() { go a.runQuietBackground(a.Previous) },
		Seek: func(offsetMicros int64) {
			a.mu.RLock()
			cur := 0
			if a.lastState != nil {
				cur = a.lastState.ProgressMs
			}
			a.mu.RUnlock()
			next := cur + int(offsetMicros/1000)
			if next < 0 {
				next = 0
			}
			go a.runQuietBackground(func() error { return a.Seek(next) })
		},
		SetPosition: func(_ dbus.ObjectPath, micros int64) {
			ms := int(micros / 1000)
			if ms < 0 {
				ms = 0
			}
			go a.runQuietBackground(func() error { return a.Seek(ms) })
		},
		SetVolume: func(v float64) {
			pct := int(v * 100)
			if pct < 0 {
				pct = 0
			} else if pct > 100 {
				pct = 100
			}
			go a.runQuietBackground(func() error { return a.SetVolume(pct) })
		},
		SetShuffle: func(on bool) {
			go a.runQuietBackground(func() error { return a.SetShuffle(on) })
		},
		SetLoop: func(status string) {
			state := loopStatusToRepeat(status)
			go a.runQuietBackground(func() error { return a.SetRepeat(state) })
		},
		// The host's window (ConnectWindow); nil, and so not offered, where
		// there is none.
		Raise: a.raiseWindow,
		Quit:  a.quitApp,
	}
	return cbs
}

// mediaControlsOn is the listener's choice of showing in the system's media
// controls: on unless the settings say otherwise, and on with no settings.
func (a *App) mediaControlsOn() bool {
	if a.settings == nil {
		return true
	}
	return a.settings.Get().UI.MediaControls
}

// HasMediaControls reports whether this build has a bridge the switch
// turns: the MPRIS one, on Linux. macOS's Now Playing is the window
// toolkit's and stays as it is; Windows has neither.
func (a *App) HasMediaControls() bool { return mpris.Supported }

// SetMediaControls keeps the listener's choice and makes it so at once
// (Preferences ▸ General, aria.fm-0hrx.22).
func (a *App) SetMediaControls(on bool) error {
	if err := a.updateSettings(func(s *settings.Settings) { s.UI.MediaControls = on }); err != nil {
		return err
	}
	a.applyMediaControls(on)
	return nil
}

// applyMediaControls publishes the bridge or takes it down. One coming up
// is told what is playing, so the desktop's panel does not wait for the
// next change to show it; one going down releases its name on the bus, and
// the desktop forgets the player.
func (a *App) applyMediaControls(on bool) {
	a.mu.RLock()
	ps := a.lastState
	a.mu.RUnlock()
	var volume int
	if on {
		volume = a.GetLocalVolume()
	}
	a.mprisMu.Lock()
	defer a.mprisMu.Unlock()
	switch {
	case on && a.mpris == nil:
		a.startMPRIS()
		if a.mpris != nil && ps != nil {
			a.mpris.UpdateState(mprisStateFor(ps, volume))
		}
	case !on && a.mpris != nil:
		_ = a.mpris.Close()
		a.mpris = nil
	}
}

// ConnectWindow gives the app the host's window, for an MPRIS client's
// Raise and Quit: raise brings it to the front, quit ends the app as its own
// Quit does. Call before Startup. A function, not a method, as ConnectSignIn
// is. Both are called off the main thread.
func ConnectWindow(a *App, raise, quit func()) {
	a.raiseWindow, a.quitApp = raise, quit
}

// NowPlayingCallbacks are the transport actions the system's media controls
// drive on macOS (media keys, Control Center, a headset): the same App
// actions MPRIS drives on Linux. They are called on the main thread, so
// each one hands its work to a goroutine and returns.
func (a *App) NowPlayingCallbacks() nowplaying.Callbacks {
	return nowplaying.Callbacks{
		Play:     func() { go a.runQuietBackground(a.Resume) },
		Pause:    func() { go a.runQuietBackground(a.Pause) },
		Next:     func() { go a.runQuietBackground(a.Next) },
		Previous: func() { go a.runQuietBackground(a.Previous) },
		Seek: func(micros int64) {
			ms := int(micros / 1000)
			if ms < 0 {
				ms = 0
			}
			go a.runQuietBackground(func() error { return a.Seek(ms) })
		},
	}
}

// AttachNowPlaying gives the App the system's Now Playing surface to keep
// current, and shows it what is playing now. The window toolkit owns the
// surface, so cmd/aria.fm builds the presenter and hands it over before
// Startup; without one (every platform but macOS) nothing is pushed.
func (a *App) AttachNowPlaying(p *nowplaying.Presenter) {
	a.nowplaying.Store(p)
	a.mu.RLock()
	ps := a.lastState
	a.mu.RUnlock()
	if ps != nil {
		a.pushNowPlayingState(ps)
	}
}

// pushMPRISState translates the latest Spotify playback snapshot into
// MPRIS State and pushes it. No-op when the server failed to start.
func (a *App) pushMPRISState(ps *types.PlaybackState) {
	// Every code path that refreshes MPRIS also refreshes macOS Now Playing.
	// Do it before the MPRIS nil-guard: on darwin a.mpris is always nil
	// (MPRIS is linux-only), so anything after the guard never runs there.
	a.pushNowPlayingState(ps)
	volume := a.GetLocalVolume()
	a.mprisMu.Lock()
	defer a.mprisMu.Unlock()
	if a.mpris == nil {
		return
	}
	a.mpris.UpdateState(mprisStateFor(ps, volume))
}

// pushNowPlayingState translates the latest Spotify playback snapshot into
// the macOS Now Playing surface. No-op when none is attached (non-darwin).
// Mirrors pushMPRISState's translation.
func (a *App) pushNowPlayingState(ps *types.PlaybackState) {
	np := a.nowplaying.Load()
	if np == nil {
		return
	}
	if ps == nil {
		np.Update(nowplaying.State{Status: nowplaying.StatusStopped})
		return
	}
	st := nowplaying.State{
		Status:         nowplaying.StatusPaused,
		DurationMicros: 0,
		PositionMicros: int64(ps.ProgressMs) * 1000,
	}
	if ps.IsPlaying {
		st.Status = nowplaying.StatusPlaying
	}
	if ps.Item != nil {
		artists := make([]string, 0, len(ps.Item.Artists))
		for _, ar := range ps.Item.Artists {
			artists = append(artists, ar.Name)
		}
		st.Title = ps.Item.Name
		st.Album = ps.Item.Album.Name
		st.Artist = strings.Join(artists, ", ")
		st.DurationMicros = int64(ps.Item.DurationMs) * 1000
		if imgs := ps.Item.Album.Images; len(imgs) > 0 {
			st.ArtURL = imgs[0].URL
		}
	}
	np.Update(st)
}

// pushMPRISFromLocal updates MPRIS PlaybackStatus immediately on local
// FFI player events so media-key UIs reflect the change without waiting
// for the next poll. Reuses the rest of lastState for metadata.
func (a *App) pushMPRISFromLocal(playing bool) {
	// Either media surface (MPRIS on linux, Now Playing on darwin) wants the
	// fast local update; pushMPRISState fans out to both.
	a.mprisMu.Lock()
	off := a.mpris == nil
	a.mprisMu.Unlock()
	if off && a.nowplaying.Load() == nil {
		return
	}
	a.mu.RLock()
	ps := a.lastState
	a.mu.RUnlock()
	if ps == nil {
		return
	}
	// Clone shallow so we don't mutate the shared snapshot.
	updated := *ps
	updated.IsPlaying = playing
	a.pushMPRISState(&updated)
}

// togglePlayback is the MPRIS PlayPause receiver. Uses lastState as the
// authoritative current play status (FFI events update it within ~50ms).
func (a *App) togglePlayback() error {
	a.mu.RLock()
	playing := a.lastState != nil && a.lastState.IsPlaying
	a.mu.RUnlock()
	if playing {
		return a.Pause()
	}
	return a.Resume()
}

// runQuietBackground runs a transport method for a media-key caller (which
// launches it in a goroutine) and logs instead of returning the error: the
// next emitLoop tick reconciles state anyway.
func (a *App) runQuietBackground(fn func() error) {
	// Every MPRIS command runs here on its own goroutine: one-shot work
	// (aria.fm-supe.4).
	defer work.Recover(mprisLog, "an MPRIS command")
	if err := fn(); err != nil {
		if !errors.Is(err, webapi.ErrNoActiveDevice) {
			mprisLog.Warn("transport", "err", err)
		}
	}
}

// loopStatusToRepeat maps MPRIS LoopStatus values to Spotify repeat
// states. MPRIS uses "None"/"Track"/"Playlist"; Spotify uses
// "off"/"track"/"context".
func loopStatusToRepeat(s string) string {
	switch s {
	case "Track":
		return "track"
	case "Playlist":
		return "context"
	default:
		return "off"
	}
}

// repeatToLoopStatus is the inverse — used when we push state outward.
func repeatToLoopStatus(s string) string {
	switch s {
	case "track":
		return "Track"
	case "context":
		return "Playlist"
	default:
		return "None"
	}
}
