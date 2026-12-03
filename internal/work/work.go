// Package work runs one-shot background work so that a panic in it is
// reported and contained instead of ending the app (aria.fm-supe.4).
//
// One-shot work is a goroutine that does one thing and ends: a fetch whose
// answer updates the window, a retry, a menu action, a reconnect attempt.
// If it panics, what it was doing is lost, and nothing else is. A
// long-lived loop (the playback and reach loops) is not one-shot work and
// is started with a plain go statement: if it dies, the app must not stay
// up looking alive with a dead player loop, so its panic still ends the
// process, with the crash in aria.log.
package work

import (
	"fmt"
	"log/slog"
	"runtime/debug"

	"aria.fm/internal/logx"
)

// Go runs fn in a new goroutine, recovering a panic in it as Recover does.
// what names the work in the report.
func Go(log *slog.Logger, what string, fn func()) {
	go func() {
		defer Recover(log, what)
		fn()
	}()
}

// Recover, deferred at the top of one-shot work, turns a panic in it into
// an ERROR line on log with the panic's value and its stack, and lets the
// goroutine end. It must be called directly by defer, or it recovers
// nothing.
func Recover(log *slog.Logger, what string) {
	if v := recover(); v != nil {
		log.Error("panic in "+what+", recovered: the work it was doing is lost",
			"panic", fmt.Sprint(v), logx.BlockKey, string(debug.Stack()))
	}
}
