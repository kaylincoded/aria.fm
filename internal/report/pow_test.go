package report

import (
	"context"
	"strconv"
	"testing"
	"time"
)

// Vectors from the report service's own solver (aria.fm-report,
// src/challenge.ts solve): the app must find the same first nonce, or the
// two disagree about the work.
func TestSolveMatchesTheService(t *testing.T) {
	for _, v := range []struct {
		challenge  string
		difficulty int
		nonce      string
	}{
		{"a.b", 8, "eh"},
		{"eyJpZCI6InRlc3QifQ.c2ln", 12, "ahw"},
		{"x.y", 16, "yml"},
	} {
		got, err := Solve(context.Background(), v.challenge, v.difficulty)
		if err != nil || got != v.nonce {
			t.Errorf("Solve(%q, %d) = %q, %v; want %q", v.challenge, v.difficulty, got, err, v.nonce)
		}
	}
}

func TestSolveStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := Solve(ctx, "a.b", 60); err == nil {
		t.Fatal("want an error from a cancelled solve")
	}
}

func TestSolveRefusesAnAbsurdDifficulty(t *testing.T) {
	if _, err := Solve(context.Background(), "a.b", 64); err == nil {
		t.Fatal("want an error for difficulty 64")
	}
}

// The service asks for 20 bits; this is what that costs the listener.
func BenchmarkSolveAtTheServiceDifficulty(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if _, err := Solve(context.Background(), "eyJpZCI6ImJlbmNoIn0.c2ln"+strconv.Itoa(i), 20); err != nil {
			b.Fatal(err)
		}
	}
}
