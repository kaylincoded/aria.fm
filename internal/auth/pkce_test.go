package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"testing"
)

// RFC 7636 Appendix B test vector.
func TestChallengeFor_RFC7636Vector(t *testing.T) {
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	want := "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	if got := challengeFor(verifier); got != want {
		t.Fatalf("challengeFor mismatch: got %q want %q", got, want)
	}
}

func TestGenerateVerifier_LengthAndShape(t *testing.T) {
	v, err := generateVerifier()
	if err != nil {
		t.Fatalf("generateVerifier: %v", err)
	}
	if len(v) < 43 || len(v) > 128 {
		t.Errorf("verifier length %d outside RFC 7636 range [43,128]", len(v))
	}
	if _, err := base64.RawURLEncoding.DecodeString(v); err != nil {
		t.Errorf("verifier not valid base64url: %v", err)
	}
}

func TestChallengeFor_IsBase64URLEncodedSHA256(t *testing.T) {
	v, err := generateVerifier()
	if err != nil {
		t.Fatalf("generateVerifier: %v", err)
	}
	got := challengeFor(v)

	sum := sha256.Sum256([]byte(v))
	want := base64.RawURLEncoding.EncodeToString(sum[:])
	if got != want {
		t.Errorf("challenge mismatch: got %q want %q", got, want)
	}
}

func TestGenerateState_NonEmptyUnique(t *testing.T) {
	a, err := generateState()
	if err != nil {
		t.Fatalf("generateState: %v", err)
	}
	b, err := generateState()
	if err != nil {
		t.Fatalf("generateState: %v", err)
	}
	if a == "" || b == "" {
		t.Fatal("state must be non-empty")
	}
	if a == b {
		t.Errorf("state collision (probability ~2^-128, treat as bug): %s", a)
	}
}
