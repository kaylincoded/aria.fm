package window

import (
	"strings"
	"time"
)

// loaded is one value fetched from the backend: what lib/entityCache and the
// pages' useEffect fetches hold. It belongs to the main thread.
type loaded struct {
	v       any
	err     error
	done    bool
	started time.Time
	// asked is the frame each asker last asked for this entry on, kept while
	// it loads and after it failed (never for a value in hand): what tells a
	// page still showing a failure from one that has just mounted
	// (aria.fm-i24e.19.1).
	asked map[string]uint64
}

// load returns the value under key, fetching it beside the main thread the
// first time it is asked for: v is the zero value and done false until it
// arrives, and the window redraws when it does. Keys name what is fetched,
// as "album:<id>"; forget drops one so the next load fetches it again.
//
// A value is kept for the session. A failure is not (aria.fm-i24e.19.1): it
// is shown to whoever was asking when it landed, for as long as they go on
// asking, and anyone else fetches again — a page opened anew, a tab picked
// again, a menu or the palette opened again, a link hovered again, each of
// which was a mount in the 0.8.x app, where lib/entityCache evicted a
// rejection "so subsequent visits retry" and lib/userContext left a failed
// list unloaded "so a later ensure retries". The frame loop is never the retry
// timer: whoever asks on every frame sees one failure until they stop.
func load[T any](s *Shell, key string, fetch func(b Backend) (T, error)) (v T, done bool, err error) {
	var asked map[string]uint64
	if e, ok := s.cache[key]; ok {
		switch {
		case !e.done:
			if e.asked != nil {
				e.asked[s.asker] = s.frame
			}
			return v, false, nil
		case e.err == nil:
			if t, ok := e.v.(T); ok {
				v = t
			}
			return v, true, nil
		}
		if last, seen := e.asked[s.asker]; seen && last+1 >= s.frame {
			e.asked[s.asker] = s.frame
			return v, true, e.err
		}
		// The askers still showing the failure keep their place, so the
		// fetch this asker starts isn't started again by each of them.
		asked = e.asked
	}
	if asked == nil {
		asked = map[string]uint64{}
	}
	asked[s.asker] = s.frame
	e := &loaded{started: time.Now(), asked: asked}
	s.cache[key] = e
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
			if err == nil {
				e.asked = nil
			}
		})
	})
	return v, false, nil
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
// is fetched again for an asker that wasn't asking a frame ago (load).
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
