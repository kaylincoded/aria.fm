package main

import (
	"log"
	"sync"
	"time"
)

// quietLog is lib/logRejection for the failures of fire-and-forget backend
// calls: the UI keeps its last state either way, and the log says so once a
// minute per label, so a poll during an outage logs once, not every tick.
// Safe from any goroutine.
type quietLog struct {
	mu    sync.Mutex
	last  map[string]time.Time
	print func(format string, args ...any)
}

const quietFor = time.Minute

var failureLog = quietLog{print: log.Printf}

func (q *quietLog) log(now time.Time, label string, err error) {
	q.mu.Lock()
	prev, seen := q.last[label]
	if seen && now.Sub(prev) < quietFor {
		q.mu.Unlock()
		return
	}
	if q.last == nil {
		q.last = map[string]time.Time{}
	}
	q.last[label] = now
	q.mu.Unlock()
	q.print("native: %s: %v", label, err)
}

// logQuiet logs a failed call under label, muted as quietLog says.
func logQuiet(label string, err error) { failureLog.log(time.Now(), label, err) }
