package auth

import (
	"errors"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

// What may be stored, and what may not. The blob is replayed at login with no
// token and no expiry, so "it parsed" is not the bar: it has to be something
// lrs_start_with_credentials will accept, or it is a permanent silent
// fallback with a dead secret in the keyring (aria.fm-xzbk.3).

func TestValidateCredentialBlobAccepts(t *testing.T) {
	cases := []struct {
		name string
		blob string
	}{
		{
			// Exactly the shape EventCredentialsStored delivers.
			"stored credentials",
			`{"username":"31elyzdyzxjizkcn6fd3otukthne","auth_type":1,"auth_data":"QWdEZHEwVFZh"}`,
		},
		{
			// The zeroconf handoff adds a key. The Rust side ignores extras,
			// so rejecting them here would refuse the phone path for being
			// well documented.
			"zeroconf handoff",
			`{"username":"someone","auth_type":1,"auth_data":"QWdEZHEwVFZh","source":"zeroconf"}`,
		},
	}
	for _, tc := range cases {
		if err := ValidateCredentialBlob(tc.blob); err != nil {
			t.Errorf("%s: rejected a usable credential: %v", tc.name, err)
		}
	}
}

func TestValidateCredentialBlobRejects(t *testing.T) {
	cases := []struct {
		name string
		blob string
	}{
		{"empty acknowledgement", `{}`}, // the token path's CREDENTIALS_RECEIVED
		{"not json", `QWdEZHEwVFZh`},    // a bare blob, not the object
		{"empty string", ``},            //
		{"no auth_data", `{"username":"x","auth_type":1}`},
		{"blank auth_data", `{"username":"x","auth_type":1,"auth_data":""}`},
		{"no username", `{"auth_type":1,"auth_data":"QWdEZHEwVFZh"}`},
	}
	for _, tc := range cases {
		err := ValidateCredentialBlob(tc.blob)
		if err == nil {
			t.Errorf("%s: accepted %q", tc.name, tc.blob)
			continue
		}
		if !errors.Is(err, ErrNotACredential) {
			t.Errorf("%s: error %v does not unwrap to ErrNotACredential — callers branch on that", tc.name, err)
		}
	}
}

// The validation error is logged, and the thing being validated is a
// password. It must not carry the blob it rejected.
func TestValidationErrorDoesNotQuoteTheCredential(t *testing.T) {
	const secret = "QWdEZHEwVFZhaGlkZTdLcGtRclhTdmdX"
	// Invalid because auth_type is a string where an int belongs: the JSON
	// decoder fails AFTER seeing auth_data, which is exactly when a naive
	// error message would include it.
	err := ValidateCredentialBlob(`{"username":"x","auth_type":"one","auth_data":"` + secret + `"}`)
	if err == nil {
		t.Fatal("accepted a credential with a malformed auth_type")
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("error message leaked the credential: %v", err)
	}
}

// Save refuses what Load could not use, so the keyring cannot come to hold
// something that only ever fails.
//
// Against a STUB keyring, deliberately. An earlier version of this test
// called the real one, and deleting the validation it asserts — the obvious
// way to check the test can fail — wrote `{}` into the developer's own
// keyring. A test whose failure mode is "edits the machine" cannot be run
// twice with confidence.
func TestSaveRejectsANonCredentialBeforeTouchingTheKeyring(t *testing.T) {
	c, kr := stubbedCredentialStore()

	if _, err := c.Save(`{}`); !errors.Is(err, ErrNotACredential) {
		t.Errorf("Save({}) = %v, want ErrNotACredential", err)
	}
	if kr.sets != 0 {
		t.Errorf("wrote to the keyring %d time(s) before validating", kr.sets)
	}
}

// Round trip through the stub: what goes in comes out byte-identical,
// because the FFI parses it and any re-encoding is a failed login.
func TestSaveLoadClearRoundTrip(t *testing.T) {
	c, kr := stubbedCredentialStore()
	const blob = `{"username":"someone","auth_type":1,"auth_data":"QWdEZHEwVFZh"}`

	if _, err := c.Save(blob); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := c.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != blob {
		t.Errorf("Load returned %q, want %q", got, blob)
	}
	if err := c.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if _, err := c.Load(); !errors.Is(err, ErrNoCredentials) {
		t.Errorf("after Clear, Load = %v, want ErrNoCredentials", err)
	}
	if kr.dels != 1 {
		t.Errorf("Clear hit the keyring %d time(s), want 1", kr.dels)
	}
}

// CREDENTIALS_STORED fires on every login, so the same bytes arrive at Save
// on every launch. Writing them each time is a secret write and a D-Bus round
// trip bought for nothing (aria.fm-togj).
func TestSaveSkipsAnIdenticalBlob(t *testing.T) {
	c, kr := stubbedCredentialStore()
	const blob = `{"username":"someone","auth_type":1,"auth_data":"QWdEZHEwVFZh"}`

	changedAt := []bool{}
	for i := 0; i < 3; i++ {
		changed, err := c.Save(blob)
		if err != nil {
			t.Fatalf("Save #%d: %v", i+1, err)
		}
		changedAt = append(changedAt, changed)
	}

	// The report has to match what happened, or the log line it drives is a
	// claim nobody checked.
	if want := []bool{true, false, false}; !equalBools(changedAt, want) {
		t.Errorf("Save reported changed=%v, want %v", changedAt, want)
	}

	if kr.sets != 1 {
		t.Errorf("wrote the same credential %d time(s), want 1", kr.sets)
	}
}

// A CHANGED blob must still be written — a rotated credential or a different
// account is exactly what the store exists to follow.
func TestSaveWritesAChangedBlob(t *testing.T) {
	c, kr := stubbedCredentialStore()
	first := `{"username":"someone","auth_type":1,"auth_data":"QWdEZHEwVFZh"}`
	second := `{"username":"someone-else","auth_type":1,"auth_data":"Ym9vbQ=="}`

	if changed, err := c.Save(first); err != nil || !changed {
		t.Fatalf("Save first: changed=%v err=%v", changed, err)
	}
	if changed, err := c.Save(second); err != nil || !changed {
		t.Fatalf("Save second: changed=%v err=%v", changed, err)
	}

	if kr.sets != 2 {
		t.Errorf("wrote %d time(s), want 2 — a changed credential must land", kr.sets)
	}
	got, err := c.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != second {
		t.Errorf("stored %q, want the newer credential %q", got, second)
	}
}

// A keyring holding something unusable reports "none", not "here you go":
// a caller that receives it would replay it forever, and its presence would
// suppress the fallback that actually works.
func TestLoadTreatsAnUnusableEntryAsAbsent(t *testing.T) {
	c, kr := stubbedCredentialStore()
	kr.value = `{"username":"someone","auth_type":1}` // no auth_data
	kr.present = true

	if _, err := c.Load(); !errors.Is(err, ErrNotACredential) {
		t.Errorf("Load = %v, want ErrNotACredential", err)
	}
}

// Clearing what is not there is success — the caller wanted it gone.
func TestClearIsIdempotent(t *testing.T) {
	c, _ := stubbedCredentialStore()
	if err := c.Clear(); err != nil {
		t.Errorf("Clear with nothing stored = %v, want nil", err)
	}
}

// stubKeyring stands in for the OS keyring. Nothing here reaches D-Bus, the
// macOS keychain, or the Windows credential manager.
type stubKeyring struct {
	value   string
	present bool
	sets    int
	dels    int
}

func stubbedCredentialStore() (*CredentialStore, *stubKeyring) {
	kr := &stubKeyring{}
	c := &CredentialStore{
		user: CredentialsKeyringUser,
		get: func(_, _ string) (string, error) {
			if !kr.present {
				return "", keyring.ErrNotFound
			}
			return kr.value, nil
		},
		set: func(_, _, secret string) error {
			kr.sets++
			kr.value, kr.present = secret, true
			return nil
		},
		del: func(_, _ string) error {
			kr.dels++
			if !kr.present {
				return keyring.ErrNotFound
			}
			kr.value, kr.present = "", false
			return nil
		},
	}
	return c, kr
}

// The two grants and the credential must live in three separate keyring
// entries. Two sharing a name would silently overwrite each other — the
// failure would look like "signed out at random".
func TestKeyringEntriesAreDistinct(t *testing.T) {
	seen := map[string]string{}
	for name, user := range map[string]string{
		"web api grant":   keyringUser,
		"librespot grant": SessionKeyringUser,
		"credentials":     CredentialsKeyringUser,
	} {
		if prev, dup := seen[user]; dup {
			t.Errorf("%s and %s both use keyring entry %q", prev, name, user)
		}
		seen[user] = name
	}
}

func equalBools(a, b []bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
