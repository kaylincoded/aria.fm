package secretstore

import (
	"context"
	"errors"
	"testing"

	"github.com/zalando/go-keyring"

	"aria.fm/sdk/host"
)

// Every test here runs against go-keyring's in-memory mock. A test that
// reached the real Secret Service would edit the machine it runs on.
func mock(t *testing.T) {
	t.Helper()
	keyring.MockInit()
}

func TestKeyringStoresPerProviderAndKey(t *testing.T) {
	mock(t)
	ctx := context.Background()
	k := Keyring{}

	if _, ok, err := k.Get(ctx, "alpha", "token"); ok || err != nil {
		t.Fatalf("empty keyring: ok %v, err %v", ok, err)
	}
	if err := k.Set(ctx, "alpha", "token", []byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := k.Set(ctx, "beta", "token", []byte("b")); err != nil {
		t.Fatal(err)
	}
	if v, ok, _ := k.Get(ctx, "alpha", "token"); !ok || string(v) != "a" {
		t.Errorf("alpha/token = %q %v", v, ok)
	}
	if v, ok, _ := k.Get(ctx, "beta", "token"); !ok || string(v) != "b" {
		t.Errorf("beta/token = %q %v", v, ok)
	}
	// The entry name is the documented one.
	if v, err := keyring.Get(service(), "providers/alpha/token"); err != nil || v != "a" {
		t.Errorf("entry providers/alpha/token = %q, %v", v, err)
	}
	if err := k.Delete(ctx, "alpha", "token"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := k.Get(ctx, "alpha", "token"); ok {
		t.Error("deleted secret still there")
	}
	if v, ok, _ := k.Get(ctx, "beta", "token"); !ok || string(v) != "b" {
		t.Error("deleting alpha's secret touched beta's")
	}
	if err := k.Delete(ctx, "alpha", "token"); err != nil {
		t.Errorf("deleting an absent secret: %v", err)
	}
}

func TestKeyringReachesLegacyEntries(t *testing.T) {
	mock(t)
	ctx := context.Background()
	if err := keyring.Set(service(), "alpha", "old"); err != nil {
		t.Fatal(err)
	}
	k := Keyring{}
	if v, ok, err := k.GetLegacy(ctx, "alpha"); err != nil || !ok || string(v) != "old" {
		t.Fatalf("GetLegacy = %q %v %v", v, ok, err)
	}
	if err := k.SetLegacy(ctx, "alpha", []byte("rotated")); err != nil {
		t.Fatal(err)
	}
	if v, err := keyring.Get(service(), "alpha"); err != nil || v != "rotated" {
		t.Errorf("SetLegacy wrote %q, %v", v, err)
	}
	if err := k.DeleteLegacy(ctx, "alpha"); err != nil {
		t.Fatal(err)
	}
	if _, err := keyring.Get(service(), "alpha"); !errors.Is(err, keyring.ErrNotFound) {
		t.Errorf("legacy entry still there: %v", err)
	}
	if err := k.DeleteLegacy(ctx, "alpha"); err != nil {
		t.Errorf("deleting an absent legacy entry: %v", err)
	}
}

// A keyring error that means "no keyring in this session" reaches providers
// as host.ErrSecretsUnavailable; any other error stays itself.
func TestClassifyMarksUnavailable(t *testing.T) {
	other := errors.New("permission denied")
	if errors.Is(classify(other), host.ErrSecretsUnavailable) {
		t.Error("an ordinary failure was reported as no keyring")
	}
	keyring.MockInitWithError(other)
	defer keyring.MockInit()
	if _, _, err := (Keyring{}).Get(context.Background(), "alpha", "token"); !errors.Is(err, other) || errors.Is(err, host.ErrSecretsUnavailable) {
		t.Errorf("Get with a failing keyring: %v", err)
	}
}
