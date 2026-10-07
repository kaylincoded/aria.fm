package secretstore

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"aria.fm/sdk/host"
)

// dirName is the subdir under os.UserConfigDir() holding Aria's on-disk
// secrets, matching internal/settings so both live in one place.
const dirName = "aria.fm"

// fileName is the secrets file under os.UserConfigDir()/aria.fm, a sibling of
// settings.json. Separate file, not a settings section: settings.json is
// written 0644 and is the kind of thing a user pastes into a bug report.
const fileName = "secrets.json"

// File stores secrets in a plain JSON file, mode 0600, for sessions with no
// usable OS keyring. On FreeBSD and minimal Linux WM sessions that is the
// normal case, not a corner case: there is no default Secret Service, and
// requiring one would mean re-authenticating on every launch.
//
// It is deliberately NOT encrypted. A passphrase would have to be entered at
// every launch — reintroducing exactly the friction this exists to remove —
// and a key derived from the machine and stored beside the data protects
// against nothing while making the threat model harder to reason about. The
// protection here is filesystem permissions: 0600 in the user's own config
// dir, the same posture as the SSH private keys two directories over. Anything
// that can read this file can already read those.
//
// Entry names match Keyring's, so the two stores can be reasoned about
// together: "providers/<id>/<key>" for provider secrets, and the bare legacy
// names for pre-provider entries.
type File struct {
	mu   sync.Mutex
	path string
}

var (
	_ host.SecretBackend       = (*File)(nil)
	_ host.LegacySecretBackend = (*File)(nil)
)

// NewFile returns the file store at os.UserConfigDir()/aria.fm/secrets.json.
// The file is not created until something is written.
func NewFile() (*File, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("secretstore: config dir: %w", err)
	}
	return &File{path: filepath.Join(dir, dirName, fileName)}, nil
}

// NewFileAt returns a file store at an explicit path, for tests.
func NewFileAt(path string) *File { return &File{path: path} }

// Path is where this store reads and writes, for startup logging — a user who
// is not using their OS keyring should be able to find out where their tokens
// actually live.
func (f *File) Path() string { return f.path }

func (f *File) Get(_ context.Context, provider, key string) ([]byte, bool, error) {
	return f.get(user(provider, key))
}

func (f *File) Set(_ context.Context, provider, key string, value []byte) error {
	return f.set(user(provider, key), value)
}

func (f *File) Delete(_ context.Context, provider, key string) error {
	return f.del(user(provider, key))
}

func (f *File) GetLegacy(_ context.Context, name string) ([]byte, bool, error) {
	return f.get(name)
}

func (f *File) SetLegacy(_ context.Context, name string, value []byte) error {
	return f.set(name, value)
}

func (f *File) DeleteLegacy(_ context.Context, name string) error {
	return f.del(name)
}

func (f *File) get(name string) ([]byte, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	entries, err := f.load()
	if err != nil {
		return nil, false, err
	}
	enc, ok := entries[name]
	if !ok {
		return nil, false, nil
	}
	// Values are base64 so arbitrary bytes survive a JSON round-trip.
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return nil, false, fmt.Errorf("secretstore: decode %q: %w", name, err)
	}
	return raw, true, nil
}

func (f *File) set(name string, value []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	entries, err := f.load()
	if err != nil {
		return err
	}
	entries[name] = base64.StdEncoding.EncodeToString(value)
	return f.store(entries)
}

// del removes an entry. Absent is success: the caller wanted it gone.
func (f *File) del(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	entries, err := f.load()
	if err != nil {
		return err
	}
	if _, ok := entries[name]; !ok {
		return nil
	}
	delete(entries, name)
	return f.store(entries)
}

// load reads the whole file. A missing file is an empty store, not an error —
// first run is indistinguishable from "nothing saved yet".
func (f *File) load() (map[string]string, error) {
	data, err := os.ReadFile(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("secretstore: read %q: %w", f.path, err)
	}
	entries := map[string]string{}
	if len(data) == 0 {
		return entries, nil
	}
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("secretstore: parse %q: %w", f.path, err)
	}
	return entries, nil
}

// store writes the whole file via a sibling tempfile and rename, so a crash
// mid-write cannot truncate a user's tokens and leave them signed out. The
// tempfile is created 0600 too — writing 0644 and chmod-ing after would leave
// a window where the secrets are world-readable.
func (f *File) store(entries map[string]string) error {
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("secretstore: encode: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return fmt.Errorf("secretstore: mkdir %q: %w", filepath.Dir(f.path), err)
	}
	tmp := f.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("secretstore: write %q: %w", tmp, err)
	}
	if err := os.Rename(tmp, f.path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("secretstore: rename %q -> %q: %w", tmp, f.path, err)
	}
	return nil
}
