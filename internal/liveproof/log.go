// Package liveproof is the native app's live proof rigs: the log a running
// aria.fm writes when $ARIA_RIG_LOG is set, and the arithmetic that reads a
// recorded run back and decides it (aria.fm-i24e.12).
//
// The rigs it replaces drove the 0.8.x app through a browser and read three
// channels: the websocket frames (what the backend said), the DOM (what the
// user was shown) and a PCM capture (what came out of the audio device).
// The rig log carries the first two, and the person running a rig leaves a
// third kind of line by using the window:
//
//	{"t":…,"k":"event","event":"reach:state","data":{"state":"lost",…}}
//	{"t":…,"k":"ui","ui":{"frame":…,"banner":"unreachable",…}}
//	{"t":…,"k":"cmd","cmd":{"name":"pause","ms":38}}
//
// t is the wall clock in Unix milliseconds, the same clock the PCM capture
// and the run scripts stamp theirs with, so the three line up.
package liveproof

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"sync"
	"time"

	"aria.fm/internal/signinproof"
)

// Env names the file the app appends its rig log to. Unset, the app writes
// nothing and wraps nothing.
const Env = "ARIA_RIG_LOG"

// The kinds of line.
const (
	KindEvent = "event"
	KindUI    = "ui"
	KindCmd   = "cmd"
)

// Line is one line of the rig log.
type Line struct {
	T     int64           `json:"t"`
	K     string          `json:"k"`
	Event string          `json:"event,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
	UI    *UI             `json:"ui,omitempty"`
	Cmd   *Cmd            `json:"cmd,omitempty"`
}

// UI is what the window's last frame drew, as far as a rig asks.
type UI struct {
	// Frame is when the frame these readings come from was drawn. A window
	// that stops drawing keeps its last frame on screen, and its samples
	// keep this time, which tells "nothing changed" from "the UI hung".
	Frame    int64 `json:"frame"`
	SignedIn bool  `json:"signed_in"`
	// Banner is the connection strip's kind ("unreachable", "reconnecting",
	// "disconnected", "connecting") and BannerText its sentence; both empty
	// when no strip was drawn.
	Banner     string `json:"banner,omitempty"`
	BannerText string `json:"banner_text,omitempty"`
	// Title is the track the bar shows, empty when it shows none.
	Title   string `json:"title,omitempty"`
	Artists string `json:"artists,omitempty"`
	// Play is the play button's label: "Pause" while it claims to play,
	// "Resume" while it doesn't.
	Play string `json:"play,omitempty"`
	// Time is the elapsed/duration readout, verbatim ("1:12 / 3:30", or
	// "--:-- / 3:30" withheld). Empty where the layout draws none.
	Time   string      `json:"time,omitempty"`
	Volume *int        `json:"volume,omitempty"`
	Lyrics *LyricsView `json:"lyrics,omitempty"`
	Toasts []string    `json:"toasts,omitempty"`
}

// LyricsView is the lyrics page's state: "no-track", "loading", "error",
// "unavailable", "no-lines" or "lines", with the count and the first
// non-empty line it was given to draw.
type LyricsView struct {
	State string `json:"state"`
	Lines int    `json:"lines,omitempty"`
	First string `json:"first,omitempty"`
	Error string `json:"error,omitempty"`
}

// Cmd is one call the window made of the backend on the user's behalf.
type Cmd struct {
	Name string `json:"name"`
	// Arg is the call's number, where it has one: the seek target in ms,
	// the volume, the cache limit in bytes.
	Arg *int64 `json:"arg,omitempty"`
	// Ms is how long the call took; Err its failure, redacted.
	Ms  int64  `json:"ms"`
	Err string `json:"err,omitempty"`
	// Lyrics is a GetLyrics call's outcome.
	Lyrics *LyricsResult `json:"lyrics,omitempty"`
	URI    string        `json:"uri,omitempty"`
}

// LyricsResult is what GetLyrics answered: Null for "this track has none",
// otherwise the lines.
type LyricsResult struct {
	Null     bool   `json:"null,omitempty"`
	Lines    int    `json:"lines"`
	First    string `json:"first,omitempty"`
	SyncType string `json:"sync_type,omitempty"`
}

// Item, Device and FrameData are an event payload narrowed to the fields the
// analyses read. Narrowing is by JSON name, so any payload that carries one
// of these names keeps it and nothing else survives: a payload is never a
// place for a credential to reach the artifact.
type Item struct {
	Name       string `json:"name,omitempty"`
	URI        string `json:"uri,omitempty"`
	DurationMs int64  `json:"duration_ms,omitempty"`
}

type Device struct {
	Name string `json:"name,omitempty"`
}

type FrameData struct {
	IsPlaying     *bool   `json:"is_playing,omitempty"`
	ProgressMs    *int64  `json:"progress_ms,omitempty"`
	Item          *Item   `json:"item,omitempty"`
	Device        *Device `json:"device,omitempty"`
	State         string  `json:"state,omitempty"`
	Attempt       int     `json:"attempt,omitempty"`
	MaxAttempts   int     `json:"max_attempts,omitempty"`
	NextRetryInMs int64   `json:"next_retry_in_ms,omitempty"`
	LastOKUnixMs  int64   `json:"last_ok_unix_ms,omitempty"`
	Failures      int     `json:"failures,omitempty"`
	LastError     string  `json:"last_error,omitempty"`
}

// Narrow is an event's payload as the rig log keeps it, or nil for none.
// volume:local keeps its number and the two error topics their (redacted)
// sentence; every other payload keeps only FrameData's fields. A player
// event's own payload is the library's JSON and is dropped.
func Narrow(event string, data any) json.RawMessage {
	switch v := data.(type) {
	case nil:
		return nil
	case int:
		if event == "volume:local" {
			return json.RawMessage(fmt.Sprint(v))
		}
		return nil
	case string:
		if event == "connect:error" || event == "connect:revoked" {
			b, _ := json.Marshal(signinproof.Redact(v))
			return b
		}
		return nil
	}
	raw, err := json.Marshal(data)
	if err != nil || len(raw) == 0 || raw[0] != '{' {
		return nil
	}
	var d FrameData
	if json.Unmarshal(raw, &d) != nil {
		return nil
	}
	d.LastError = signinproof.Redact(d.LastError)
	if d.Item != nil && *d.Item == (Item{}) {
		d.Item = nil
	}
	if d.Device != nil && d.Device.Name == "" {
		d.Device = nil
	}
	out, err := json.Marshal(d)
	if err != nil || string(out) == "{}" {
		return nil
	}
	return out
}

// Sink appends lines to the rig log, one write per line, so a killed app
// loses at most the line it was writing.
type Sink struct {
	mu  sync.Mutex
	w   io.Writer
	f   *os.File
	now func() time.Time
}

// Open opens path for appending.
func Open(path string) (*Sink, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	return &Sink{w: f, f: f, now: time.Now}, nil
}

// NewSink writes to w with the given clock: for tests.
func NewSink(w io.Writer, now func() time.Time) *Sink {
	return &Sink{w: w, now: now}
}

func (s *Sink) write(l Line) {
	b, err := json.Marshal(l)
	if err != nil {
		return
	}
	b = append(b, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.w.Write(b)
}

// Event records an emitted event.
func (s *Sink) Event(event string, data any) {
	s.write(Line{T: s.now().UnixMilli(), K: KindEvent, Event: event, Data: Narrow(event, data)})
}

// Sample records what the window showed at t.
func (s *Sink) Sample(t time.Time, u UI) {
	s.write(Line{T: t.UnixMilli(), K: KindUI, UI: &u})
}

// Command records a call made at start that has just returned.
func (s *Sink) Command(start time.Time, c Cmd) {
	c.Ms = s.now().Sub(start).Milliseconds()
	c.Err = signinproof.Redact(c.Err)
	s.write(Line{T: start.UnixMilli(), K: KindCmd, Cmd: &c})
}

// Close closes the file, if the sink has one.
func (s *Sink) Close() error {
	if s.f == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.f.Close()
}

// Frame is an event line, read back.
type Frame struct {
	T     int64
	Event string
	D     FrameData
	// Num is volume:local's number; Str an error topic's sentence.
	Num *int64
	Str string
}

// Sample is a ui line, read back.
type Sample struct {
	T int64
	UI
}

// CmdAt is a cmd line, read back.
type CmdAt struct {
	T int64
	Cmd
}

// Log is a rig log read back, each kind in time order.
type Log struct {
	Frames  []Frame
	Samples []Sample
	Cmds    []CmdAt
	// Bad counts lines that did not parse: a log cut off mid-line by a
	// kill has one, a log that is not a rig log has many.
	Bad int
}

// ReadLog reads a rig log.
func ReadLog(r io.Reader) (*Log, error) {
	out := &Log{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var l Line
		if json.Unmarshal(sc.Bytes(), &l) != nil {
			out.Bad++
			continue
		}
		switch l.K {
		case KindEvent:
			f := Frame{T: l.T, Event: l.Event}
			if len(l.Data) > 0 {
				switch l.Data[0] {
				case '{':
					_ = json.Unmarshal(l.Data, &f.D)
				case '"':
					_ = json.Unmarshal(l.Data, &f.Str)
				default:
					var n int64
					if json.Unmarshal(l.Data, &n) == nil {
						f.Num = &n
					}
				}
			}
			out.Frames = append(out.Frames, f)
		case KindUI:
			if l.UI != nil {
				out.Samples = append(out.Samples, Sample{T: l.T, UI: *l.UI})
			}
		case KindCmd:
			if l.Cmd != nil {
				out.Cmds = append(out.Cmds, CmdAt{T: l.T, Cmd: *l.Cmd})
			}
		default:
			out.Bad++
		}
	}
	sort.SliceStable(out.Frames, func(i, j int) bool { return out.Frames[i].T < out.Frames[j].T })
	sort.SliceStable(out.Samples, func(i, j int) bool { return out.Samples[i].T < out.Samples[j].T })
	sort.SliceStable(out.Cmds, func(i, j int) bool { return out.Cmds[i].T < out.Cmds[j].T })
	return out, sc.Err()
}

// ReadLogFile reads the rig log at path.
func ReadLogFile(path string) (*Log, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return ReadLog(f)
}
