// Package secretstore is the core's secret storage for providers: the OS
// keyring, as the host's SecretBackend (aria.fm-lf48.2).
//
// Providers never reach it directly. The host hands each one a view scoped
// to its own id (host.Services.Secrets), and this package only ever sees
// (provider, key) pairs the host has already checked.
package secretstore

import (
	"aria.fm/internal/profile"
	"context"
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"

	"aria.fm/sdk/host"
)

// service is the keyring service this profile's secrets live under, so
// each profile is signed in to its own account (aria.fm-lvd1).
func service() string { return profile.ID() }

// Keyring stores provider secrets in the OS keyring, one entry per
// (provider, key), under the user name "providers/<id>/<key>". Neither part
// can contain "/" (ids are [a-z0-9-], keys are checked by the host), so no
// two pairs share an entry.
//
// It also reaches the entries aria.fm wrote before providers existed
// (host.LegacySecretBackend). A provider that claims some keeps using them
// at those names, so builds from before the provider and after it share one
// copy of each.
type Keyring struct{}

var (
	_ host.SecretBackend       = Keyring{}
	_ host.LegacySecretBackend = Keyring{}
)

func user(provider, key string) string { return "providers/" + provider + "/" + key }

func (Keyring) Get(_ context.Context, provider, key string) ([]byte, bool, error) {
	return get(user(provider, key))
}

func (Keyring) Set(_ context.Context, provider, key string, value []byte) error {
	// Wrapped for legibility, not to soften it: a save that can't reach the
	// keyring is a genuine failure and stays an error.
	if err := keyring.Set(service(), user(provider, key), string(value)); err != nil {
		return classify(err)
	}
	return nil
}

func (Keyring) Delete(_ context.Context, provider, key string) error {
	return del(user(provider, key))
}

func (Keyring) GetLegacy(_ context.Context, name string) ([]byte, bool, error) {
	return get(name)
}

func (Keyring) SetLegacy(_ context.Context, name string, value []byte) error {
	if err := keyring.Set(service(), name, string(value)); err != nil {
		return classify(err)
	}
	return nil
}

func (Keyring) DeleteLegacy(_ context.Context, name string) error {
	return del(name)
}

func get(name string) ([]byte, bool, error) {
	v, err := keyring.Get(service(), name)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return nil, false, nil
		}
		return nil, false, classify(err)
	}
	return []byte(v), true, nil
}

// del removes an entry. Absent is success: the caller wanted it gone.
func del(name string) error {
	if err := keyring.Delete(service(), name); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return classify(err)
	}
	return nil
}

// classify marks an error from a session with no usable keyring as
// host.ErrSecretsUnavailable, so providers start signed out instead of
// failing. Anything else stays a real error.
func classify(err error) error {
	if keyringUnavailable(err) {
		return fmt.Errorf("%w: %w", host.ErrSecretsUnavailable, err)
	}
	return err
}

// ForProvider is one provider's secrets in the keyring, with the
// pre-provider entries it claims, for tools that run a provider's code
// outside the host registry (the cmd/*-probe commands). They see the same
// entries the app does. Invalid claims are a bug in the provider's static
// table, so they panic.
func ForProvider(id string, legacy map[string]string) host.Secrets {
	s, err := host.ScopedSecrets(Keyring{}, id, legacy)
	if err != nil {
		panic(fmt.Sprintf("secretstore: %v", err))
	}
	return s
}

// Core secrets are aria.fm's own, not a provider's: the scrobbling
// services' session key and token (aria.fm-becq). Each lives under the
// user name "core/<name>".
func coreUser(name string) string { return "core/" + name }

// GetCore reads one of aria.fm's own secrets; ok is false when there is none.
func GetCore(name string) (value string, ok bool, err error) {
	v, ok, err := get(coreUser(name))
	return string(v), ok, err
}

// SetCore stores one of aria.fm's own secrets.
func SetCore(name, value string) error {
	if err := keyring.Set(service(), coreUser(name), value); err != nil {
		return classify(err)
	}
	return nil
}

// DeleteCore removes one of aria.fm's own secrets; one already gone is no
// error.
func DeleteCore(name string) error { return del(coreUser(name)) }
