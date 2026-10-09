package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"aria.fm/internal/apicred"
	"aria.fm/internal/signinproof"
	"github.com/coder/websocket"
)

// runEvents records the app's own event stream for the duration of a phase.
// It shows which grant made playback happen: "connect:connected" comes from
// librespot's session, which spclient will not open for the aria.fm-id bearer
// (internal/auth/defaults.go), so the Web API grant cannot produce it. The
// active device name from playback:state separates "this device is playing"
// from "something is playing", which grant 1 alone can observe.
//
// Every payload goes through Redact on the way to disk, even though none is
// supposed to carry credential material.
func runEvents(args []string) error {
	fs := flag.NewFlagSet("events", flag.ExitOnError)
	url := fs.String("url", "ws://127.0.0.1:34115/ws", "event stream to record")
	out := fs.String("out", "", "JSONL output file (required)")
	wait := fs.Duration("connect-timeout", 60*time.Second, "how long to keep trying to attach")
	// The event stream requires the app's API credential (aria.fm-hl3n.6).
	// signin-proof-run.sh mints one and hands it to both this rig and the
	// app through the environment.
	credential := fs.String("credential", os.Getenv(apicred.EnvVar), "the app's api credential")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *out == "" {
		return fmt.Errorf("events: -out is required")
	}

	f, err := os.Create(*out)
	if err != nil {
		return err
	}
	defer f.Close()

	// SIGTERM is how the run script ends a phase; handle it so the tail is kept.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	// Attach with retries: the script starts this before the app on purpose,
	// so the first session:state transitions are not missed.
	var conn *websocket.Conn
	deadline := time.Now().Add(*wait)
	for {
		c, _, derr := websocket.Dial(ctx, *url, &websocket.DialOptions{
			Subprotocols: []string{apicred.Protocol, apicred.ProtocolPrefix + *credential},
		})
		if derr == nil {
			conn = c
			break
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("could not attach to %s within %s: %w", *url, *wait, derr)
		}
		time.Sleep(250 * time.Millisecond)
	}
	defer conn.CloseNow()
	// The frames are small; a low limit bounds a runaway payload.
	conn.SetReadLimit(1 << 20)

	enc := json.NewEncoder(f)
	fmt.Fprintf(os.Stderr, "events: attached to %s -> %s\n", *url, *out)
	for {
		_, data, rerr := conn.Read(ctx)
		if rerr != nil {
			if ctx.Err() != nil {
				return nil // phase ended; the file is complete
			}
			return fmt.Errorf("reading the event stream: %w", rerr)
		}
		rec := summarise(data)
		if rec == nil {
			continue
		}
		if err := enc.Encode(rec); err != nil {
			return err
		}
		// Synced per event so a kill cannot lose the most recent frames.
		_ = f.Sync()
	}
}

// eventRecord is one line of the capture. Deliberately narrow: storing whole
// payloads would be a second place for a credential to end up.
type eventRecord struct {
	At     string `json:"at"`
	Event  string `json:"event"`
	State  string `json:"state,omitempty"`
	Device string `json:"device,omitempty"`
	Play   *bool  `json:"is_playing,omitempty"`
}

func summarise(data []byte) *eventRecord {
	var frame struct {
		Event string          `json:"event"`
		Data  json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &frame); err != nil || frame.Event == "" {
		return nil
	}
	// The heartbeat is every-second noise and says nothing about a grant.
	if frame.Event == "aria:heartbeat" {
		return nil
	}
	rec := &eventRecord{At: time.Now().UTC().Format(time.RFC3339Nano), Event: signinproof.Redact(frame.Event)}

	var sess struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(frame.Data, &sess); err == nil && sess.State != "" {
		rec.State = signinproof.Redact(sess.State)
	}
	var pb struct {
		Device struct {
			Name string `json:"name"`
		} `json:"device"`
		IsPlaying *bool `json:"is_playing"`
	}
	if err := json.Unmarshal(frame.Data, &pb); err == nil {
		if pb.Device.Name != "" {
			rec.Device = signinproof.Redact(pb.Device.Name)
		}
		rec.Play = pb.IsPlaying
	}
	return rec
}
