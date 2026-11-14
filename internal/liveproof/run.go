package liveproof

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// RunFile is run.json, what the run script records beside the rig log:
// the instants it acted at, on the same clock, and how it was invoked. A
// field a rig doesn't use is absent.
type RunFile struct {
	Rig       string `json:"rig"`
	StartedAt int64  `json:"started_at"`
	EndedAt   int64  `json:"ended_at,omitempty"`
	Commit    string `json:"commit,omitempty"`
	// Error is why the run stopped short, when it did.
	Error string `json:"error,omitempty"`

	// outage: when the blackhole went on and came off early, its length
	// and its mode (ap or all).
	CutAt      *int64 `json:"cut_at,omitempty"`
	Secs       int64  `json:"secs,omitempty"`
	RestoredAt *int64 `json:"restored_at,omitempty"`
	Mode       string `json:"mode,omitempty"`

	// soak and transport: the phases the script went through, and when the
	// PCM capture started.
	Phases         []Phase `json:"phases,omitempty"`
	AudioStartedAt int64   `json:"audio_started_at,omitempty"`
	// RequiredMinutes is the coverage the soak asks for.
	RequiredMinutes float64 `json:"required_minutes,omitempty"`

	// cachecap: the cap the person was asked to apply.
	TargetBytes int64 `json:"target_bytes,omitempty"`

	// lyrics: the track and opening line the run expects, from an outside
	// source.
	ExpectTitle   string `json:"expect_title,omitempty"`
	ExpectOpening string `json:"expect_opening,omitempty"`
}

// Phase is a named stretch of a run.
type Phase struct {
	Name string `json:"name"`
	From int64  `json:"from"`
	To   int64  `json:"to"`
}

// Optional reads a nullable instant.
func Optional(p *int64) Opt {
	if p == nil {
		return None
	}
	return Some(*p)
}

// ReadRun reads dir/run.json and dir/rig.jsonl.
func ReadRun(dir string) (RunFile, *Log, error) {
	var r RunFile
	b, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if err != nil {
		return r, nil, fmt.Errorf("no run.json in %s — the run never got far enough to describe itself: %w", dir, err)
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return r, nil, fmt.Errorf("parsing %s/run.json: %w", dir, err)
	}
	lg, err := ReadLogFile(filepath.Join(dir, "rig.jsonl"))
	if err != nil {
		return r, nil, fmt.Errorf("reading the rig log: %w", err)
	}
	return r, lg, nil
}
