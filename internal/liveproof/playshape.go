package liveproof

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"time"

	"aria.fm/internal/signinproof"
)

// The play-shape rig (aria.fm-9soz): every shape of play request the app
// sends, sent by the app itself to the real player on a signed-in account,
// each judged on the one thing a listener notices — whether the track it
// was meant to start is the track the player started.
//
// It exists because aria.fm-4n0l shipped: every play test ran against a
// fake that accepts any request, the service changed what it accepts for a
// bare list of tracks, and nothing noticed until listeners did. A request
// the service accepts with a 204 and then never plays is the same failure,
// so a call's own success decides nothing here; only the player does.
//
// cmd/play-shape drives the app (internal/boot, as the window opens it) and
// writes shapes.jsonl in the lines below. live-proof playshape decides it.
//
//	{"t":…,"k":"shape","shape":"album+offset","call":"Play","required":true,
//	   "within_ms":15000,"expect":{"track":"…"},"ms":412}
//	{"t":…,"k":"skip","shape":"playlist+offset","required":true,"why":"…"}
//	{"t":…,"k":"player","event":"player:playing","track":"…"}
//	{"t":…,"k":"state","playing":true,"track":"…","artists":["…"]}
//	{"t":…,"k":"event","event":"connect:error","text":"…"}

// Kinds of shapes.jsonl line.
const (
	ShapeKindShape  = "shape"
	ShapeKindSkip   = "skip"
	ShapeKindPlayer = "player"
	ShapeKindState  = "state"
	ShapeKindEvent  = "event"
)

// ShapeFile is the shapes log's name inside a run directory.
const ShapeFile = "shapes.jsonl"

// DefaultShapeWithin is how long a shape has, from its call, for the player
// to start the expected track.
const DefaultShapeWithin = 15 * time.Second

// Expect is what a shape must make the player do. Exactly one of Track,
// Artist and Event is the claim; Not narrows Event.
type Expect struct {
	// Track: the player plays this track.
	Track string `json:"track,omitempty"`
	// Artist: the player plays a track this artist is credited on.
	Artist string `json:"artist,omitempty"`
	// Event: the app emits this event and the player plays something,
	// other than Not where Not is set.
	Event string `json:"event,omitempty"`
	Not   string `json:"not,omitempty"`
}

// ShapeLine is one line of shapes.jsonl.
type ShapeLine struct {
	T     int64  `json:"t"`
	K     string `json:"k"`
	Shape string `json:"shape,omitempty"`
	// Call is the App method the shape went through.
	Call     string  `json:"call,omitempty"`
	Required bool    `json:"required,omitempty"`
	WithinMs int64   `json:"within_ms,omitempty"`
	Expect   *Expect `json:"expect,omitempty"`
	// Ms is how long the call took to return; Err its failure, redacted,
	// and Status the Web API's HTTP status where the failure carried one.
	Ms     int64  `json:"ms,omitempty"`
	Err    string `json:"err,omitempty"`
	Status int    `json:"status,omitempty"`
	// Why is a skipped shape's reason.
	Why string `json:"why,omitempty"`

	Event   string   `json:"event,omitempty"`
	Track   string   `json:"track,omitempty"`
	Playing bool     `json:"playing,omitempty"`
	Artists []string `json:"artists,omitempty"`
	Text    string   `json:"text,omitempty"`
}

// ShapeSink appends lines to shapes.jsonl, one write per line.
type ShapeSink struct {
	mu  sync.Mutex
	w   io.Writer
	f   *os.File
	now func() time.Time
}

// OpenShapes opens path for appending.
func OpenShapes(path string) (*ShapeSink, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	return &ShapeSink{w: f, f: f, now: time.Now}, nil
}

// NewShapeSink writes to w with the given clock: for tests.
func NewShapeSink(w io.Writer, now func() time.Time) *ShapeSink {
	return &ShapeSink{w: w, now: now}
}

// Now is the sink's clock, in Unix milliseconds.
func (s *ShapeSink) Now() int64 { return s.now().UnixMilli() }

// Write stamps l with the clock unless it carries a time, redacts its free
// text, and appends it.
func (s *ShapeSink) Write(l ShapeLine) {
	if l.T == 0 {
		l.T = s.Now()
	}
	l.Err = signinproof.Redact(l.Err)
	l.Text = signinproof.Redact(l.Text)
	l.Why = signinproof.Redact(l.Why)
	b, err := json.Marshal(l)
	if err != nil {
		return
	}
	b = append(b, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.w.Write(b)
}

// Close closes the file, if the sink has one.
func (s *ShapeSink) Close() error {
	if s.f == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.f.Close()
}

// ReadShapes reads shapes.jsonl, in time order, and counts the lines that
// did not parse.
func ReadShapes(r io.Reader) ([]ShapeLine, int, error) {
	var out []ShapeLine
	bad := 0
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var l ShapeLine
		if json.Unmarshal(sc.Bytes(), &l) != nil || l.K == "" {
			bad++
			continue
		}
		out = append(out, l)
	}
	// A shape's line is written once its call returns, stamped with when the
	// call began; what the player did in the same millisecond belongs to it,
	// so on a tie the shape comes first.
	opens := func(l ShapeLine) bool { return l.K == ShapeKindShape || l.K == ShapeKindSkip }
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].T != out[j].T {
			return out[i].T < out[j].T
		}
		return opens(out[i]) && !opens(out[j])
	})
	return out, bad, sc.Err()
}

// ReadShapeRun reads dir/run.json and dir/shapes.jsonl.
func ReadShapeRun(dir string) (RunFile, []ShapeLine, error) {
	var r RunFile
	b, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if err != nil {
		return r, nil, fmt.Errorf("no run.json in %s — the run never got far enough to describe itself: %w", dir, err)
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return r, nil, fmt.Errorf("parsing %s/run.json: %w", dir, err)
	}
	f, err := os.Open(filepath.Join(dir, ShapeFile))
	if err != nil {
		return r, nil, fmt.Errorf("reading the shapes log: %w", err)
	}
	defer func() { _ = f.Close() }()
	lines, bad, err := ReadShapes(f)
	if err != nil {
		return r, nil, fmt.Errorf("reading the shapes log: %w", err)
	}
	if bad > 0 && len(lines) == 0 {
		return r, nil, fmt.Errorf("%s/%s has %d line(s) and none of them is a shapes line", dir, ShapeFile, bad)
	}
	return r, lines, nil
}

// ShapeResult is one shape decided.
type ShapeResult struct {
	Shape    string  `json:"shape"`
	Call     string  `json:"call,omitempty"`
	Required bool    `json:"required"`
	Status   string  `json:"status"` // pass, fail, or skipped
	Expect   *Expect `json:"expect,omitempty"`
	// Played is the track the player started in the shape's window, the
	// matching one where one matched; AfterMs how long after the call.
	Played  string `json:"played,omitempty"`
	AfterMs int64  `json:"after_ms,omitempty"`
	// HTTP is the Web API status the call failed with, where it carried
	// one; CallErr the failure.
	HTTP    int    `json:"http,omitempty"`
	CallErr string `json:"call_error,omitempty"`
	// PlayerErrors are the player's own errors (connect:error) in the
	// window, and Held that the app held playback after songs would not load.
	PlayerErrors []string `json:"player_errors,omitempty"`
	Held         bool     `json:"held,omitempty"`
	Note         string   `json:"note"`
}

// ShapeVerdict is a run decided: it passes when every required shape
// passed. A shape that is not required (one the app does not send, asked
// to answer a question) is reported and decides nothing.
type ShapeVerdict struct {
	Pass    bool          `json:"pass"`
	Shapes  []ShapeResult `json:"shapes"`
	Why     []string      `json:"why,omitempty"`
	Answers []string      `json:"answers,omitempty"`
}

// DecidePlayShapes decides each shape from the lines that follow it, up to
// its window or the next shape, whichever comes first: a later shape's
// playing never vouches for an earlier one.
func DecidePlayShapes(lines []ShapeLine) ShapeVerdict {
	var v ShapeVerdict
	var starts []int
	for i, l := range lines {
		if l.K == ShapeKindShape || l.K == ShapeKindSkip {
			starts = append(starts, i)
		}
	}
	if len(starts) == 0 {
		v.Why = append(v.Why, "the run sent no shape at all")
		return v
	}
	for n, i := range starts {
		l := lines[i]
		end := len(lines)
		if n+1 < len(starts) {
			end = starts[n+1]
		}
		r := decideShape(l, lines[i+1:end])
		v.Shapes = append(v.Shapes, r)
		switch {
		case r.Status == Pass:
		case r.Required:
			v.Why = append(v.Why, r.Shape+": "+r.Note)
		default:
			v.Answers = append(v.Answers, r.Shape+": "+r.Note)
		}
		if r.Status == Pass && !r.Required {
			v.Answers = append(v.Answers, r.Shape+": "+r.Note)
		}
	}
	v.Pass = len(v.Why) == 0
	return v
}

func decideShape(s ShapeLine, after []ShapeLine) ShapeResult {
	r := ShapeResult{Shape: s.Shape, Call: s.Call, Required: s.Required, Expect: s.Expect, Status: Fail}
	if s.K == ShapeKindSkip {
		r.Status = "skipped"
		r.Note = "not sent: " + s.Why
		return r
	}
	within := s.WithinMs
	if within <= 0 {
		within = DefaultShapeWithin.Milliseconds()
	}
	deadline := s.T + within
	var (
		played  []ShapeLine // player:playing, in order
		evented bool
	)
	states := map[string][]string{} // track → artists, from the snapshots
	for _, l := range after {
		if l.T > deadline {
			break
		}
		switch l.K {
		case ShapeKindPlayer:
			if l.Event == "player:playing" && l.Track != "" {
				played = append(played, l)
			}
		case ShapeKindState:
			if l.Track != "" && len(l.Artists) > 0 {
				states[l.Track] = l.Artists
			}
		case ShapeKindEvent:
			switch l.Event {
			case "connect:error":
				r.PlayerErrors = append(r.PlayerErrors, l.Text)
			case "playback:held":
				r.Held = true
			}
			if s.Expect != nil && s.Expect.Event != "" && l.Event == s.Expect.Event {
				evented = true
			}
		}
	}
	r.HTTP, r.CallErr = s.Status, s.Err
	if s.Expect == nil {
		r.Note = "the run named nothing to expect"
		return r
	}
	matches := func(p ShapeLine) bool {
		switch {
		case s.Expect.Track != "":
			return p.Track == s.Expect.Track
		case s.Expect.Artist != "":
			return slices.Contains(states[p.Track], s.Expect.Artist)
		case s.Expect.Event != "":
			return evented && (s.Expect.Not == "" || p.Track != s.Expect.Not)
		}
		return false
	}
	for _, p := range played {
		if matches(p) {
			r.Status, r.Played, r.AfterMs = Pass, p.Track, p.T-s.T
			break
		}
	}
	if r.Status == Pass {
		r.Note = fmt.Sprintf("played %s %.1fs after the call", r.Played, float64(r.AfterMs)/1000)
		if r.CallErr != "" {
			// The music is what decides, but a play that worked through a
			// failure is worth reading about.
			r.Note += "; the call itself failed: " + r.CallErr
		}
		return r
	}
	if len(played) > 0 {
		r.Played, r.AfterMs = played[0].Track, played[0].T-s.T
	}
	r.Note = missNote(s, r, played, evented, within)
	return r
}

func missNote(s ShapeLine, r ShapeResult, played []ShapeLine, evented bool, within int64) string {
	secs := float64(within) / 1000
	var why string
	switch {
	case len(played) == 0 && r.CallErr != "":
		why = "the call failed and nothing played: " + r.CallErr
		if r.HTTP != 0 {
			why = fmt.Sprintf("the call failed with HTTP %d and nothing played: %s", r.HTTP, r.CallErr)
		}
	case len(played) == 0:
		why = fmt.Sprintf("the call returned and the player started nothing within %.0fs", secs)
	case s.Expect.Track != "":
		why = fmt.Sprintf("the player started %s, not %s", played[0].Track, s.Expect.Track)
	case s.Expect.Artist != "":
		why = fmt.Sprintf("the player started %s, which does not credit %s", played[0].Track, s.Expect.Artist)
	case s.Expect.Event != "" && !evented:
		why = fmt.Sprintf("the player started %s but the app never said %s", played[0].Track, s.Expect.Event)
	default:
		why = fmt.Sprintf("the player only played %s again, which it was asked to move on from", s.Expect.Not)
	}
	if r.Held {
		why += "; the app held playback after songs would not load"
	}
	if len(r.PlayerErrors) > 0 {
		why += fmt.Sprintf("; the player reported %d error(s), first: %s", len(r.PlayerErrors), r.PlayerErrors[0])
	}
	return why
}
