// Package audiokeys keeps the keys that decrypt audio files between
// sessions (aria.fm-dpa4.9), so a song played before starts without asking
// the service for its key again: the service refuses keys asked for in
// quick succession, and every key it is not asked for is one it cannot
// refuse.
//
// Each key is sealed with AES-256-GCM under a master key held in the OS
// keyring, with the file id as additional data, so a row moved to another
// file, cut short or altered fails to open and is dropped. With no keyring
// nothing is kept: a plain key is never written. The engine checks every
// key it is given against the file before any audio plays, so a key that
// opens here but is wrong for the file costs one fresh request, not noise.
package audiokeys

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	"aria.fm/internal/store"
)

const (
	// FileLen and KeyLen are the sizes of a file id and of its key.
	FileLen = 20
	KeyLen  = 16
	// MasterLen is the size of the master key.
	MasterLen = 32
	// RecordLen is one key as the engine takes it: file id, then key.
	RecordLen = FileLen + KeyLen
)

// sealContext ties a sealed key to this use, besides its file.
var sealContext = []byte("aria.fm audio key v1:")

// Store is the table the keys live in (internal/store).
type Store interface {
	AudioKeys() ([]store.SealedKey, error)
	PutAudioKey(file, sealed []byte) error
	DeleteAudioKey(file []byte) error
	ClearAudioKeys() error
}

// Keeper seals, keeps and opens keys.
type Keeper struct {
	store Store
	aead  cipher.AEAD
}

// New returns a Keeper over store with master, which must be MasterLen
// bytes.
func New(st Store, master []byte) (*Keeper, error) {
	if len(master) != MasterLen {
		return nil, fmt.Errorf("audiokeys: master key is %d bytes, want %d", len(master), MasterLen)
	}
	block, err := aes.NewCipher(master)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Keeper{store: st, aead: aead}, nil
}

// NewMaster returns a fresh random master key.
func NewMaster() ([]byte, error) {
	m := make([]byte, MasterLen)
	if _, err := rand.Read(m); err != nil {
		return nil, err
	}
	return m, nil
}

func additional(file []byte) []byte {
	return append(append([]byte{}, sealContext...), file...)
}

func (k *Keeper) seal(file, key []byte) ([]byte, error) {
	nonce := make([]byte, k.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return k.aead.Seal(nonce, nonce, key, additional(file)), nil
}

var errUnopenable = errors.New("audiokeys: sealed key does not open")

func (k *Keeper) open(file, sealed []byte) ([]byte, error) {
	n := k.aead.NonceSize()
	if len(file) != FileLen || len(sealed) < n {
		return nil, errUnopenable
	}
	key, err := k.aead.Open(nil, sealed[:n], sealed[n:], additional(file))
	if err != nil || len(key) != KeyLen {
		return nil, errUnopenable
	}
	return key, nil
}

// Load opens every kept key, as records for the engine, and drops each row
// that does not open. dropped counts those.
func (k *Keeper) Load() (records []byte, kept, dropped int, err error) {
	rows, err := k.store.AudioKeys()
	if err != nil {
		return nil, 0, 0, err
	}
	for _, row := range rows {
		key, err := k.open(row.File, row.Sealed)
		if err != nil {
			dropped++
			_ = k.store.DeleteAudioKey(row.File)
			continue
		}
		records = append(records, row.File...)
		records = append(records, key...)
		kept++
	}
	return records, kept, dropped, nil
}

// Learned keeps a key the service gave, both in hex as the engine reports
// them.
func (k *Keeper) Learned(fileHex, keyHex string) error {
	file, err := decode(fileHex, FileLen)
	if err != nil {
		return err
	}
	key, err := decode(keyHex, KeyLen)
	if err != nil {
		return err
	}
	sealed, err := k.seal(file, key)
	if err != nil {
		return err
	}
	return k.store.PutAudioKey(file, sealed)
}

// Forgotten drops the key of a file whose kept key did not open it.
func (k *Keeper) Forgotten(fileHex string) error {
	file, err := decode(fileHex, FileLen)
	if err != nil {
		return err
	}
	return k.store.DeleteAudioKey(file)
}

// Clear drops every kept key.
func (k *Keeper) Clear() error { return k.store.ClearAudioKeys() }

func decode(s string, want int) ([]byte, error) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != want {
		return nil, fmt.Errorf("audiokeys: want %d hex bytes", want)
	}
	return b, nil
}
