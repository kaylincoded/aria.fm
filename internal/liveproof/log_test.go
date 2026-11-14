package liveproof

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

func TestNarrowKeepsOnlyWhatTheAnalysesRead(t *testing.T) {
	ps := &types.PlaybackState{
		Device:    types.Device{Name: "aria.fm (nova)", ID: "dev-123"},
		IsPlaying: true, ProgressMs: 0,
		Item: &types.Track{ID: "t1", Name: "Coyote", URI: "provider:track:abc", DurationMs: 210000,
			Artists: []types.Artist{{Name: "Someone"}}, Album: types.Album{Name: "An Album"}},
	}
	cases := []struct {
		name  string
		event string
		data  any
		want  string
	}{
		{"playback keeps the track, the clock and the device name, and no more", "playback:state", ps,
			`{"is_playing":true,"progress_ms":0,"item":{"name":"Coyote","uri":"provider:track:abc","duration_ms":210000},"device":{"name":"aria.fm (nova)"}}`},
		{"a blank snapshot is still a paused one", "playback:state", &types.PlaybackState{},
			`{"is_playing":false,"progress_ms":0}`},
		{"session keeps the lifecycle and its countdown", "session:state",
			app.SessionStatePayload{State: app.SessionReconnecting, Attempt: 2, MaxAttempts: 4, NextRetryInMs: 5000},
			`{"state":"reconnecting","attempt":2,"max_attempts":4,"next_retry_in_ms":5000}`},
		{"reach keeps the instant and the error", "reach:state",
			app.ReachStatePayload{State: app.ReachLost, LastOKUnixMs: 1700000000000, Failures: 3, LastError: "context deadline exceeded"},
			`{"state":"lost","last_ok_unix_ms":1700000000000,"failures":3,"last_error":"context deadline exceeded"}`},
		{"volume keeps its number, zero included", "volume:local", 0, `0`},
		{"an error topic keeps its sentence", "connect:error", "session refused", `"session refused"`},
		{"a player event's library payload is dropped", "player:end-of-track", `{"track_id":"abc"}`, ``},
		{"a number on any other topic is dropped", "queue:state", 3, ``},
		{"a payload with none of the names is nothing", "queue:state", &types.Queue{Queued: 2}, ``},
		{"no payload is nothing", "connect:connected", nil, ``},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(Narrow(tc.event, tc.data)); got != tc.want {
				t.Errorf("Narrow(%s)\n got %s\nwant %s", tc.event, got, tc.want)
			}
		})
	}
}

func TestNarrowRedactsAnErrorThatCarriesACredential(t *testing.T) {
	tok := "BQD" + strings.Repeat("xY7_kP2q", 12)
	got := string(Narrow("reach:state", app.ReachStatePayload{State: app.ReachLost, LastError: "401 Authorization: Bearer " + tok}))
	if strings.Contains(got, tok) {
		t.Fatalf("the token reached the rig log: %s", got)
	}
	got = string(Narrow("connect:error", "bad token "+tok))
	if strings.Contains(got, tok) {
		t.Fatalf("the token reached the rig log: %s", got)
	}
}

func TestSinkLinesReadBackInTimeOrder(t *testing.T) {
	var buf bytes.Buffer
	clock := time.UnixMilli(1_000_000)
	s := NewSink(&buf, func() time.Time { return clock })
	s.Event("reach:state", app.ReachStatePayload{State: app.ReachLost})
	clock = clock.Add(250 * time.Millisecond)
	vol := 40
	s.Sample(time.UnixMilli(999_500), UI{Frame: 999_400, Banner: "unreachable", Volume: &vol, Play: "Pause"})
	s.Command(time.UnixMilli(1_000_100), Cmd{Name: "pause"})
	s.Event("volume:local", 40)
	buf.WriteString("{not json\n")

	lg, err := ReadLog(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if lg.Bad != 1 {
		t.Errorf("Bad = %d, want the one torn line", lg.Bad)
	}
	if len(lg.Frames) != 2 || lg.Frames[0].D.State != "lost" || lg.Frames[0].T != 1_000_000 {
		t.Fatalf("frames: %+v", lg.Frames)
	}
	if lg.Frames[1].Num == nil || *lg.Frames[1].Num != 40 || lg.Frames[1].T != 1_000_250 {
		t.Errorf("volume frame: %+v", lg.Frames[1])
	}
	if len(lg.Samples) != 1 || lg.Samples[0].Banner != "unreachable" || *lg.Samples[0].Volume != 40 || lg.Samples[0].T != 999_500 {
		t.Errorf("samples: %+v", lg.Samples)
	}
	if len(lg.Cmds) != 1 || lg.Cmds[0].Name != "pause" || lg.Cmds[0].T != 1_000_100 || lg.Cmds[0].Ms != 150 {
		t.Errorf("cmds: %+v", lg.Cmds)
	}
}
