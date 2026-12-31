package secretstore

import (
	"context"
	"testing"

	"github.com/zalando/go-keyring"

	"aria.fm/internal/profile"
)

// One profile never reads, overwrites or signs out another's account, and
// the default one's entries stay under "aria.fm" (aria.fm-lvd1).
func TestEachProfileHasItsOwnSecrets(t *testing.T) {
	keyring.MockInit()
	ctx, k := context.Background(), Keyring{}
	t.Setenv(profile.Env, "")
	for _, err := range []error{k.Set(ctx, "p", "token", []byte("main")), k.SetLegacy(ctx, "old", []byte("main"))} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if v, err := keyring.Get("aria.fm", "old"); err != nil || v != "main" {
		t.Fatalf("the default profile moved its entries: %q, %v", v, err)
	}

	t.Setenv(profile.Env, "test")
	_, a, _ := k.Get(ctx, "p", "token")
	_, b, _ := k.GetLegacy(ctx, "old")
	if a || b {
		t.Errorf("the test profile read the default one's secrets: %v %v", a, b)
	}
	_ = k.SetLegacy(ctx, "old", []byte("test"))
	_ = k.Delete(ctx, "p", "token")
	_ = k.DeleteLegacy(ctx, "old")

	t.Setenv(profile.Env, "")
	v, a, _ := k.Get(ctx, "p", "token")
	w, b, _ := k.GetLegacy(ctx, "old")
	if !a || !b || string(v)+string(w) != "mainmain" {
		t.Errorf("signing the test profile out changed the default one: %q %q", v, w)
	}
}
