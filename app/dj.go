// DJ companion lifecycle + settings (aria.fm-f76g).
//
// The DJ is byodj, a separate opt-in daemon. Aria owns exactly two things:
// starting/stopping the process when the toggle flips (and on app
// startup/shutdown), and forwarding knob changes through byodj's own CLI
// (`byodj knob <key> <value>`) so byodj's SQLite config stays behind its
// own schema owner. Disabled means no byodj process exists.

package app

import (
	"encoding/json"
	"fmt"
	"log"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"aria.fm/internal/settings"
)

// djValidVoices mirrors byodj's knob validator; kept small on purpose —
// the roster grows byodj-side first.
var djValidVoices = map[string]bool{"af_heart": true, "af_bella": true, "glados": true}

type djManager struct {
	mu   sync.Mutex
	cmd  *exec.Cmd
	done chan struct{} // closed by the wait goroutine when cmd exits
}

// DJStatus is the shape Preferences renders the DJ tab from.
type DJStatus struct {
	Installed bool   `json:"installed"`
	Running   bool   `json:"running"`
	Command   string `json:"command"`
}

func (a *App) djCommand() []string {
	parts := strings.Fields(a.settings.Get().DJ.Command)
	if len(parts) == 0 {
		return []string{"byodj"}
	}
	return parts
}

// DJGetStatus reports whether the byodj binary resolves and whether the
// managed daemon is currently running.
func (a *App) DJGetStatus() DJStatus {
	parts := a.djCommand()
	_, lookErr := exec.LookPath(parts[0])
	a.dj.mu.Lock()
	running := a.dj.cmd != nil
	a.dj.mu.Unlock()
	return DJStatus{
		Installed: lookErr == nil,
		Running:   running,
		Command:   strings.Join(parts, " "),
	}
}

// SetDJEnabled persists the opt-in flag and reconciles the daemon to it.
func (a *App) SetDJEnabled(on bool) error {
	if err := a.settings.Update(func(s *settings.Settings) {
		s.DJ.Enabled = on
	}); err != nil {
		return err
	}
	if on {
		return a.startDJ()
	}
	a.stopDJ()
	return nil
}

// SetDJCadence persists the break cadence and forwards it to byodj.
func (a *App) SetDJCadence(n int) error {
	if n < 1 || n > 12 {
		return fmt.Errorf("app: invalid dj cadence %d", n)
	}
	if err := a.settings.Update(func(s *settings.Settings) {
		s.DJ.Cadence = n
	}); err != nil {
		return err
	}
	return a.djKnob("cadence", strconv.Itoa(n))
}

// SetDJVoice persists the voice preset and forwards it to byodj.
func (a *App) SetDJVoice(voice string) error {
	if !djValidVoices[voice] {
		return fmt.Errorf("app: invalid dj voice %q", voice)
	}
	if err := a.settings.Update(func(s *settings.Settings) {
		s.DJ.Voice = voice
	}); err != nil {
		return err
	}
	return a.djKnob("voice", voice)
}

// djShowCmd runs a `byodj show <action> [payload]` and returns its JSON
// stdout. The shows CRUD all rides this one bridge (aria.fm-f76g,
// byodj-nok) — byodj owns validation and its own schema.
func (a *App) djShowCmd(action, payload string) (json.RawMessage, error) {
	parts := a.djCommand()
	if _, err := exec.LookPath(parts[0]); err != nil {
		return nil, fmt.Errorf("app: dj command %q not found", parts[0])
	}
	args := append(parts[1:], "show", action)
	if payload != "" {
		args = append(args, payload)
	}
	out, err := exec.Command(parts[0], args...).Output()
	if err != nil {
		return nil, fmt.Errorf("app: byodj show %s: %w", action, err)
	}
	return json.RawMessage(out), nil
}

// djHostCmd mirrors djShowCmd for the host-customization verbs.
func (a *App) djHostCmd(action, payload string) (json.RawMessage, error) {
	parts := a.djCommand()
	if _, err := exec.LookPath(parts[0]); err != nil {
		return nil, fmt.Errorf("app: dj command %q not found", parts[0])
	}
	args := append(parts[1:], "host", action)
	if payload != "" {
		args = append(args, payload)
	}
	out, err := exec.Command(parts[0], args...).Output()
	if err != nil {
		return nil, fmt.Errorf("app: byodj host %s: %w", action, err)
	}
	return json.RawMessage(out), nil
}

// DJListHosts returns the trait vocabulary and each host's plus/minus
// traits (byodj-7hf — traits select authored lines, never write them).
func (a *App) DJListHosts() (json.RawMessage, error) {
	return a.djHostCmd("list", "")
}

// DJSetHostTraits persists {id, plus, minus}; byodj re-takes affected
// station sign-ons in the background.
func (a *App) DJSetHostTraits(payload string) (json.RawMessage, error) {
	return a.djHostCmd("set", payload)
}

// DJListShows returns {active, shows:[...]} — the programming rack.
func (a *App) DJListShows() (json.RawMessage, error) {
	return a.djShowCmd("list", "")
}

// DJSaveShow persists a show document (byodj validates and normalizes).
func (a *App) DJSaveShow(payload string) (json.RawMessage, error) {
	return a.djShowCmd("save", payload)
}

func (a *App) DJDeleteShow(id string) (json.RawMessage, error) {
	return a.djShowCmd("delete", id)
}

// DJStartShow tunes the station into a show; DJStopShow goes off air.
// The daemon reads the change between tracks — no restart involved.
func (a *App) DJStartShow(id string) (json.RawMessage, error) {
	return a.djShowCmd("start", id)
}

func (a *App) DJStopShow() (json.RawMessage, error) {
	return a.djShowCmd("stop", "")
}

// DJAccessToken hands the DJ companion a valid Spotify access token.
// aria does all refreshing (single-flight, aria.fm-8bm) — byodj never
// touches the refresh token. Same local trust boundary as the keyring:
// the /api listener is loopback-only behind the origin guard.
func (a *App) DJAccessToken() (string, error) {
	return a.auth.GetAccessToken(a.ctx)
}

// DJPreviewVoice plays byodj's prerecorded station-ID clip in the given
// voice. Blocks until the clip finishes (first call renders it, ~6s;
// cached after), so the frontend can show a playing state.
func (a *App) DJPreviewVoice(voice string) error {
	if !djValidVoices[voice] {
		return fmt.Errorf("app: invalid dj voice %q", voice)
	}
	parts := a.djCommand()
	if _, err := exec.LookPath(parts[0]); err != nil {
		return fmt.Errorf("app: dj command %q not found", parts[0])
	}
	args := append(parts[1:], "preview", voice)
	out, err := exec.Command(parts[0], args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("app: byodj preview: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// djKnob writes a runtime knob through byodj's CLI. Works whether or not
// the daemon runs; byodj reads knobs between tracks. A missing binary is
// an error only when the feature is enabled — otherwise the setting just
// persists aria-side for later.
func (a *App) djKnob(key, value string) error {
	parts := a.djCommand()
	if _, err := exec.LookPath(parts[0]); err != nil {
		if a.settings.Get().DJ.Enabled {
			return fmt.Errorf("app: dj command %q not found", parts[0])
		}
		return nil
	}
	args := append(parts[1:], "knob", key, value)
	out, err := exec.Command(parts[0], args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("app: byodj knob %s: %v (%s)", key, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// startDJ launches the daemon (idempotent). Knobs are synced first so a
// fresh start comes up with the persisted cadence/voice.
func (a *App) startDJ() error {
	a.dj.mu.Lock()
	defer a.dj.mu.Unlock()
	if a.dj.cmd != nil {
		return nil
	}
	parts := a.djCommand()
	if _, err := exec.LookPath(parts[0]); err != nil {
		return fmt.Errorf("app: dj command %q not found — install byodj first", parts[0])
	}
	s := a.settings.Get().DJ
	_ = a.djKnobLocked(parts, "cadence", strconv.Itoa(s.Cadence))
	_ = a.djKnobLocked(parts, "voice", s.Voice)

	cmd := exec.Command(parts[0], parts[1:]...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("app: start byodj: %w", err)
	}
	done := make(chan struct{})
	a.dj.cmd = cmd
	a.dj.done = done
	log.Printf("aria: dj daemon started (pid %d)", cmd.Process.Pid)
	go func() {
		err := cmd.Wait()
		close(done)
		a.dj.mu.Lock()
		if a.dj.cmd == cmd {
			a.dj.cmd = nil
			a.dj.done = nil
		}
		a.dj.mu.Unlock()
		if err != nil {
			log.Printf("aria: dj daemon exited: %v", err)
		}
	}()
	return nil
}

// djKnobLocked is djKnob without re-resolving the command; only called
// with dj.mu held during startDJ.
func (a *App) djKnobLocked(parts []string, key, value string) error {
	args := append(parts[1:], "knob", key, value)
	return exec.Command(parts[0], args...).Run()
}

// stopDJ terminates the daemon gracefully (SIGTERM where supported, hard
// kill after a grace window). Safe to call when nothing runs. The wait
// goroutine from startDJ owns Wait; this only signals and watches done.
func (a *App) stopDJ() {
	a.dj.mu.Lock()
	cmd := a.dj.cmd
	done := a.dj.done
	a.dj.cmd = nil
	a.dj.done = nil
	a.dj.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}
	djTerminate(cmd)
	if done != nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	}
	log.Println("aria: dj daemon stopped")
}
