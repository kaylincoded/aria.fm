//go:build !windows

package discord

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// fakeDiscord is the desktop client's side of the IPC socket.
type fakeDiscord struct {
	t      *testing.T
	path   string
	ln     net.Listener
	reject bool

	mu         sync.Mutex
	handshakes []map[string]any
	activities []map[string]any // each SET_ACTIVITY's args
	conns      []net.Conn
}

func startFake(t *testing.T, dir string) *fakeDiscord {
	t.Helper()
	f := &fakeDiscord{t: t, path: filepath.Join(dir, "discord-ipc-0")}
	f.listen()
	t.Cleanup(f.stop)
	return f
}

func (f *fakeDiscord) listen() {
	ln, err := net.Listen("unix", f.path)
	if err != nil {
		f.t.Fatal(err)
	}
	f.ln = ln
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			f.mu.Lock()
			f.conns = append(f.conns, c)
			f.mu.Unlock()
			go f.serve(c)
		}
	}()
}

// stop is Discord quitting: the socket goes and so do its connections.
func (f *fakeDiscord) stop() {
	_ = f.ln.Close()
	f.mu.Lock()
	for _, c := range f.conns {
		_ = c.Close()
	}
	f.conns = nil
	f.mu.Unlock()
	_ = os.Remove(f.path)
}

func (f *fakeDiscord) serve(c net.Conn) {
	defer func() { _ = c.Close() }()
	for {
		op, body, err := readFrame(c)
		if err != nil {
			return
		}
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		switch op {
		case opHandshake:
			f.mu.Lock()
			f.handshakes = append(f.handshakes, m)
			f.mu.Unlock()
			if f.reject {
				_ = writeFrame(c, opClose, map[string]any{"code": 4000, "message": "Invalid Client ID"})
				return
			}
			_ = writeFrame(c, opFrame, map[string]any{"cmd": "DISPATCH", "evt": "READY",
				"data": map[string]any{"v": 1, "user": map[string]any{"id": "1", "username": "lis", "global_name": "Listener"}}})
		case opFrame:
			if m["cmd"] == "SET_ACTIVITY" {
				args, _ := m["args"].(map[string]any)
				f.mu.Lock()
				f.activities = append(f.activities, args)
				f.mu.Unlock()
				_ = writeFrame(c, opFrame, map[string]any{"cmd": "SET_ACTIVITY", "evt": nil, "nonce": m["nonce"], "data": args["activity"]})
			}
		}
	}
}

func (f *fakeDiscord) sets() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.activities...)
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func newTestPresence(dir string) *Presence {
	p := NewPresence("12345")
	p.PID = 4242
	p.Dial = func() (io.ReadWriteCloser, error) { return dialIn([]string{dir}) }
	p.MinInterval = 0
	p.RetryEvery = 20 * time.Millisecond
	p.RefreshEvery = time.Hour
	return p
}

func shortDir(t *testing.T) string {
	// A Unix socket path must stay under ~100 bytes; t.TempDir can exceed it.
	d, err := os.MkdirTemp("", "dipc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(d) })
	return d
}

func TestHandshakeAndActivity(t *testing.T) {
	dir := shortDir(t)
	f := startFake(t, dir)
	p := newTestPresence(dir)
	p.SetEnabled(true)
	now := time.UnixMilli(1_700_000_000_000)
	p.Set(Listening("Song", "Artist A, Artist B", "Album", "https://img.example/cover.jpg", 200_000, 50_000, now))
	p.Start()
	defer p.Stop()

	eventually(t, "the activity", func() bool { return len(f.sets()) == 1 })
	f.mu.Lock()
	hs := f.handshakes[0]
	f.mu.Unlock()
	if hs["v"] != float64(1) || hs["client_id"] != "12345" {
		t.Fatalf("handshake %v", hs)
	}
	if st := p.Status(); st.State != Showing || st.User != "Listener" {
		t.Fatalf("status %+v", st)
	}
	args := f.sets()[0]
	if args["pid"] != float64(4242) {
		t.Fatalf("pid %v", args["pid"])
	}
	a, _ := args["activity"].(map[string]any)
	ts, _ := a["timestamps"].(map[string]any)
	assets, _ := a["assets"].(map[string]any)
	if a["type"] != float64(2) || a["details"] != "Song" || a["state"] != "Artist A, Artist B" {
		t.Fatalf("activity %v", a)
	}
	if ts["start"] != float64(1_700_000_000_000-50_000) || ts["end"] != float64(1_700_000_000_000-50_000+200_000) {
		t.Fatalf("timestamps %v", ts)
	}
	if assets["large_image"] != "https://img.example/cover.jpg" || assets["large_text"] != "Album" {
		t.Fatalf("assets %v", assets)
	}
}

func TestPauseClearsAndSeekUpdates(t *testing.T) {
	dir := shortDir(t)
	f := startFake(t, dir)
	p := newTestPresence(dir)
	p.SetEnabled(true)
	now := time.Now()
	p.Set(Listening("Song", "Artist", "Album", "https://img/c.jpg", 200_000, 10_000, now))
	p.Start()
	defer p.Stop()
	eventually(t, "the activity", func() bool { return len(f.sets()) == 1 })

	// The next poll, two seconds on, says the same: nothing is sent.
	p.Set(Listening("Song", "Artist", "Album", "https://img/c.jpg", 200_000, 12_000, now.Add(2*time.Second)))
	time.Sleep(50 * time.Millisecond)
	if n := len(f.sets()); n != 1 {
		t.Fatalf("an unchanged activity was sent again: %d sets", n)
	}
	// A seek forward a minute moves the bar.
	p.Set(Listening("Song", "Artist", "Album", "https://img/c.jpg", 200_000, 72_000, now.Add(2*time.Second)))
	eventually(t, "the seek", func() bool { return len(f.sets()) == 2 })

	// Paused: cleared, with no activity in the args.
	p.Set(nil)
	eventually(t, "the clear", func() bool { return len(f.sets()) == 3 })
	if _, has := f.sets()[2]["activity"]; has {
		t.Fatalf("a pause sent an activity: %v", f.sets()[2])
	}
}

func TestStopClearsOnQuit(t *testing.T) {
	dir := shortDir(t)
	f := startFake(t, dir)
	p := newTestPresence(dir)
	p.SetEnabled(true)
	p.Set(Listening("Song", "Artist", "", "", 200_000, 0, time.Now()))
	p.Start()
	eventually(t, "the activity", func() bool { return len(f.sets()) == 1 })
	p.Stop()
	if sets := f.sets(); len(sets) != 2 || sets[1]["activity"] != nil {
		t.Fatalf("quitting did not clear the activity: %v", sets)
	}
}

func TestTurningOffClears(t *testing.T) {
	dir := shortDir(t)
	f := startFake(t, dir)
	p := newTestPresence(dir)
	p.SetEnabled(true)
	p.Set(Listening("Song", "Artist", "", "", 200_000, 0, time.Now()))
	p.Start()
	defer p.Stop()
	eventually(t, "the activity", func() bool { return len(f.sets()) == 1 })
	p.SetEnabled(false)
	eventually(t, "the clear", func() bool { return len(f.sets()) == 2 })
	eventually(t, "the off state", func() bool { return p.Status().State == Off })
}

func TestReconnectsWhenDiscordStartsLater(t *testing.T) {
	dir := shortDir(t)
	p := newTestPresence(dir)
	p.SetEnabled(true)
	p.Set(Listening("Song", "Artist", "", "", 200_000, 0, time.Now()))
	p.Start()
	defer p.Stop()
	eventually(t, "waiting for Discord", func() bool { return p.Status().State == Waiting })

	f := startFake(t, dir) // Discord opens
	eventually(t, "the activity after Discord opened", func() bool { return len(f.sets()) == 1 })

	// Discord quits and comes back: the next change finds the connection
	// gone and connects again.
	f.stop()
	f2 := startFake(t, dir)
	p.Set(Listening("Other", "Artist", "", "", 200_000, 0, time.Now()))
	eventually(t, "the activity after Discord restarted", func() bool { return len(f2.sets()) >= 1 })
	if st := p.Status(); st.State != Showing {
		t.Fatalf("status %+v", st)
	}
}

func TestRefusedApplication(t *testing.T) {
	dir := shortDir(t)
	f := startFake(t, dir)
	f.reject = true
	p := newTestPresence(dir)
	p.SetEnabled(true)
	p.Start()
	defer p.Stop()
	eventually(t, "the refusal", func() bool { return p.Status().State == Refused })
}

func TestUpdatesAreCoalesced(t *testing.T) {
	dir := shortDir(t)
	f := startFake(t, dir)
	p := newTestPresence(dir)
	p.MinInterval = 300 * time.Millisecond
	p.SetEnabled(true)
	p.Set(Listening("One", "Artist", "", "", 200_000, 0, time.Now()))
	p.Start()
	defer p.Stop()
	eventually(t, "the first", func() bool { return len(f.sets()) == 1 })
	for _, title := range []string{"Two", "Three", "Four"} {
		p.Set(Listening(title, "Artist", "", "", 200_000, 0, time.Now()))
		time.Sleep(20 * time.Millisecond)
	}
	eventually(t, "the latest", func() bool { return len(f.sets()) >= 2 })
	time.Sleep(400 * time.Millisecond)
	sets := f.sets()
	if len(sets) != 2 {
		t.Fatalf("three quick changes sent %d updates, want the latest alone", len(sets)-1)
	}
	if a := sets[1]["activity"].(map[string]any); a["details"] != "Four" {
		t.Fatalf("the update sent was %v, want the latest", a["details"])
	}
}

func TestFieldLimits(t *testing.T) {
	if field("X") != "X " {
		t.Error("a one-character field is not padded to Discord's minimum of two")
	}
	long := ""
	for range 200 {
		long += "é"
	}
	if n := len([]rune(field(long))); n != 128 {
		t.Errorf("a long field is %d characters, want 128", n)
	}
}

func TestClientIDFromEnvironment(t *testing.T) {
	t.Setenv("ARIA_DISCORD_CLIENT_ID", "")
	if _, ok := ClientID(); ok {
		t.Fatal("a build with no application says it has one")
	}
	t.Setenv("ARIA_DISCORD_CLIENT_ID", "99")
	if id, ok := ClientID(); !ok || id != "99" {
		t.Fatalf("ClientID() = %q %v", id, ok)
	}
}

func TestNoSocketIsNotRunning(t *testing.T) {
	if _, err := dialIn([]string{shortDir(t)}); !errors.Is(err, errNoDiscord) {
		t.Fatalf("dialIn on an empty dir: %v", err)
	}
}
