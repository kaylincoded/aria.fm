package dialogue

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
)

type Store struct {
	mu       sync.RWMutex
	traces   []DialogueTrace
	capacity int
	next     int
	count    int
}

func NewStore(capacity int) *Store {
	return &Store{
		traces:   make([]DialogueTrace, capacity),
		capacity: capacity,
	}
}

func traceID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Store) Append(t DialogueTrace) string {
	if t.ID == "" {
		t.ID = traceID()
	}
	s.mu.Lock()
	s.traces[s.next] = t
	s.next = (s.next + 1) % s.capacity
	if s.count < s.capacity {
		s.count++
	}
	s.mu.Unlock()
	return t.ID
}

func (s *Store) Recent() []DialogueTrace {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.count == 0 {
		return nil
	}
	result := make([]DialogueTrace, s.count)
	start := s.next - s.count
	if start < 0 {
		start += s.capacity
	}
	for i := 0; i < s.count; i++ {
		result[i] = s.traces[(start+i)%s.capacity]
	}
	return result
}

func (s *Store) RecentSummaries() []TraceSummary {
	traces := s.Recent()
	if traces == nil {
		return nil
	}
	summaries := make([]TraceSummary, len(traces))
	for i, t := range traces {
		preview := ""
		if t.Line != nil {
			preview = t.Line.Text
			if len([]rune(preview)) > 60 {
				preview = string([]rune(preview)[:60]) + "…"
			}
		}
		winner := ""
		if t.ConflictResolution != nil {
			winner = t.ConflictResolution.Winner
		}
		summaries[i] = TraceSummary{
			ID:          t.ID,
			Timestamp:   t.Timestamp,
			EventType:   t.Event.Type,
			HostCount:   len(t.HostEvaluations),
			Winner:      winner,
			LinePreview: preview,
			DurationMs:  t.DurationMs,
		}
	}
	return summaries
}

func (s *Store) Get(id string) (DialogueTrace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, t := range s.traces {
		if t.ID == id {
			return t, nil
		}
	}
	return DialogueTrace{}, fmt.Errorf("trace %q not found", id)
}
