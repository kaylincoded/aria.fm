package app

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"aria.fm/internal/nowplaying"
	"aria.fm/pkg/types"
)

// centerLog is a nowplaying.Center that writes down what it is told.
type centerLog struct {
	mu    sync.Mutex
	calls []string
	info  nowplaying.Info
}

func (c *centerLog) Set(info nowplaying.Info) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.info = info
	c.calls = append(c.calls, fmt.Sprintf("set %s status=%d", info.Title, info.Status))
}

func (c *centerLog) SetPlayback(s nowplaying.Status, _ time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, fmt.Sprintf("playback status=%d", s))
}

func (c *centerLog) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, "clear")
}

// The App keeps the system's Now Playing surface current once one is
// attached (aria.fm-i24e.19.12). Nothing attached one: the only code that
// made the macOS surface was RunNowPlaying, which the native app never
// called, so every push stopped at a nil pointer and macOS had no Now
// Playing entry and no media keys.
func TestNowPlayingFollowsPlayback(t *testing.T) {
	a := &App{}
	a.lastState = &types.PlaybackState{
		IsPlaying:  true,
		ProgressMs: 42_000,
		Item: &types.Track{
			Name:       "Pale Moonlight",
			DurationMs: 220_000,
			Artists:    []types.Artist{{Name: "Dayseeker"}, {Name: "Seneca"}},
			Album:      types.Album{Name: "Dark Sun"},
		},
	}
	c := &centerLog{}
	// Attaching shows what is already playing, without waiting for a poll.
	a.AttachNowPlaying(nowplaying.New(c, nil))
	want := nowplaying.Info{
		Title: "Pale Moonlight", Artist: "Dayseeker, Seneca", Album: "Dark Sun",
		Duration: 220 * time.Second, Position: 42 * time.Second, Status: nowplaying.StatusPlaying,
	}
	if !reflect.DeepEqual(c.info, want) {
		t.Fatalf("the system was shown\n  %+v\nwant\n  %+v", c.info, want)
	}

	// A local pause reaches it at once (the player's own event, ahead of
	// the next poll), and so does playback ending.
	a.pushMPRISFromLocal(false)
	a.pushMPRISState(nil)
	wantCalls := []string{
		fmt.Sprintf("set Pale Moonlight status=%d", nowplaying.StatusPlaying),
		fmt.Sprintf("playback status=%d", nowplaying.StatusPaused),
		"clear",
	}
	if !reflect.DeepEqual(c.calls, wantCalls) {
		t.Errorf("calls = %q, want %q", c.calls, wantCalls)
	}
}

// With nothing attached (every platform but macOS) a push is a no-op, not
// a nil dereference.
func TestNowPlayingWithNothingAttached(t *testing.T) {
	a := &App{}
	a.pushNowPlayingState(&types.PlaybackState{IsPlaying: true, Item: &types.Track{Name: "x"}})
	a.pushNowPlayingState(nil)
	a.pushMPRISFromLocal(true)
}

// Every control the system offers has an action behind it.
func TestNowPlayingCallbacksAreAllWired(t *testing.T) {
	cbs := (&App{}).NowPlayingCallbacks()
	v := reflect.ValueOf(cbs)
	for i := range v.NumField() {
		if v.Field(i).IsNil() {
			t.Errorf("Callbacks.%s is nil", v.Type().Field(i).Name)
		}
	}
}
