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
//
// This is the witness the C-2 contract needs and a screen recording cannot
// give: "connect:connected" comes from librespot's session, which spclient
// will not open for an Aria-id bearer (internal/auth/defaults.go, verified
// 2026-08-10), so it cannot be produced by the Web API grant at any volume of
// successful API calls. A recording shows a user clicking and a track
// playing; this shows WHICH grant made it happen.
//
// It also carries the active Connect device name out of playback:state, which
// is what separates "Aria is playing" from "something is playing and Aria can
// see it" — the second being entirely within grant 1's power and the reason
// the contract says an API call is not sufficient evidence.
//
// Every payload goes through Redact on the way to disk. Nothing on this
// stream is supposed to carry credential material and nothing does today;
// the artifact should not have to rely on that staying true.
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

	// SIGTERM is how the run script ends a phase, and a phase that ends by
	// losing its buffered tail is a phase whose evidence has a hole in it.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	// Attach with retries: the script starts this before the app, on
	// purpose. Attaching after the app is up would miss the very first
	// session:state transitions, and "the instrument was not watching yet"
	// is indistinguishable in the artifact from "it did not happen".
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
	// The frames are small; a low limit keeps a runaway payload from
	// becoming this process's problem.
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
		// Synced per event, not per phase: the capture is read alongside a
		// recording, and a buffered tail lost to a kill is a hole in the
		// evidence exactly where the interesting frames are.
		_ = f.Sync()
	}
}

// eventRecord is one line of the capture. Deliberately narrow: the event
// name, the two fields the contract turns on, and nothing else. A capture
// that stored whole payloads would be a second place for a credential to
// end up, and there is no question C-2 asks that the rest of a payload
// answers.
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
