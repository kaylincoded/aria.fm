package scrobble

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// Outbox is the listens owed to one service, oldest first, in a file that
// survives a restart and a stretch offline (aria.fm-becq). It is safe for
// concurrent use.
type Outbox struct {
	path string

	mu    sync.Mutex
	state outboxFile
}

type outboxFile struct {
	Version int      `json:"version"`
	Listens []Listen `json:"listens"`
	// Refused counts the listens the service would not take, and
	// LastRefusal says why the latest was refused: dropped from the queue
	// but never silently.
	Refused     int    `json:"refused,omitempty"`
	LastRefusal string `json:"last_refusal,omitempty"`
}

const outboxVersion = 1

// MaxQueued bounds an outbox: past it the oldest listens are refused, and
// counted, rather than let the file grow without end.
const MaxQueued = 20_000

// OpenOutbox opens the outbox at path, empty when the file does not exist.
// An unreadable file is moved aside and reported, never overwritten.
func OpenOutbox(path string) (*Outbox, error) {
	b := &Outbox{path: path}
	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return b, nil
	case err != nil:
		return nil, fmt.Errorf("scrobble: read %s: %w", path, err)
	}
	if err := json.Unmarshal(raw, &b.state); err != nil {
		aside := path + ".unreadable"
		_ = os.Rename(path, aside)
		return b, fmt.Errorf("scrobble: %s was unreadable and was kept as %s: %w", path, aside, err)
	}
	return b, nil
}

// Add queues listens not already queued. It saves before it returns.
func (b *Outbox) Add(ls ...Listen) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	have := make(map[string]bool, len(b.state.Listens))
	for _, l := range b.state.Listens {
		have[l.Key] = true
	}
	added := false
	for _, l := range ls {
		if have[l.Key] {
			continue
		}
		have[l.Key] = true
		b.state.Listens = append(b.state.Listens, l)
		added = true
	}
	if !added {
		return nil
	}
	if over := len(b.state.Listens) - MaxQueued; over > 0 {
		b.state.Listens = b.state.Listens[over:]
		b.state.Refused += over
		b.state.LastRefusal = "Too many plays waiting; the oldest were let go."
	}
	return b.saveLocked()
}

// Peek returns up to n listens from the front, oldest first.
func (b *Outbox) Peek(n int) []Listen {
	b.mu.Lock()
	defer b.mu.Unlock()
	n = min(n, len(b.state.Listens))
	return append([]Listen(nil), b.state.Listens[:n]...)
}

// Drop removes the listens with these keys, which the service now has
// or refused for good.
func (b *Outbox) Drop(keys ...string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	gone := make(map[string]bool, len(keys))
	for _, k := range keys {
		gone[k] = true
	}
	kept := b.state.Listens[:0]
	for _, l := range b.state.Listens {
		if !gone[l.Key] {
			kept = append(kept, l)
		}
	}
	b.state.Listens = kept
	return b.saveLocked()
}

// Refuse counts n listens the service refused, and why.
func (b *Outbox) Refuse(n int, reason string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.state.Refused += n
	b.state.LastRefusal = reason
	return b.saveLocked()
}

// Len is how many listens are waiting.
func (b *Outbox) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.state.Listens)
}

// Refused is how many listens the service refused, and why the latest was.
func (b *Outbox) Refused() (int, string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state.Refused, b.state.LastRefusal
}

// Clear empties the outbox and forgets its refusals, for a listener who
// disconnects the service.
func (b *Outbox) Clear() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.state = outboxFile{}
	return b.saveLocked()
}

// saveLocked writes the file whole and renames it into place, so a crash
// leaves the old outbox or the new one, never half of one.
func (b *Outbox) saveLocked() error {
	if b.path == "" {
		return nil
	}
	b.state.Version = outboxVersion
	raw, err := json.Marshal(b.state)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(b.path), 0o700); err != nil {
		return fmt.Errorf("scrobble: %w", err)
	}
	tmp := b.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("scrobble: save outbox: %w", err)
	}
	if err := os.Rename(tmp, b.path); err != nil {
		return fmt.Errorf("scrobble: save outbox: %w", err)
	}
	return nil
}
