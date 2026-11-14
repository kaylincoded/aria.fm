package signinproof

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSummariseExtractsTheTwoFieldsTheContractTurnsOn(t *testing.T) {
	type device struct {
		Name string `json:"name"`
	}
	type playback struct {
		Device    device `json:"device"`
		IsPlaying bool   `json:"is_playing"`
	}
	cases := []struct {
		name  string
		event string
		data  any
		want  EventRecord
	}{{
		name:  "the session transition only the session grant produces",
		event: "connect:connected",
		want:  EventRecord{Event: "connect:connected"},
	}, {
		name:  "session:state carries the lifecycle value",
		event: "session:state",
		data:  map[string]any{"state": "connected", "attempt": 0},
		want:  EventRecord{Event: "session:state", State: "connected"},
	}, {
		// The device name separates "aria.fm is playing" from "the user's
		// phone is playing and aria.fm can see it".
		name:  "playback:state carries the active device",
		event: "playback:state",
		data:  &playback{Device: device{Name: "aria.fm (nova)"}, IsPlaying: true},
		want:  EventRecord{Event: "playback:state", Device: "aria.fm (nova)", Play: boolp(true)},
	}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Summarise(tc.event, tc.data)
			if got == nil {
				t.Fatal("event was dropped")
			}
			if got.Event != tc.want.Event || got.State != tc.want.State || got.Device != tc.want.Device {
				t.Errorf("got %+v want %+v", *got, tc.want)
			}
			if (got.Play == nil) != (tc.want.Play == nil) || (got.Play != nil && *got.Play != *tc.want.Play) {
				t.Errorf("is_playing: got %v want %v", got.Play, tc.want.Play)
			}
			if got.At == "" {
				t.Error("no timestamp: a capture read alongside a recording needs one")
			}
		})
	}
}

func boolp(b bool) *bool { return &b }

func TestSummariseDropsNoise(t *testing.T) {
	// The heartbeat is once a second and says nothing about a grant.
	for _, ev := range []string{"aria:heartbeat", ""} {
		if got := Summarise(ev, 1758211200); got != nil {
			t.Errorf("%q was recorded: %+v", ev, got)
		}
	}
}

// No payload carries credential material today; the capture must not rely on
// that, because the artifact outlives the assumption.
func TestSummariseRedactsPayloadFields(t *testing.T) {
	tok := "BQDxLpKQrT7mVn2ZcW9aYbHsGf4eJdRu6XiNo1PvCkAtElOy3ZgMqSwBhUrIzTnFdVxJeKpCbLaYoQmWsRtUvNxZyAbCd"
	got := Summarise("playback:state", map[string]any{"device": map[string]any{"name": tok}})
	if got == nil {
		t.Fatal("event was dropped")
	}
	if strings.Contains(got.Device, tok) {
		t.Errorf("a credential-shaped device name reached the capture: %q", got.Device)
	}
}

// The file the rig reads back: one JSON record per line, the heartbeat
// left out, in the order the app emitted them.
func TestEventSinkWritesJSONL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	s, err := OpenEventSink(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Record("connect:connected", nil)
	s.Record("aria:heartbeat", 1)
	s.Record("playback:state", map[string]any{"device": map[string]any{"name": "aria.fm (nova)"}, "is_playing": true})
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var got []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var rec EventRecord
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			t.Fatalf("capture line is not JSON: %q", sc.Text())
		}
		got = append(got, rec.Event+"|"+rec.Device)
	}
	want := []string{"connect:connected|", "playback:state|aria.fm (nova)"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("capture %v, want %v", got, want)
	}
}
