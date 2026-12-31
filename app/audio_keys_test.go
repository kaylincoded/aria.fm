package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"aria.fm/internal/logx"
	"aria.fm/internal/store"
)

// fakeMasterKeys is a keyring holding the master key, or failing.
type fakeMasterKeys struct {
	mu      sync.Mutex
	entries map[string][]byte
	err     error
	deleted int
}

func (f *fakeMasterKeys) GetLegacy(_ context.Context, name string) ([]byte, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, false, f.err
	}
	v, ok := f.entries[name]
	return v, ok, nil
}

func (f *fakeMasterKeys) SetLegacy(_ context.Context, name string, value []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	if f.entries == nil {
		f.entries = map[string][]byte{}
	}
	f.entries[name] = value
	return nil
}

func (f *fakeMasterKeys) DeleteLegacy(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted++
	delete(f.entries, name)
	return nil
}

const (
	testFileHex = "abababababababababababababababababababab"
	testKeyHex  = "0102030405060708090a0b0c0d0e0f10"
)

func learnedNote() string {
	return `{"track":"0000000000000000000000","file":"` + testFileHex + `","key":"` + testKeyHex + `"}`
}

func keyApp(t *testing.T, st *store.Store, keys *fakeMasterKeys) (*App, *fakePlayer, *recordingEmitter) {
	t.Helper()
	lrs := &fakePlayer{}
	emit := &recordingEmitter{}
	a := &App{ctx: context.Background(), librespot: lrs, emit: emit, metaStore: st}
	if keys != nil {
		a.masterKeys = keys
	}
	return a, lrs, emit
}

func memStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func keptRows(t *testing.T, st *store.Store) int {
	t.Helper()
	rows, err := st.AudioKeys()
	if err != nil {
		t.Fatal(err)
	}
	return len(rows)
}

// waitRows waits for the writer goroutine to bring the table to want rows.
func waitRows(t *testing.T, st *store.Store, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for keptRows(t, st) != want {
		if time.Now().After(deadline) {
			t.Fatalf("%d kept keys, want %d", keptRows(t, st), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// aria.fm-dpa4.9: a key the service gave is kept, and the next run hands it
// to the engine before the session starts, so the song needs no new key.
func TestALearnedKeyReachesTheNextRun(t *testing.T) {
	st, keys := memStore(t), &fakeMasterKeys{}
	a, _, _ := keyApp(t, st, keys)

	a.onEngineEvent(keyLearned, learnedNote())
	waitRows(t, st, 1)

	next, lrs, _ := keyApp(t, st, keys)
	next.seedAudioKeys()
	next.seedAudioKeys() // once per run

	if len(lrs.remembered) != 1 {
		t.Fatalf("handed over %d batches, want 1", len(lrs.remembered))
	}
	want := testFileHex + testKeyHex
	if got := hexOf(lrs.remembered[0]); got != want {
		t.Fatalf("handed over %s, want %s", got, want)
	}
}

func hexOf(b []byte) string {
	const digits = "0123456789abcdef"
	var s strings.Builder
	for _, c := range b {
		s.WriteByte(digits[c>>4])
		s.WriteByte(digits[c&0xf])
	}
	return s.String()
}

// The note carries the key itself: it must reach neither the log nor the UI.
func TestALearnedKeyNeverReachesTheLogOrTheUI(t *testing.T) {
	var logged bytes.Buffer
	restore, err := logx.Install(&logged, "debug")
	if err != nil {
		t.Fatal(err)
	}
	defer restore()
	st := memStore(t)
	a, _, emit := keyApp(t, st, &fakeMasterKeys{})

	a.onEngineEvent(keyLearned, learnedNote())
	waitRows(t, st, 1)
	// And straight into the handler, as an older registration would.
	a.handleLibrespotEvent(keyLearned, learnedNote())

	if strings.Contains(logged.String(), testKeyHex) {
		t.Errorf("the key reached the log:\n%s", logged.String())
	}
	emit.mu.Lock()
	for _, e := range emit.events {
		if strings.Contains(fmt.Sprint(e.data), testKeyHex) {
			t.Errorf("the key reached the UI in %s: %v", e.name, e.data)
		}
	}
	emit.mu.Unlock()
	if got := safePayload(keyLearned, learnedNote()); strings.Contains(got, testKeyHex) {
		t.Errorf("safePayload passes the key: %s", got)
	}
}

// A kept key that did not open its file is dropped, and a fresh one that
// follows it is kept: the two notes are written in order.
func TestAStaleKeyIsDroppedAndTheFreshOneKept(t *testing.T) {
	st := memStore(t)
	a, _, _ := keyApp(t, st, &fakeMasterKeys{})
	a.onEngineEvent(keyLearned, learnedNote())
	waitRows(t, st, 1)

	for i := 0; i < 50; i++ {
		a.onEngineEvent(keyForgotten, `{"file":"`+testFileHex+`"}`)
		a.onEngineEvent(keyLearned, learnedNote())
	}
	a.onEngineEvent(keyForgotten, `{"file":"`+testFileHex+`"}`)
	waitRows(t, st, 0)
	a.onEngineEvent(keyLearned, learnedNote())
	waitRows(t, st, 1)
}

// With no keyring nothing is kept and nothing is handed over: the player
// asks for every key, as before.
func TestWithNoKeyringNothingIsKept(t *testing.T) {
	st := memStore(t)
	a, lrs, _ := keyApp(t, st, &fakeMasterKeys{err: errors.New("no secret service")})

	a.onEngineEvent(keyLearned, learnedNote())
	a.seedAudioKeys()
	time.Sleep(50 * time.Millisecond)

	if n := keptRows(t, st); n != 0 {
		t.Fatalf("%d keys kept with no keyring", n)
	}
	if len(lrs.remembered) != 0 {
		t.Fatalf("handed over keys with no keyring")
	}
}

// A master key the keyring returns unreadable starts again: the old rows
// could not open anyway.
func TestAnUnreadableMasterKeyStartsAgain(t *testing.T) {
	st, keys := memStore(t), &fakeMasterKeys{}
	a, _, _ := keyApp(t, st, keys)
	a.onEngineEvent(keyLearned, learnedNote())
	waitRows(t, st, 1)
	keys.entries[masterKeyName] = []byte("not hex")

	next, lrs, _ := keyApp(t, st, keys)
	next.seedAudioKeys()

	if n := keptRows(t, st); n != 0 {
		t.Fatalf("%d rows left under a lost master key", n)
	}
	if len(lrs.remembered) != 1 || len(lrs.remembered[0]) != 0 {
		t.Fatalf("handed over %v, want one empty batch", lrs.remembered)
	}
}

// Signing out takes the kept keys and the master key with it.
func TestSignOutDropsKeptAudioKeys(t *testing.T) {
	a, _, _, _ := credApp(t)
	st, keys := memStore(t), &fakeMasterKeys{}
	a.metaStore, a.masterKeys = st, keys
	a.onEngineEvent(keyLearned, learnedNote())
	waitRows(t, st, 1)

	if err := a.SignOut(); err != nil {
		t.Fatalf("SignOut: %v", err)
	}

	if n := keptRows(t, st); n != 0 {
		t.Errorf("%d kept keys survived sign-out", n)
	}
	if _, ok := keys.entries[masterKeyName]; ok || keys.deleted == 0 {
		t.Error("the master key survived sign-out")
	}
}
