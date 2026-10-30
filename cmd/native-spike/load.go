package main

import (
	"log"
	"time"
)

// loaded is one value fetched from the backend: what lib/entityCache and the
// pages' useEffect fetches hold. It belongs to the main thread.
type loaded struct {
	v       any
	err     error
	done    bool
	started time.Time
}

// load returns the value under key, fetching it beside the main thread the
// first time it is asked for: v is the zero value and done false until it
// arrives, and the window redraws when it does. Keys name what is fetched,
// as "album:<id>"; forget drops one so the next load fetches it again.
func load[T any](s *shell, key string, fetch func(b Backend) (T, error)) (v T, done bool, err error) {
	if e, ok := s.cache[key]; ok {
		if e.done {
			if t, ok := e.v.(T); ok {
				v = t
			}
			return v, true, e.err
		}
		return v, false, nil
	}
	e := &loaded{started: time.Now()}
	s.cache[key] = e
	b := s.b
	go func() {
		got, err := fetch(b)
		if err != nil {
			log.Printf("native: load %s: %v", key, err)
		}
		s.update(func() {
			if s.cache[key] != e {
				return // forgotten meanwhile
			}
			e.v, e.err, e.done = got, err, true
		})
	}()
	return v, false, nil
}

// forget drops a loaded value, so the next load fetches it again.
func (s *shell) forget(key string) { delete(s.cache, key) }

// peek returns a loaded value without fetching it.
func peek[T any](s *shell, key string) (v T, ok bool) {
	if e, found := s.cache[key]; found && e.done && e.err == nil {
		v, ok = e.v.(T)
	}
	return v, ok
}
