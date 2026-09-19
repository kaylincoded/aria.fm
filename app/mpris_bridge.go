package app

import (
	"errors"
	"log"
	"strings"

	"aria.fm/internal/mpris"
	"aria.fm/internal/nowplaying"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"

	"github.com/godbus/dbus/v5"
)

// MPRIS and macOS Now Playing: the OS-level media surfaces, and the
// translation between their vocabulary and Aria's. The state mapping itself
// lives in mpris_state.go, which is where its tests point; this file is the
// wiring that owns the servers and pushes to them.
//
// Split out of app.go by aria.fm-q2w8. Moved verbatim.

// startMPRIS brings up the MPRIS D-Bus service so the desktop environment
// can control Aria via media keys / Bluetooth play buttons / lockscreen
// widgets. Linux-only; failure is logged and non-fatal — the rest of Aria
// works fine without MPRIS (no D-Bus session, headless test envs, etc).
func (a *App) startMPRIS() {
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
		// Window lifecycle is owned by the Electron shell now; the Go core has
		// no handle to the window, so MPRIS Raise/Quit are no-ops. They were
		// already inert here — the aria-server path always passed nil for the
		// Wails app/window.
		Raise: func() {},
		Quit:  func() {},
	}

	server, err := mpris.NewServer("aria", "aria.fm", mpris.State{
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
		log.Printf("mpris: disabled (%v)", err)
		return
	}
	a.mpris = server
	log.Println("mpris: D-Bus service published as org.mpris.MediaPlayer2.aria")
}

// RunNowPlaying brings up the macOS Now Playing surface (MPNowPlayingInfoCenter
// widget + MPRemoteCommandCenter media keys) and BLOCKS, pumping its run loop.
// It MUST be called on the process's main thread — MediaPlayer and
// TransformProcessType are main-thread-only (bead aria.fm-npm). cmd/aria-server
// hands over the main thread after starting the HTTP server in a goroutine.
//
// On non-darwin the stub's NewServer errors; this logs "disabled" and then
// blocks forever so main() still parks on it uniformly. The command callbacks
// reuse the same App actions MPRIS drives.
func (a *App) RunNowPlaying() {
	cbs := nowplaying.Callbacks{
		Play:       func() { go a.runQuietBackground(a.Resume) },
		Pause:      func() { go a.runQuietBackground(a.Pause) },
		TogglePlay: func() { go a.runQuietBackground(a.togglePlayback) },
		Next:       func() { go a.runQuietBackground(a.Next) },
		Previous:   func() { go a.runQuietBackground(a.Previous) },
		Seek: func(micros int64) {
			ms := int(micros / 1000)
			if ms < 0 {
				ms = 0
			}
			go a.runQuietBackground(func() error { return a.Seek(ms) })
		},
	}
	server, err := nowplaying.NewServer("aria.fm", cbs)
	if err != nil {
		// Non-darwin (or setup failure): park the main thread so the process
		// and its HTTP goroutine stay alive, but unpark on Shutdown (a.cancel)
		// so signal-driven shutdown still exits cleanly.
		log.Printf("nowplaying: disabled (%v)", err)
		<-a.ctx.Done()
		return
	}
	a.nowplaying.Store(server)
	log.Println("nowplaying: macOS Now Playing + remote commands active")
	server.Run() // blocks on the main thread until Shutdown → Close
}

// pushMPRISState translates the latest Spotify playback snapshot into
// MPRIS State and pushes it. No-op when the server failed to start.
func (a *App) pushMPRISState(ps *types.PlaybackState) {
	// Every code path that refreshes MPRIS also refreshes macOS Now Playing.
	// Do it before the MPRIS nil-guard: on darwin a.mpris is always nil
	// (MPRIS is linux-only), so anything after the guard never runs there.
	a.pushNowPlayingState(ps)
	if a.mpris == nil {
		return
	}
	a.mpris.UpdateState(mprisStateFor(ps, a.GetLocalVolume()))
}

// pushNowPlayingState translates the latest Spotify playback snapshot into
// the macOS Now Playing surface. No-op when disabled (non-darwin, or setup
// failed). Mirrors pushMPRISState's translation.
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
// for the next 2s poll. Reuses the rest of lastState for metadata.
func (a *App) pushMPRISFromLocal(playing bool) {
	// Either media surface (MPRIS on linux, Now Playing on darwin) wants the
	// fast local update; pushMPRISState fans out to both.
	if a.mpris == nil && a.nowplaying.Load() == nil {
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

// runQuietBackground invokes a transport method off the main goroutine.
// Errors are logged but not surfaced — MPRIS clients don't expect rich
// error UX and the user's next emitLoop tick will reconcile anyway.
func (a *App) runQuietBackground(fn func() error) {
	if err := fn(); err != nil {
		if !errors.Is(err, webapi.ErrNoActiveDevice) {
			log.Printf("mpris: transport: %v", err)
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

// === Wails-callable methods ===
