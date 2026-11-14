package liveproof

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// What a run script waits on while a rig runs: the app to come up signed
// in, playback to start, the person to have clicked what they were asked
// to. Each is a test over one line of the rig log.

// Cond reports whether a line is the one being waited for.
type Cond func(Line) bool

// ParseCond reads a condition:
//
//	connected     session:state connected
//	playing       playback:state with is_playing true
//	lost          reach:state lost
//	ok            reach:state ok
//	down          session:state reconnecting or disconnected
//	event:NAME    any event NAME
//	cmd:NAME      the window called NAME (pause, resume, next, …)
//	lyrics        the lyrics page drew something other than "loading"
//	volume:N      volume:local N
func ParseCond(s string) (Cond, error) {
	frame := func(l Line) (Frame, bool) {
		if l.K != KindEvent {
			return Frame{}, false
		}
		f := Frame{T: l.T, Event: l.Event}
		if len(l.Data) > 0 && l.Data[0] == '{' {
			_ = json.Unmarshal(l.Data, &f.D)
		}
		return f, true
	}
	kind, arg, _ := strings.Cut(s, ":")
	switch kind {
	case "connected", "down":
		return func(l Line) bool {
			f, ok := frame(l)
			if !ok || f.Event != "session:state" {
				return false
			}
			if kind == "down" {
				return DownStates[f.D.State]
			}
			return f.D.State == "connected"
		}, nil
	case "playing":
		return func(l Line) bool {
			f, ok := frame(l)
			return ok && f.Event == "playback:state" && f.D.IsPlaying != nil && *f.D.IsPlaying
		}, nil
	case "lost", "ok":
		return func(l Line) bool {
			f, ok := frame(l)
			return ok && f.Event == "reach:state" && f.D.State == kind
		}, nil
	case "event":
		if arg == "" {
			break
		}
		return func(l Line) bool { return l.K == KindEvent && l.Event == arg }, nil
	case "cmd":
		if arg == "" {
			break
		}
		return func(l Line) bool { return l.K == KindCmd && l.Cmd != nil && l.Cmd.Name == arg }, nil
	case "lyrics":
		return func(l Line) bool {
			return l.K == KindUI && l.UI != nil && l.UI.Lyrics != nil && l.UI.Lyrics.State != "loading"
		}, nil
	case "volume":
		var n int64
		if _, err := fmt.Sscan(arg, &n); err != nil {
			break
		}
		want := fmt.Sprint(n)
		return func(l Line) bool { return l.K == KindEvent && l.Event == "volume:local" && string(l.Data) == want }, nil
	}
	return nil, fmt.Errorf("unknown condition %q", s)
}

// Await follows the rig log at path until a line at or after since meets
// cond, and returns it. The file may not exist yet; the app creates it.
func Await(path string, cond Cond, since int64, timeout time.Duration) (Line, error) {
	deadline := time.Now().Add(timeout)
	var off int64
	var carry []byte
	for {
		l, ok, n, rest := scanFrom(path, off, carry, cond, since)
		if ok {
			return l, nil
		}
		off, carry = n, rest
		if time.Now().After(deadline) {
			return Line{}, fmt.Errorf("nothing in %s met the condition within %v", path, timeout)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// scanFrom reads path from off, with carry the unfinished line from the
// last read, and returns the first match.
func scanFrom(path string, off int64, carry []byte, cond Cond, since int64) (Line, bool, int64, []byte) {
	f, err := os.Open(path)
	if err != nil {
		return Line{}, false, off, carry
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return Line{}, false, off, carry
	}
	r := bufio.NewReader(f)
	for {
		chunk, err := r.ReadBytes('\n')
		off += int64(len(chunk))
		if err != nil {
			// A line still being written: keep it for the next read.
			return Line{}, false, off, append(carry, chunk...)
		}
		whole := append(carry, chunk...)
		carry = nil
		var l Line
		if json.Unmarshal(whole, &l) == nil && l.T >= since && cond(l) {
			return l, true, off, nil
		}
	}
}
