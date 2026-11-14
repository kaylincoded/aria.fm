package liveproof

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

func TestConditionsMatchTheLinesTheAppWrites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rig.jsonl")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	clock := time.UnixMilli(1000)
	s := NewSink(f, func() time.Time { return clock })
	s.Event("session:state", app.SessionStatePayload{State: app.SessionConnecting})
	clock = clock.Add(time.Second)
	s.Event("session:state", app.SessionStatePayload{State: app.SessionConnected})
	clock = clock.Add(time.Second)
	s.Event("playback:state", &types.PlaybackState{IsPlaying: false})
	clock = clock.Add(time.Second)
	s.Event("playback:state", &types.PlaybackState{IsPlaying: true})
	s.Event("reach:state", app.ReachStatePayload{State: app.ReachLost})
	s.Event("volume:local", 0)
	s.Command(clock, Cmd{Name: "pause"})
	s.Sample(clock, UI{Lyrics: &LyricsView{State: "loading"}})
	clock = clock.Add(time.Second)
	s.Sample(clock, UI{Lyrics: &LyricsView{State: "lines", Lines: 4}})
	s.Event("session:state", app.SessionStatePayload{State: app.SessionReconnecting, Attempt: 1})
	_ = f.Close()

	cases := []struct {
		cond  string
		since int64
		at    int64
	}{
		{"connected", 0, 2000},
		{"playing", 0, 4000},
		{"lost", 0, 4000},
		{"down", 0, 5000},
		{"cmd:pause", 0, 4000},
		{"lyrics", 0, 5000},
		{"volume:0", 0, 4000},
		{"event:reach:state", 0, 4000},
	}
	for _, tc := range cases {
		c, err := ParseCond(tc.cond)
		if err != nil {
			t.Fatal(err)
		}
		l, err := Await(path, c, tc.since, time.Second)
		if err != nil || l.T != tc.at {
			t.Errorf("%s: line at %d (%v), want %d", tc.cond, l.T, err, tc.at)
		}
	}
	c, _ := ParseCond("connected")
	if _, err := Await(path, c, 2001, 300*time.Millisecond); err == nil {
		t.Error("since was ignored: a connected line before it matched")
	}
	for _, bad := range []string{"cmd:", "volume:x", "nope"} {
		if _, err := ParseCond(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

// The run script starts waiting before the app has created the file, and
// the app writes a line at a time.
func TestAwaitFollowsAFileThatIsStillBeingWritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rig.jsonl")
	go func() {
		time.Sleep(300 * time.Millisecond)
		f, _ := os.Create(path)
		_, _ = f.WriteString(`{"t":5,"k":"cmd","cmd":{"na`)
		_ = f.Sync()
		time.Sleep(300 * time.Millisecond)
		_, _ = f.WriteString(`me":"next","ms":1}}` + "\n")
		_ = f.Close()
	}()
	c, _ := ParseCond("cmd:next")
	if l, err := Await(path, c, 0, 5*time.Second); err != nil || l.T != 5 {
		t.Fatalf("line %+v err %v", l, err)
	}
}
