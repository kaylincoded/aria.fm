package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"aria.fm/internal/apicred"
	"aria.fm/internal/wshub"
)

func TestSummariseExtractsTheTwoFieldsTheContractTurnsOn(t *testing.T) {
	cases := []struct {
		name  string
		frame string
		want  eventRecord
	}{{
		name:  "the session transition the librespot grant produces",
		frame: `{"event":"connect:connected","data":null}`,
		want:  eventRecord{Event: "connect:connected"},
	}, {
		name:  "session:state carries the lifecycle value",
		frame: `{"event":"session:state","data":{"state":"connected","attempt":0}}`,
		want:  eventRecord{Event: "session:state", State: "connected"},
	}, {
		// The device name is the field that separates "Aria is playing"
		// from "the user's phone is playing and Aria can see it".
		name:  "playback:state carries the active device",
		frame: `{"event":"playback:state","data":{"device":{"name":"aria.fm (nova)"},"is_playing":true}}`,
		want:  eventRecord{Event: "playback:state", Device: "aria.fm (nova)", Play: boolp(true)},
	}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := summarise([]byte(tc.frame))
			if got == nil {
				t.Fatal("frame was dropped")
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

func TestSummariseDropsNoiseAndNonsense(t *testing.T) {
	// The heartbeat is once a second and says nothing about a grant.
	if got := summarise([]byte(`{"event":"aria:heartbeat","data":1758211200}`)); got != nil {
		t.Errorf("heartbeat was recorded: %+v", got)
	}
	for _, bad := range []string{`not json`, `{}`, `{"data":{"state":"connected"}}`} {
		if got := summarise([]byte(bad)); got != nil {
			t.Errorf("%q produced a record: %+v", bad, got)
		}
	}
}

// A payload is not supposed to carry credential material and does not today.
// The capture must not depend on that staying true, because the artifact
// outlives the assumption.
func TestSummariseRedactsPayloadFields(t *testing.T) {
	tok := "BQDxLpKQrT7mVn2ZcW9aYbHsGf4eJdRu6XiNo1PvCkAtElOy3ZgMqSwBhUrIzTnFdVxJeKpCbLaYoQmWsRtUvNxZyAbCd"
	got := summarise([]byte(`{"event":"playback:state","data":{"device":{"name":"` + tok + `"}}}`))
	if got == nil {
		t.Fatal("frame was dropped")
	}
	if strings.Contains(got.Device, tok) {
		t.Errorf("a credential-shaped device name reached the capture: %q", got.Device)
	}
}

// End to end against the app's real hub, including its cross-origin rule and
// its credential check (aria.fm-hl3n.6). The rig attaches with no Origin
// header and the run's credential; if either rule changes, this fails here
// rather than in the middle of the user's one run.
func TestEventsCaptureAttachesToTheRealHub(t *testing.T) {
	const credential = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	hub := wshub.New(func(r *http.Request) bool { return apicred.Valid(r, credential) }, "127.0.0.1:34115")
	srv := httptest.NewServer(hub)
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "events.jsonl")
	url := "ws://" + strings.TrimPrefix(srv.URL, "http://") + "/ws"

	done := make(chan error, 1)
	go func() {
		done <- runEvents([]string{"-url", url, "-out", out, "-connect-timeout", "10s", "-credential", credential})
	}()

	// Broadcast until a frame lands in the file: the capture has to be
	// attached before the hub will fan anything out to it, and there is no
	// hook to wait on from here.
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		hub.Broadcast("connect:connected", nil)
		hub.Broadcast("playback:state", map[string]any{
			"device": map[string]any{"name": "aria.fm (nova)"}, "is_playing": true,
		})
		if b, err := os.ReadFile(out); err == nil && strings.Contains(string(b), "playback:state") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	// SIGTERM is how the run script ends a phase; the capture must close
	// cleanly and keep what it already wrote.
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("signalling the capture: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("capture ended with an error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the capture did not stop on SIGTERM")
	}

	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var sawConnected, sawDevice bool
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var rec eventRecord
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			t.Fatalf("capture line is not JSON: %q", sc.Text())
		}
		if rec.Event == "connect:connected" {
			sawConnected = true
		}
		if rec.Device == "aria.fm (nova)" {
			sawDevice = true
		}
	}
	if !sawConnected {
		t.Error("the capture missed connect:connected — the only witness grant 1 cannot forge")
	}
	if !sawDevice {
		t.Error("the capture missed the active device name")
	}
}
