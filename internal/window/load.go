package window

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// loaded is one value fetched from the backend: what lib/entityCache and the
// pages' useEffect fetches hold. It belongs to the main thread.
type loaded struct {
	v       any
	err     error
	done    bool
	started time.Time
	// held counts, by asker, the scopes holding this entry on screen while
	// it loads or after it failed: a binding or a component that asked for
	// it and has not gone or run again since. freed is the presented frame
	// (Shell.presented) each asker's count last fell to nothing. Together
	// they tell a page still showing a failure from one that has just
	// mounted (aria.fm-i24e.19.1, aria.fm-gt8g). A fetch made again for a
	// new asker shares both with the entry it replaces.
	held  map[string]int
	freed map[string]uint64
}

// load returns the value under key, fetching it beside the main thread the
// first time it is asked for: v is the zero value and done false until it
// arrives, and the window redraws when it does. Keys name what is fetched,
// as "album:<id>"; forget drops one so the next load fetches it again.
//
// A value is kept for the session. A failure is not (aria.fm-i24e.19.1): it
// is shown to whoever was asking when it landed, for as long as they go on
// showing it, and anyone else fetches again — a page opened anew, a tab
// picked again, a menu or the palette opened again, a link hovered again,
// each of which was a mount in the 0.8.x app, where lib/entityCache evicted
// a rejection "so subsequent visits retry" and lib/userContext left a
// failed list unloaded "so a later ensure retries". Nothing on a timer
// retries: whoever goes on showing a failure sees it until they go.
//
// v0.11 told the two apart by frames: an asker that asked a frame ago was
// still drawn. A 1.0 view asks from a binding, which runs again after each
// write, or a component, made once: so an asker holds what it asked for
// from the scope it asked in until that scope goes or runs again
// (ui.OnCleanup), and one whose hold ended in an earlier presented frame
// is a new asker. A binding running again lets go and asks again in the
// same frame, and keeps its failure. An ask from outside any scope (a
// handler, as a hover's warm or a menu built as it opens) holds nothing,
// and is a new asker every time (aria.fm-gt8g).
func load[T any](s *Shell, key string, fetch func(b Backend) (T, error)) (v T, done bool, err error) {
	var held map[string]int
	var freed map[string]uint64
	if e, ok := s.cache[key]; ok {
		switch {
		case e.done && e.err == nil:
			if t, ok := e.v.(T); ok {
				v = t
			}
			return v, true, nil
		case !e.done:
			s.hold(e)
			return v, false, nil
		case s.holding(e):
			s.hold(e)
			return v, true, e.err
		}
		// The askers still showing the failure keep their holds, so the
		// fetch this asker starts isn't started again by each of them.
		held, freed = e.held, e.freed
	}
	if held == nil {
		held, freed = map[string]int{}, map[string]uint64{}
	}
	e := &loaded{started: time.Now(), held: held, freed: freed}
	s.cache[key] = e
	s.hold(e)
	b := s.b
	background(func() {
		got, err := fetch(b)
		if err != nil {
			logQuiet("load "+key, err)
		}
		s.update(func() {
			if s.cache[key] != e {
				return // forgotten meanwhile
			}
			e.v, e.err, e.done = got, err, true
		})
	})
	return v, false, nil
}

// holding reports whether the asker asking now holds e: a scope of its
// still asks for it, or let go of it in the frame being made, as a binding
// running again does just before it asks again.
func (s *Shell) holding(e *loaded) bool {
	if e.held[s.asker] > 0 {
		return true
	}
	at, ok := e.freed[s.asker]
	return ok && at == s.presented
}

// hold has the scope being made or run hold e for the asker asking now,
// until it goes or runs again. Outside any scope it holds nothing.
func (s *Shell) hold(e *loaded) {
	if !inScope() {
		return
	}
	who, held, freed := s.asker, e.held, e.freed
	held[who]++
	ui.OnCleanup(func() {
		if held[who]--; held[who] <= 0 {
			delete(held, who)
			freed[who] = s.presented
		}
	})
}

// inScope reports whether a scope is being made or run that a cleanup can
// belong to: a component's body, a binding, an effect, a watch's apply.
// A handler has none, and MyGo says so only by refusing what needs one,
// as an AsyncSource (aria.fm-gt8g).
func inScope() (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	ui.NewAsyncSource[struct{}]()
	return true
}

// renew fetches the value under key again and puts what comes back in its
// place, the value in hand standing until then: for what changes behind a
// page that should not blink while it is read again (aria.fm-wl67.8). A key
// with no value in hand is left to load, and a renewal that fails leaves
// the value it had.
func renew[T any](s *Shell, key string, fetch func(b Backend) (T, error)) {
	e, ok := s.cache[key]
	if !ok || !e.done || e.err != nil {
		return
	}
	b := s.b
	background(func() {
		got, err := fetch(b)
		if err != nil {
			logQuiet("renew "+key, err)
			return
		}
		s.update(func() {
			if s.cache[key] == e {
				e.v = got
			}
		})
	})
}

// asking names who asks for the loads made until the func it returns runs:
// a page's slot in the stack, a Library tab, a menu, a hover. A failed load
// is fetched again for an asker that holds it no longer (load).
func (s *Shell) asking(who string) (done func()) {
	prev := s.asker
	s.asker = who
	return func() { s.asker = prev }
}

// forget drops a loaded value, so the next load fetches it again.
func (s *Shell) forget(key string) { delete(s.cache, key) }

// forgetUnder drops every loaded value whose key begins with prefix: all
// that was read of something that is gone.
func (s *Shell) forgetUnder(prefix string) {
	for key := range s.cache {
		if strings.HasPrefix(key, prefix) {
			delete(s.cache, key)
		}
	}
}

// retry drops key if its fetch failed and leaves a value in hand alone:
// lib/userContext's ensure, for the places that ensure on something other
// than a mount (a keystroke in the Library filter).
func (s *Shell) retry(key string) {
	if e, ok := s.cache[key]; ok && e.done && e.err != nil {
		delete(s.cache, key)
	}
}

// peek returns a loaded value without fetching it.
func peek[T any](s *Shell, key string) (v T, ok bool) {
	if e, found := s.cache[key]; found && e.done && e.err == nil {
		v, ok = e.v.(T)
	}
	return v, ok
}
