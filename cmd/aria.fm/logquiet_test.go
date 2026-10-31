package main

import (
	"errors"
	"testing"
	"time"
)

// lib/logRejection: repeats of one label are muted for a minute, so a poll
// during an outage logs once, not every tick.
func TestLogQuietMutesRepeatsForAMinute(t *testing.T) {
	var lines []string
	q := quietLog{print: func(format string, args ...any) { lines = append(lines, format) }}
	t0 := time.Unix(0, 0)
	err := errors.New("down")
	q.log(t0, "GetQueue", err)
	q.log(t0.Add(30*time.Second), "GetQueue", err)
	q.log(t0.Add(30*time.Second), "GetCacheStats", err) // another label isn't muted
	q.log(t0.Add(61*time.Second), "GetQueue", err)
	if len(lines) != 3 {
		t.Fatalf("%d lines logged, want 3", len(lines))
	}
}
