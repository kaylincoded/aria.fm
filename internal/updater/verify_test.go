package updater

import (
	"bytes"
	"crypto/rand"
	"io"
	"os"
	"strings"
	"testing"

	"aead.dev/minisign"
)

func TestVerifiedCopy(t *testing.T) {
	pub, priv, err := minisign.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte("aria update payload "), 4096)
	// Sign via the digesting reader — the prehashed ("ED") form, which is
	// what the minisign CLI emits and the only form Reader.Verify accepts.
	sr := minisign.NewReader(bytes.NewReader(payload))
	if _, err := io.Copy(io.Discard, sr); err != nil {
		t.Fatal(err)
	}
	sig := sr.Sign(priv)

	t.Run("valid signature passes and keeps the file", func(t *testing.T) {
		path, err := verifiedCopy(pub, sig, bytes.NewReader(payload), t.TempDir(), "upd-*")
		if err != nil {
			t.Fatalf("verifiedCopy() = %v, want nil", err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, payload) {
			t.Error("written file differs from payload")
		}
	})

	t.Run("tampered payload fails and removes the file", func(t *testing.T) {
		tampered := append([]byte{}, payload...)
		tampered[100] ^= 0xff
		dir := t.TempDir()
		_, err := verifiedCopy(pub, sig, bytes.NewReader(tampered), dir, "upd-*")
		if err == nil || !strings.Contains(err.Error(), "verify update") {
			t.Fatalf("verifiedCopy() = %v, want verify failure", err)
		}
		left, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(left) != 0 {
			t.Errorf("temp file left behind after failed verify: %v", left)
		}
	})

	t.Run("signature from a different key fails", func(t *testing.T) {
		otherPub, _, err := minisign.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		_, err = verifiedCopy(otherPub, sig, bytes.NewReader(payload), t.TempDir(), "upd-*")
		if err == nil {
			t.Fatal("verifiedCopy() = nil, want key-mismatch failure")
		}
	})

	t.Run("garbage signature fails", func(t *testing.T) {
		_, err := verifiedCopy(pub, []byte("not a signature"), bytes.NewReader(payload), t.TempDir(), "upd-*")
		if err == nil {
			t.Fatal("verifiedCopy() = nil, want parse failure")
		}
	})
}

// The embedded-key constant gates the whole apply path: with no key baked in,
// downloadVerified must refuse before any network I/O. Once a real key is
// pasted this test flips to asserting it parses.
func TestEmbeddedKeyGate(t *testing.T) {
	if updatePublicKey == "" {
		_, err := downloadVerified(t.Context(), "https://gitlab.com/cmdly/aria.fm/-/releases/v0/downloads/x", t.TempDir(), "upd-*")
		if err != errNoVerifyKey {
			t.Fatalf("downloadVerified with empty key = %v, want errNoVerifyKey", err)
		}
		return
	}
	var pub minisign.PublicKey
	if err := pub.UnmarshalText([]byte(updatePublicKey)); err != nil {
		t.Fatalf("embedded updatePublicKey does not parse: %v", err)
	}
}
