package signinproof

import (
	"encoding/json"
	"os"
	"sync"
	"time"
)

// EventsEnv names the file the native app appends its event capture to,
// when set: the witness of contract C-2's run (aria.fm-i24e.9), where the
// rig used to attach to the HTTP server's WebSocket hub. It shows which
// grant made playback happen: "connect:connected" comes from the session,
// which the Web API grant alone cannot open, and the active device in
// playback:state separates "this device is playing" from "something is".
const EventsEnv = "ARIA_EVENTS"

// EventRecord is one line of the capture. Deliberately narrow: storing
// whole payloads would be a second place for a credential to end up.
type EventRecord struct {
	At     string `json:"at"`
	Event  string `json:"event"`
	State  string `json:"state,omitempty"`
	Device string `json:"device,omitempty"`
	Play   *bool  `json:"is_playing,omitempty"`
}

// Summarise reduces one emitted event to its record, or nil for one the
// contract never turns on. Every field goes through Redact, though no
// payload is supposed to carry credential material: the artifact outlives
// that assumption.
func Summarise(event string, data any) *EventRecord {
	// The heartbeat is every-second noise and says nothing about a grant.
	if event == "" || event == "aria:heartbeat" {
		return nil
	}
	rec := &EventRecord{At: time.Now().UTC().Format(time.RFC3339Nano), Event: Redact(event)}
	raw, err := json.Marshal(data)
	if err != nil {
		return rec
	}
	var sess struct {
		State string `json:"state"`
	}
	if json.Unmarshal(raw, &sess) == nil && sess.State != "" {
		rec.State = Redact(sess.State)
	}
	var pb struct {
		Device struct {
			Name string `json:"name"`
		} `json:"device"`
		IsPlaying *bool `json:"is_playing"`
	}
	if json.Unmarshal(raw, &pb) == nil {
		if pb.Device.Name != "" {
			rec.Device = Redact(pb.Device.Name)
		}
		rec.Play = pb.IsPlaying
	}
	return rec
}

// EventSink appends records to a JSONL file, synced per record so a killed
// app loses none of what it emitted.
type EventSink struct {
	mu  sync.Mutex
	f   *os.File
	enc *json.Encoder
}

// OpenEventSink opens path for appending: the rig starts each phase's file
// empty, and a phase is one process.
func OpenEventSink(path string) (*EventSink, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	return &EventSink{f: f, enc: json.NewEncoder(f)}, nil
}

// Record writes the event's record, if it has one.
func (s *EventSink) Record(event string, data any) {
	rec := Summarise(event, data)
	if rec == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.enc.Encode(rec) == nil {
		_ = s.f.Sync()
	}
}
