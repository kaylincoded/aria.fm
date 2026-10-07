package secretstore

import (
	"context"
	"errors"
	"fmt"

	"aria.fm/sdk/host"
)

// Fallback is the backend aria.fm actually runs: the OS keyring when the
// session has one, the file store when it does not.
//
// It is not a preference, it is a portability requirement. FreeBSD ships no
// default Secret Service, and neither does a minimal Linux WM session, a
// container, or a Flatpak without --talk-name=org.freedesktop.secrets. Without
// a durable fallback those sessions re-authenticate on every launch, which is
// not an acceptable experience for a music client.
//
// Reads consult the file store when the keyring is unavailable, and also when
// the keyring works but holds nothing: a user who ran without a keyring and
// later installed one would otherwise appear signed out with their token still
// on disk. Deletes clear both, so signing out cannot leave a stale copy behind.
type Fallback struct {
	keyring Keyring
	file    *File
}

var (
	_ host.SecretBackend       = (*Fallback)(nil)
	_ host.LegacySecretBackend = (*Fallback)(nil)
)

// Default returns the backend for this session.
func Default() (*Fallback, error) {
	f, err := NewFile()
	if err != nil {
		return nil, err
	}
	return &Fallback{file: f}, nil
}

// NewFallback pairs the keyring with an explicit file store, for tests.
func NewFallback(file *File) *Fallback { return &Fallback{file: file} }

// FilePath is where the fallback store lives, for startup logging.
func (b *Fallback) FilePath() string { return b.file.Path() }

// unavailable reports whether an error means "no usable keyring in this
// session", as opposed to a real failure that must not be papered over.
func unavailable(err error) bool { return errors.Is(err, host.ErrSecretsUnavailable) }

func (b *Fallback) Get(ctx context.Context, provider, key string) ([]byte, bool, error) {
	v, ok, err := b.keyring.Get(ctx, provider, key)
	switch {
	case err != nil && !unavailable(err):
		return nil, false, err
	case err == nil && ok:
		return v, true, nil
	}
	return b.file.Get(ctx, provider, key)
}

func (b *Fallback) Set(ctx context.Context, provider, key string, value []byte) error {
	err := b.keyring.Set(ctx, provider, key, value)
	if err == nil || !unavailable(err) {
		return err
	}
	return b.file.Set(ctx, provider, key, value)
}

func (b *Fallback) Delete(ctx context.Context, provider, key string) error {
	kerr := b.keyring.Delete(ctx, provider, key)
	if kerr != nil && !unavailable(kerr) {
		return kerr
	}
	// Always clear the file copy: a sign-out must not leave a usable token on
	// disk just because the keyring happened to answer first.
	if err := b.file.Delete(ctx, provider, key); err != nil {
		return err
	}
	return nil
}

func (b *Fallback) GetLegacy(ctx context.Context, name string) ([]byte, bool, error) {
	v, ok, err := b.keyring.GetLegacy(ctx, name)
	switch {
	case err != nil && !unavailable(err):
		return nil, false, err
	case err == nil && ok:
		return v, true, nil
	}
	return b.file.GetLegacy(ctx, name)
}

func (b *Fallback) SetLegacy(ctx context.Context, name string, value []byte) error {
	err := b.keyring.SetLegacy(ctx, name, value)
	if err == nil || !unavailable(err) {
		return err
	}
	return b.file.SetLegacy(ctx, name, value)
}

func (b *Fallback) DeleteLegacy(ctx context.Context, name string) error {
	kerr := b.keyring.DeleteLegacy(ctx, name)
	if kerr != nil && !unavailable(kerr) {
		return kerr
	}
	return b.file.DeleteLegacy(ctx, name)
}

// ForProviderFallback is ForProvider over the keyring-then-file backend, for
// the cmd/*-probe commands so they behave like the app on a keyringless host.
func ForProviderFallback(id string, legacy map[string]string) (host.Secrets, error) {
	b, err := Default()
	if err != nil {
		return nil, err
	}
	s, err := host.ScopedSecrets(b, id, legacy)
	if err != nil {
		return nil, fmt.Errorf("secretstore: %w", err)
	}
	return s, nil
}
