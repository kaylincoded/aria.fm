package window

import (
	"context"
	"errors"
	"time"

	"github.com/egoist/mygo"

	"aria.fm/internal/nowplaying"
)

// The system's Now Playing surface on macOS: the Control Center and menu
// bar entry, and the media keys and headset buttons that come with it
// (aria.fm-i24e.19.12). The Electron releases' sidecar ran it from its own
// main thread with a run loop of its own; the native app is a normal
// AppKit app, so MyGo's NowPlaying does it: the remote commands are
// registered on the main thread and AppKit's loop delivers them.
//
// internal/nowplaying decides what to show and when; this file is the
// adapter between it and MyGo. Linux keeps internal/mpris, which MyGo's
// own MPRIS would duplicate, so only macOS gets a module (systemNowPlaying).

// mediaModule is the part of mygo.NowPlaying used here.
type mediaModule interface {
	Set(info mygo.NowPlayingInfo)
	SetPlayback(state mygo.PlaybackState, position time.Duration)
	Clear()
	OnCommand(fn func(cmd mygo.MediaCommand, position time.Duration)) (off func())
}

// nowPlayingApp is the part of app.App this needs.
type nowPlayingApp interface {
	NowPlayingCallbacks() nowplaying.Callbacks
	AttachNowPlaying(p *nowplaying.Presenter)
}

// mediaCommands are the controls the system offers: what the 0.8.x
// sidecar enabled on MPRemoteCommandCenter (play, pause, their toggle, next,
// previous, the scrubber). MyGo adds the toggle to play and pause itself
// and withholds the scrubber from a track with no duration.
const mediaCommands = mygo.MediaPlay | mygo.MediaPause | mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek

// startNowPlaying connects the app to the system's surface: commands from
// m go to the app's transport, and the app's playback goes to m. With no
// module (every platform but macOS) it does nothing. Call it before
// App.Startup, so the first snapshot is shown.
func startNowPlaying(a nowPlayingApp, m mediaModule, fetch nowplaying.Fetch) {
	if m == nil {
		return
	}
	cbs := a.NowPlayingCallbacks()
	// On the main thread; every callback hands off and returns.
	m.OnCommand(func(cmd mygo.MediaCommand, position time.Duration) { dispatchMedia(cbs, cmd, position) })
	a.AttachNowPlaying(nowplaying.New(mediaCenter{m}, fetch))
}

// dispatchMedia sends one command of the media keys or the system's
// controls to the transport. MyGo has already turned the play/pause key
// into Play or Pause from the state it was last given.
func dispatchMedia(cbs nowplaying.Callbacks, cmd mygo.MediaCommand, position time.Duration) {
	call := func(fn func()) {
		if fn != nil {
			fn()
		}
	}
	switch cmd {
	case mygo.MediaPlay:
		call(cbs.Play)
	case mygo.MediaPause, mygo.MediaStop:
		// Stop isn't offered; a controller that sends it anyway means
		// "stop the sound", and the player's only stop is a pause.
		call(cbs.Pause)
	case mygo.MediaNext:
		call(cbs.Next)
	case mygo.MediaPrevious:
		call(cbs.Previous)
	case mygo.MediaSeek:
		if cbs.Seek != nil {
			cbs.Seek(position.Microseconds())
		}
	}
}

// mediaCenter is nowplaying.Center on MyGo's module.
type mediaCenter struct{ m mediaModule }

func (c mediaCenter) Set(info nowplaying.Info) {
	c.m.Set(mygo.NowPlayingInfo{
		Title: info.Title, Artist: info.Artist, Album: info.Album,
		Artwork:  info.Artwork,
		Duration: info.Duration, Position: info.Position,
		State:    playbackState(info.Status),
		Commands: mediaCommands,
	})
}

func (c mediaCenter) SetPlayback(status nowplaying.Status, position time.Duration) {
	c.m.SetPlayback(playbackState(status), position)
}

func (c mediaCenter) Clear() { c.m.Clear() }

func playbackState(s nowplaying.Status) mygo.PlaybackState {
	switch s {
	case nowplaying.StatusPlaying:
		return mygo.PlaybackPlaying
	case nowplaying.StatusPaused:
		return mygo.PlaybackPaused
	}
	return mygo.PlaybackStopped
}

// coverFetch is the presenter's cover loader: the shell's own (the image
// cache, then the CDN directly), so Now Playing costs no second download
// of a cover the bar already shows.
func (a *artwork) coverFetch(_ context.Context, url string) ([]byte, error) {
	if data := a.bytes(url); data != nil {
		return data, nil
	}
	return nil, errors.New("the cover could not be loaded")
}
