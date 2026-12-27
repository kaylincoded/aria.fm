package soloist

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"aria.fm/internal/audio/eq"
)

// The program hands its audio to PipeWire and none of it to us, so it is
// PipeWire that shapes it (aria.fm-hlxw.4): its filter-chain module, run by a
// pipewire process of our own, is an output with the equalizer's bands and
// the mono mix inside, and the program is told to play into it. Changing a
// gain is a message to that process. If it goes, PipeWire moves the program
// to the speakers and back again once there is another: the music never
// stops.

// Route is that output.
type Route struct {
	name, conf string
	stop       context.CancelFunc
	done       chan struct{}
	changed    chan struct{}

	mu   sync.Mutex
	want Sound
}

// routeWaits is how long to wait before each new process after one that
// went, the last for all further ones.
var routeWaits = []time.Duration{0, 2 * time.Second, 10 * time.Second, 30 * time.Second}

var errNoRoute = errors.New("soloist: PipeWire did not make the output")

// CanRoute is whether this computer can have one: PipeWire's programs are
// here and it is what plays the audio. It can run beside PulseAudio for the
// screen and cameras alone, and has no output then.
var CanRoute = sync.OnceValue(func() bool {
	if _, err := exec.LookPath("pipewire"); err != nil {
		return false
	}
	return strings.Contains(pwCLI(context.Background(), "ls", "Node"), `media.class = "Audio/Sink"`)
})

// pwCLI is what pw-cli prints for args, "" when it fails.
func pwCLI(ctx context.Context, args ...string) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "pw-cli", args...).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

// OpenRoute makes the output, shaped as s, until ctx ends or Close. It is nil
// where there can be none, with an error when there should have been. Nobody's
// permission is needed here.
func (h Home) OpenRoute(ctx context.Context, s Sound, _, _ func(bool)) (*Route, error) {
	if !CanRoute() {
		return nil, nil
	}
	if err := os.MkdirAll(h.Root, 0o700); err != nil {
		return nil, fmt.Errorf("soloist: %w", err)
	}
	ctx, stop := context.WithCancel(ctx)
	r := &Route{
		name: fmt.Sprintf("aria.fm.eq.%d", os.Getpid()), conf: filepath.Join(h.Root, "eq.conf"),
		stop: stop, done: make(chan struct{}), changed: make(chan struct{}, 1), want: s,
	}
	gone, err := r.start(ctx)
	if err != nil {
		stop()
		return nil, err
	}
	go r.keep(ctx, gone)
	return r, nil
}

// Set shapes the audio as s from now on. It returns at once, and of many
// calls in a row the last is what counts.
func (r *Route) Set(s Sound) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.want = s
	r.mu.Unlock()
	select {
	case r.changed <- struct{}{}:
	default:
	}
}

// Close removes the output.
func (r *Route) Close() {
	if r != nil {
		r.stop()
		<-r.done
	}
}

// Playing matters to other systems only.
func (r *Route) Playing(bool) {}

// Volume does nothing here: the original goes nowhere but through the route,
// and keeps the listener's volume.
func (r *Route) Volume(int, int) {}

// follow matters to other systems only.
func (r *Route) follow(int) {}

// take has cmd, not started yet, play into r.
func (r *Route) take(cmd *exec.Cmd) {
	if r == nil {
		return
	}
	// Named in the stream's properties, not with --audio-device: the program
	// passes over an output of a class that sound settings don't show. Its own stream stays out of the sound settings, where the route's is
	// the one to show: a level set there is heard after the equalizer.
	cmd.Env = append(cmd.Environ(), "PIPEWIRE_PROPS={ media.class = Stream/Output/Audio/Internal target.object = "+r.name+" }")
}

func (r *Route) sound() Sound {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.want
}

// start runs a process and returns once its output is there, with what
// closes when the process has gone.
func (r *Route) start(ctx context.Context) (<-chan struct{}, error) {
	if err := os.WriteFile(r.conf, []byte(routeConf(r.name, r.sound())), 0o600); err != nil {
		return nil, fmt.Errorf("soloist: %w", err)
	}
	ctx, stop := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, "pipewire", "-c", r.conf)
	cmd.WaitDelay = time.Second
	out := &tail{onFail: func() {}}
	cmd.Stdout, cmd.Stderr = out, out
	if err := startOwned(cmd); err != nil {
		stop()
		return nil, fmt.Errorf("soloist: %w", err)
	}
	gone := make(chan struct{})
	go func() { _ = cmd.Wait(); stop(); close(gone) }()
	for range 40 {
		// For a name it does not know it prints an error, and still ends well.
		if strings.Contains(pwCLI(ctx, "info", r.name), "PipeWire:Interface:Node") {
			return gone, nil
		}
		select {
		case <-gone:
			return nil, fmt.Errorf("%w: %s", errNoRoute, out.String())
		case <-time.After(50 * time.Millisecond):
		}
	}
	stop()
	<-gone
	return nil, fmt.Errorf("%w: %s", errNoRoute, out.String())
}

// keep passes each change on, and starts another process when gone closes.
func (r *Route) keep(ctx context.Context, gone <-chan struct{}) {
	defer close(r.done)
	began, failed := time.Now(), 0
	for {
		select {
		case <-r.changed:
			if gone != nil {
				pwCLI(ctx, "set-param", r.name, "Props", "{ params = [ "+routeParams(r.sound())+" ] }")
			}
			continue
		case <-gone:
		}
		if ctx.Err() != nil {
			return
		}
		if time.Since(began) > time.Minute {
			failed = 0
		}
		wait := routeWaits[min(failed, len(routeWaits)-1)]
		failed++
		log.Warn("the equalizer's output went; making it again", "in", wait)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		began = time.Now()
		next, err := r.start(ctx)
		if err != nil {
			log.Warn("the equalizer's output", "err", err)
			ended := make(chan struct{})
			close(ended)
			next = ended
		}
		gone = next
		r.Set(r.sound()) // it may have changed since the file was written
	}
}

// routeRate is what the scale against clipping is worked out for. PipeWire
// runs at 48 kHz unless told otherwise, and the scale hardly differs.
const routeRate = 48000

// controls calls set with each control of the filters that s decides.
func (s Sound) controls(set func(node, control string, value float64)) {
	bands, makeup := eq.Curve(s.Gains, routeRate)
	for _, side := range "LR" {
		for i, gain := range bands {
			set(fmt.Sprintf("band%d%c", i, side), "Gain", gain)
		}
		own, other := makeup, 0.0
		if s.Mono {
			own, other = makeup/2, makeup/2
		}
		if side == 'R' {
			own, other = other, own
		}
		set("out"+string(side), "Gain 1", own)
		set("out"+string(side), "Gain 2", other)
	}
}

func routeParams(s Sound) string {
	var b strings.Builder
	s.controls(func(node, control string, value float64) {
		fmt.Fprintf(&b, "\"%s:%s\" %.6f ", node, control, value)
	})
	return strings.TrimSpace(b.String())
}

// routeConf is the process's configuration: each side through its bands, one
// after another, and both sides into each output's mixer.
func routeConf(name string, s Sound) string {
	values := map[string]string{}
	s.controls(func(node, control string, value float64) {
		values[node] += fmt.Sprintf(" %q = %.6f", control, value)
	})
	var nodes, links strings.Builder
	last := eq.BandCount - 1
	for _, side := range "LR" {
		for i, f := range eq.BandFrequencies {
			node := fmt.Sprintf("band%d%c", i, side)
			fmt.Fprintf(&nodes, "    { type = builtin name = %s label = bq_peaking control = { \"Freq\" = %.2f \"Q\" = %.6f%s } }\n", node, f, eq.Q, values[node])
			if i > 0 {
				fmt.Fprintf(&links, "    { output = \"band%d%c:Out\" input = \"%s:In\" }\n", i-1, side, node)
			}
		}
		out := "out" + string(side)
		fmt.Fprintf(&nodes, "    { type = builtin name = %s label = mixer control = {%s } }\n", out, values[out])
		fmt.Fprintf(&links, "    { output = \"band%dL:Out\" input = \"%s:In 1\" }\n    { output = \"band%dR:Out\" input = \"%s:In 2\" }\n", last, out, last, out)
	}
	return fmt.Sprintf(`# Written by aria.fm each time it starts Soloist.
context.properties = { log.level = 2 }
context.spa-libs = {
  audio.convert.* = audioconvert/libspa-audioconvert
  support.* = support/libspa-support
}
context.modules = [
  { name = libpipewire-module-rt flags = [ ifexists nofail ] }
  { name = libpipewire-module-protocol-native }
  { name = libpipewire-module-client-node }
  { name = libpipewire-module-adapter }
  { name = libpipewire-module-filter-chain args = {
    filter.graph = {
      nodes = [
%s      ]
      links = [
%s      ]
      inputs = [ "band0L:In" "band0R:In" ]
      outputs = [ "outL:Out" "outR:Out" ]
    }
    audio.channels = 2
    audio.position = [ FL FR ]
    capture.props = { node.name = %q media.class = Audio/Sink/Internal }
    playback.props = { node.name = %q node.description = "aria.fm" application.name = "aria.fm" media.name = "aria.fm" }
  } }
]
`, nodes.String(), links.String(), name, name+".out")
}
