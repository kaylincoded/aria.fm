package main

import (
	"log"
	"strings"

	"aria.fm/app"
)

// playToggle is lib/playToggle's in-flight guard (aria.fm-e5ok). Overlapping
// transport calls from rapid clicks left the player in neither the requested
// state nor the one the bar showed.
//
// Latest intent wins: at most one call is in flight; clicks during it
// collapse into one remembered intent, sent afterwards only if it differs
// from what was just sent. N rapid clicks cost at most two calls and end on
// the state of the last click. It belongs to the main thread; the shell
// sends what request and settled return.
type playToggle struct {
	inFlight bool
	queued   *bool
}

// request asks for want (true = playing). It returns the call to send now,
// or ok false when the click was folded into the call already out.
func (p *playToggle) request(want bool) (send, ok bool) {
	if p.inFlight {
		p.queued = &want
		return false, false
	}
	p.inFlight = true
	return want, true
}

// settled is told the call for sent returned with err. It returns the
// reconciling call to send, if the listener changed their mind meanwhile.
// After a failure the follow-up would almost certainly fail the same way
// (device gone, session down), so the queued intent is dropped.
func (p *playToggle) settled(sent bool, err error) (next, ok bool) {
	q := p.queued
	p.queued = nil
	if err != nil || q == nil || *q == sent {
		p.inFlight = false
		return false, false
	}
	return *q, true
}

// requestPlay sends want through the guard.
func (s *shell) requestPlay(want bool) {
	if w, ok := s.playTog.request(want); ok {
		s.sendPlay(w)
	}
}

func (s *shell) sendPlay(want bool) {
	b := s.b
	go func() {
		var err error
		if want {
			err = b.Resume()
		} else {
			err = b.Pause()
		}
		s.update(func() {
			if err != nil {
				s.quietFailure("play", err)
			}
			if next, ok := s.playTog.settled(want, err); ok {
				s.sendPlay(next)
			}
		})
	}()
}

// runQuiet is App.tsx's: a transport call whose failure toasts without
// disabling anything.
func (s *shell) runQuiet(name string, fn func() error) {
	go func() {
		if err := fn(); err != nil {
			s.update(func() { s.quietFailure(name, err) })
		}
	}()
}

// quietFailure logs a transport failure and toasts it, unless it needs no
// word: a 403 "Restriction violated" means the command raced state (Pause
// while paused) and the next tick reconciles; the banner already covers an
// unhealthy session, and a dead backend (aria.fm-ry1t).
func (s *shell) quietFailure(name string, err error) {
	log.Printf("native: %s: %v", name, err)
	msg := err.Error()
	if strings.Contains(msg, "403") && strings.Contains(msg, "Restriction violated") {
		return
	}
	switch s.acct.session {
	case string(app.SessionReconnecting), string(app.SessionDisconnected):
		return
	}
	if s.transportMode() == transportDown {
		return
	}
	s.toast(formatError(err, ""), toastError, "")
}
