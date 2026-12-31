package soloist

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"aria.fm/internal/logx"
)

var log = logx.Area("soloist")

// exitExpired is the program's exit code for a build past its 90 days.
const exitExpired = 10

// ErrInUse is another Soloist running on the same data, such as one left by
// an aria.fm that was killed.
var ErrInUse = errors.New("soloist: another one is running here")

// ErrKey is text that cannot be a key.
var ErrKey = errors.New("soloist: that is not a key")

// ErrKeyRefused is a first sign-in that failed, most likely for the key. The
// program saves any text and starts with it: a wrong one shows only once
// someone picks it.
var ErrKeyRefused = errors.New("soloist: it could not sign in with this key")

// ErrSignIn is a sign-in that failed with a key that has worked. A lost
// connection does it too, and starting again cures that
// (issue 51 in its repository); the program itself never tries again.
var ErrSignIn = errors.New("soloist: it could not sign in again")

// What the program prints of its sign-in. Its events don't say that one
// failed. Older ones end signInFailed's line in other words.
const (
	signInFailed = "login failed: make sure"
	neverPaired  = "waiting for login"
	hasSignedIn  = "logged in as"
)

// ValidKey is whether key could be one: the service does not say what they
// look like, so only what cannot be is refused.
func ValidKey(key string) bool {
	return key != "" && len(key) <= 4096 && strings.IndexFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }) < 0
}

// SaveKey gives the program the listener's key, which it keeps with its
// data. It goes in on standard input: an argument shows in the process list.
// The program does not check it; a wrong one shows when it signs in.
func (h Home) SaveKey(ctx context.Context, b Build, key string) error {
	key = strings.TrimSpace(key)
	if !ValidKey(key) {
		return ErrKey
	}
	if err := os.MkdirAll(h.data(), 0o700); err != nil {
		return fmt.Errorf("soloist: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, h.path(b), "setup-api-key", "--data-dir", h.data())
	hideWindow(cmd)
	cmd.Stdin = strings.NewReader(key + "\n")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("soloist: save the key: %w", err)
	}
	return nil
}

// Forget stops nothing, and removes the key, the sign-in and the device id.
func (h Home) Forget() error { return os.RemoveAll(h.data()) }

// Status is what a running Soloist says of itself.
type Status struct {
	// SignedIn is false until someone picks it once in the service's own
	// app, on the same network and account.
	SignedIn bool
	// Active is whether it is the device that plays. It takes a volume only
	// while it is.
	Active bool
	Volume int

	State       State
	Track, Name string
	// PositionMs is where Track was at AtMs, in Unix time, going on from
	// there at Speed: 0 while it is paused or loading.
	PositionMs int
	AtMs       int64
	Speed      float64
}

// Position is where Track is at now.
func (s Status) Position(now time.Time) int {
	if s.Speed <= 0 || s.AtMs == 0 {
		return s.PositionMs
	}
	return s.PositionMs + int(float64(max(now.UnixMilli()-s.AtMs, 0))*s.Speed)
}

// State is what it is doing with Track, in its own words.
type State string

const (
	Playing   State = "playing"
	Paused    State = "paused"
	Buffering State = "buffering"
	// Idle is nothing loaded, as at the end of a list.
	Idle State = "idle"
)

// Player is a running Soloist.
type Player struct {
	// DeviceID is its id among the account's Connect devices.
	DeviceID string

	exe, data string
	pid       int
	volumes   volumes
	done      chan struct{}
	err       error
	stop      context.CancelFunc
}

// Device is p.DeviceID.
func (p *Player) Device() string { return p.DeviceID }

// Options is how Start has it play.
type Options struct {
	// Route is where its audio goes, nil for straight to the speakers.
	Route *Route
	// Loudness is what it evens songs out to: "off", "quiet", "normal" or
	// "loud". It keeps the last one it was given, which "" leaves.
	Loudness string
}

// Start runs b as the Connect device name until ctx ends or Stop. onStatus
// hears each change, from a goroutine of its own.
func (h Home) Start(ctx context.Context, b Build, name string, o Options, onStatus func(Status)) (*Player, error) {
	if err := os.MkdirAll(h.data(), 0o700); err != nil {
		return nil, fmt.Errorf("soloist: %w", err)
	}
	ctx, stop := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, h.path(b),
		"--device-name", name, "--integrator-name", "aria.fm",
		"--data-dir", h.data(), "--cache-dir", filepath.Join(h.Root, "cache"), "--cache-size", "512",
		"--ws", "127.0.0.1:0")
	if o.Loudness != "" {
		cmd.Args = append(cmd.Args, "--volume-normalization", o.Loudness)
	}
	o.Route.take(cmd)
	hideWindow(cmd)
	cmd.Cancel = func() error { return interrupt(cmd.Process) }
	cmd.WaitDelay = 3 * time.Second
	out := &tail{onFail: stop}
	cmd.Stdout, cmd.Stderr = out, out
	if err := startOwned(cmd); err != nil {
		stop()
		return nil, fmt.Errorf("soloist: %w", err)
	}

	o.Route.follow(cmd.Process.Pid)
	p := &Player{volumes: volumes{on: runtime.GOOS == "darwin"}, exe: h.path(b), data: h.data(), pid: cmd.Process.Pid, done: make(chan struct{}), stop: stop}
	go func() {
		err := cmd.Wait()
		o.Route.follow(0)
		switch asked := ctx.Err() != nil; {
		case out.failed() != nil:
			p.err = out.failed()
		case asked:
			p.err = nil
		case cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == exitExpired:
			p.err = ErrExpired
		case strings.Contains(out.String(), "another session is running"):
			p.err = ErrInUse
		default:
			p.err = fmt.Errorf("soloist: stopped by itself (%v): %s", err, out.String())
		}
		stop()
		close(p.done)
	}()

	for deadline := time.Now().Add(15 * time.Second); ; {
		// The files may be another run's, so they count once the program
		// has put its own number there.
		if h.read("soloist.pid") == strconv.Itoa(cmd.Process.Pid) && h.read("ws.port") != "" {
			if p.DeviceID = h.read(".device_id"); p.DeviceID != "" {
				break
			}
		}
		select {
		case <-p.done:
			return nil, p.err
		case <-time.After(50 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			p.Stop()
			return nil, errors.New("soloist: started and never became ready")
		}
	}
	go h.watch(ctx, b, func(s Status) {
		own := s.Volume
		s.Volume = p.volumes.listeners(own)
		if p.volumes.on && own > 0 && own < macLowest {
			// Turned down to where it is silent, by somebody who did not ask
			// for silence.
			go func() { _ = p.SetVolume(s.Volume) }()
		}
		onStatus(s)
	})
	return p, nil
}

// Stop ends it and returns once it has gone.
func (p *Player) Stop() { p.stop(); <-p.done }

// Done closes when it has gone, and Err then says why: nil when it was
// stopped, ErrExpired, ErrKeyRefused, ErrSignIn, or how it failed.
func (p *Player) Done() <-chan struct{} { return p.done }

func (p *Player) Err() error { <-p.done; return p.err }

// read is what one of the program's small files says, "" when it is not there.
func (h Home) read(name string) string {
	raw, err := os.ReadFile(filepath.Join(h.data(), name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// watch follows the program's events with its own ctl command, and starts
// that again if it ends first.
func (h Home) watch(ctx context.Context, b Build, onStatus func(Status)) {
	var last Status
	told := false
	for ctx.Err() == nil {
		cmd := exec.CommandContext(ctx, h.path(b), "ctl", "trace", "--data-dir", h.data())
		hideWindow(cmd)
		out, err := cmd.StdoutPipe()
		if err == nil {
			err = startOwned(cmd)
		}
		if err != nil {
			log.Warn("cannot follow the player", "err", err)
		} else {
			readStatus(out, func(s Status) {
				if !told || s != last {
					last, told = s, true
					onStatus(s)
				}
			})
			_ = cmd.Wait()
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

// readStatus reads ctl trace's lines, a time and an event each, and hands on
// what they add up to. It begins with where things stand.
func readStatus(r io.Reader, on func(Status)) {
	type item struct {
		URI         string `json:"uri"`
		Decorations struct {
			Identity struct {
				Name string `json:"name"`
			} `json:"identity"`
		} `json:"decorations"`
	}
	var s Status
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 4<<20)
	for lines.Scan() {
		_, event, ok := strings.Cut(lines.Text(), " ")
		if !ok || !strings.HasPrefix(event, "{") {
			continue
		}
		// Each event has some of these; what it leaves out has not changed.
		var e struct {
			Type     string `json:"type"`
			LoggedIn *bool  `json:"logged_in"`
			IsActive *bool  `json:"is_active"`
			Volume   *int   `json:"volume"`
			Status   *State `json:"status"`
			Item     *item  `json:"item"`
			Position *struct {
				Ms    int     `json:"position_ms"`
				At    int64   `json:"timestamp_ms"`
				Speed float64 `json:"speed"`
			} `json:"position"`
		}
		if json.Unmarshal([]byte(event), &e) != nil {
			continue
		}
		switch e.Type {
		case "auth_state", "playback_state", "playback_changed", "track_changed", "position_sync", "volume_changed", "device_changed":
		default:
			continue
		}
		set(&s.SignedIn, e.LoggedIn)
		set(&s.Active, e.IsActive)
		set(&s.Volume, e.Volume)
		set(&s.State, e.Status)
		if e.Item != nil {
			if e.Item.URI != s.Track {
				s.PositionMs, s.AtMs, s.Speed = 0, 0, 0
			}
			s.Track, s.Name = e.Item.URI, e.Item.Decorations.Identity.Name
		}
		if e.Position != nil {
			s.PositionMs, s.AtMs, s.Speed = e.Position.Ms, e.Position.At, e.Position.Speed
		}
		on(s)
	}
	// A line too long ends the scan; the program must not block on it.
	_, _ = io.Copy(io.Discard, r)
}

func set[T any](to *T, from *T) {
	if from != nil {
		*to = *from
	}
}

// The transport. Each returns once the program has taken the command.

func (p *Player) Play() error               { return p.ctl("play") }
func (p *Player) Pause() error              { return p.ctl("pause") }
func (p *Player) Next() error               { return p.ctl("next") }
func (p *Player) Prev() error               { return p.ctl("prev") }
func (p *Player) Seek(positionMs int) error { return p.ctl("seek", strconv.Itoa(max(positionMs, 0))) }
func (p *Player) SetVolume(percent int) error {
	return p.ctl("volume", strconv.Itoa(p.volumes.own(percent)))
}

// Activate makes it the device that plays, silently.
func (p *Player) Activate() error { return p.ctl("activate") }

func (p *Player) ctl(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.exe, append(append([]string{"ctl"}, args...), "--data-dir", p.data)...)
	hideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("soloist: %s: %w: %.200s", args[0], err, strings.TrimSpace(string(out)))
	}
	return nil
}

// tail keeps the end of what the program prints, for the reason it stopped.
type tail struct {
	mu sync.Mutex
	b  []byte
	// unpaired is that it began with no sign-in to go on with, signedIn that
	// it has had one since, fail how one went wrong, and onFail is called
	// then.
	unpaired, signedIn bool
	fail               error
	onFail             func()
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if n := len(t.b) - 2048; n > 0 {
		t.b = append(t.b[:0], t.b[n:]...)
	}
	said := string(t.b)
	t.unpaired = t.unpaired || strings.Contains(said, neverPaired)
	t.signedIn = t.signedIn || strings.Contains(said, hasSignedIn)
	if t.fail == nil && strings.Contains(said, signInFailed) {
		t.fail = ErrSignIn
		if t.unpaired && !t.signedIn {
			t.fail = ErrKeyRefused
		}
		t.onFail()
	}
	return len(p), nil
}

func (t *tail) failed() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.fail
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.b))
}

func interrupt(p *os.Process) error {
	if runtime.GOOS == "windows" {
		return p.Kill()
	}
	return p.Signal(os.Interrupt)
}
