package app

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"

	"aria.fm/internal/audiokeys"
	"aria.fm/internal/librespot"
	"aria.fm/internal/secretstore"
	"aria.fm/internal/work"
)

// Audio keys kept between sessions (aria.fm-dpa4.9): the engine asks the
// service for one key per song, the service refuses keys asked for in quick
// succession, and a song played before needs no new key. The keys are sealed
// under a master key in the OS keyring and kept in the metadata database;
// with no keyring nothing is kept.

// The engine's notes on keys, and its answer when it cannot take kept ones.
const keyLearned, keyForgotten = librespot.EventKeyLearned, librespot.EventKeyForgotten

var errKeysUnsupported = librespot.ErrRememberKeysUnsupported

// masterKeyName is the keyring entry of the master key.
const masterKeyName = "audio-keys"

// keyKeeper is the audiokeys.Keeper surface this file needs.
type keyKeeper interface {
	Load() (records []byte, kept, dropped int, err error)
	Learned(fileHex, keyHex string) error
	Forgotten(fileHex string) error
	Clear() error
}

// masterKeys is the keyring surface for the master key.
type masterKeys interface {
	GetLegacy(ctx context.Context, name string) ([]byte, bool, error)
	SetLegacy(ctx context.Context, name string, value []byte) error
	DeleteLegacy(ctx context.Context, name string) error
}

var _ masterKeys = secretstore.Keyring{}

// audioKeys returns the keeper, opening it the first time: the master key
// from the keyring, made there if it is not yet. Nil when there is no
// metadata database or no usable keyring, said once in the log.
func (a *App) audioKeys() keyKeeper {
	a.keysMu.Lock()
	defer a.keysMu.Unlock()
	if a.keys != nil || a.keysTried {
		return a.keys
	}
	a.keysTried = true
	if a.metaStore == nil || a.masterKeys == nil {
		sessionLog.Info("audio keys are not kept between sessions: no metadata database or keyring")
		return nil
	}
	master, err := a.masterKey()
	if err != nil {
		sessionLog.Info("audio keys are not kept between sessions: no usable keyring", "err", err)
		return nil
	}
	k, err := audiokeys.New(a.metaStore, master)
	if err != nil {
		sessionLog.Warn("audio keys are not kept between sessions", "err", err)
		return nil
	}
	a.keys = k
	return a.keys
}

func (a *App) masterKey() ([]byte, error) {
	stored, ok, err := a.masterKeys.GetLegacy(a.ctx, masterKeyName)
	if err != nil {
		return nil, err
	}
	if ok {
		master, err := hex.DecodeString(string(stored))
		if err == nil && len(master) == audiokeys.MasterLen {
			return master, nil
		}
		// Unreadable, so every sealed key is too: start again.
		sessionLog.Warn("the audio-key master key is unreadable; starting a new one")
		if a.metaStore != nil {
			_ = a.metaStore.ClearAudioKeys()
		}
	}
	master, err := audiokeys.NewMaster()
	if err != nil {
		return nil, err
	}
	if err := a.masterKeys.SetLegacy(a.ctx, masterKeyName, []byte(hex.EncodeToString(master))); err != nil {
		return nil, err
	}
	return master, nil
}

// seedAudioKeys hands the engine the kept keys, once per run: the engine
// keeps them for every session after.
func (a *App) seedAudioKeys() {
	a.keysMu.Lock()
	seeded := a.keysSeeded
	a.keysSeeded = true
	a.keysMu.Unlock()
	if seeded {
		return
	}
	k := a.audioKeys()
	if k == nil {
		return
	}
	records, kept, dropped, err := k.Load()
	if err != nil {
		sessionLog.Warn("load kept audio keys", "err", err)
		return
	}
	if dropped > 0 {
		sessionLog.Warn("dropped kept audio keys that did not open", "count", dropped)
	}
	if err := a.librespot.RememberKeys(records); err != nil {
		if errors.Is(err, errKeysUnsupported) {
			sessionLog.Info("this player build takes no kept audio keys")
		} else {
			sessionLog.Warn("hand over kept audio keys", "err", err)
		}
		return
	}
	sessionLog.Info("kept audio keys handed over", "count", kept)
}

// onEngineEvent is what the engine calls with each event. Its notes on audio
// keys go to audioKeyEvent, raw, because a learned one is the key itself,
// and nothing else sees them; every other event goes to
// the event handler, which only ever uses the payload redacted.
func (a *App) onEngineEvent(eventType int, payload string) {
	if a.audioKeyEvent(eventType, payload) {
		return
	}
	a.handleLibrespotEvent(eventType, payload)
}

// keyNote is one of the engine's notes on a key, queued for the writer.
type keyNote struct {
	learned bool
	payload string
}

// audioKeyEvent takes the engine's notes on keys learned and forgotten, and
// reports whether eventType was one. Neither payload is logged or emitted:
// a learned one carries the key. The notes arrive on the engine's own
// thread, mid-load, so they are queued and written by one goroutine, in
// order: a stale key's Forgotten must land before the fresh key's Learned.
func (a *App) audioKeyEvent(eventType int, payload string) bool {
	switch eventType {
	case keyLearned, keyForgotten:
	default:
		return false
	}
	a.keysWriter.Do(func() {
		a.keyNotes = make(chan keyNote, 512)
		work.Go(sessionLog, "keepAudioKeys", func() {
			for n := range a.keyNotes {
				a.keepAudioKey(n)
			}
		})
	})
	select {
	case a.keyNotes <- keyNote{learned: eventType == keyLearned, payload: payload}:
	default:
		sessionLog.Warn("audio key notes are backed up; one was not kept")
	}
	return true
}

func (a *App) keepAudioKey(n keyNote) {
	payload := n.payload
	var note struct{ File, Key string }
	if err := json.Unmarshal([]byte(payload), &note); err != nil {
		sessionLog.Warn("unreadable audio key note", "bytes", len(payload))
		return
	}
	k := a.audioKeys()
	if k == nil {
		return
	}
	var err error
	if n.learned {
		err = k.Learned(note.File, note.Key)
		sessionLog.Info("kept a new audio key", "file", note.File)
	} else {
		err = k.Forgotten(note.File)
		sessionLog.Info("a kept audio key did not open its file; dropped", "file", note.File)
	}
	if err != nil {
		sessionLog.Warn("keep audio key", "err", err)
	}
}

// clearAudioKeys drops every kept key and the master key, on sign-out.
func (a *App) clearAudioKeys() {
	if a.metaStore != nil {
		if err := a.metaStore.ClearAudioKeys(); err != nil {
			sessionLog.Warn("clear kept audio keys", "err", err)
		}
	}
	if a.masterKeys != nil {
		if err := a.masterKeys.DeleteLegacy(a.ctx, masterKeyName); err != nil {
			sessionLog.Warn("delete the audio-key master key", "err", err)
		}
	}
	a.keysMu.Lock()
	a.keys, a.keysTried = nil, false
	a.keysMu.Unlock()
}
