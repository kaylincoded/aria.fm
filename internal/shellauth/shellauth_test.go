package shellauth

import (
	"strings"
	"testing"
)

const (
	secret = "0123456789abcdef0123456789abcdef"
	nonce  = "cafebabecafebabecafebabecafebabe"
)

func TestProofIsStableForTheSameInputs(t *testing.T) {
	a, err := Proof(secret, nonce)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Proof(secret, nonce)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("two proofs over the same inputs differ: %q vs %q", a, b)
	}
	if len(a) != 64 {
		t.Errorf("proof is %d hex chars, want 64 (SHA-256)", len(a))
	}
}

// The whole point of the nonce: a proof captured from one challenge must not
// answer the next one. Without this, an attacker who observed a single
// exchange could replay it forever.
func TestProofDiffersPerNonce(t *testing.T) {
	a, _ := Proof(secret, nonce)
	b, _ := Proof(secret, strings.Repeat("f", 32))
	if a == b {
		t.Fatal("the same proof answered two different nonces")
	}
}

func TestProofDiffersPerSecret(t *testing.T) {
	a, _ := Proof(secret, nonce)
	b, _ := Proof(strings.Repeat("a", 32), nonce)
	if a == b {
		t.Fatal("two different secrets produced the same proof")
	}
}

// An impostor's strongest position is having NO secret at all. It must not be
// able to answer, and — more importantly — the server must not answer on its
// behalf with something that looks like a proof.
func TestNoSecretCannotProve(t *testing.T) {
	got, err := Proof("", nonce)
	if err != ErrNoSecret {
		t.Fatalf("err = %v, want ErrNoSecret", err)
	}
	if got != "" {
		t.Fatalf("returned %q alongside the error; an empty secret must produce no proof", got)
	}
}

func TestShortNonceIsRefused(t *testing.T) {
	if _, err := Proof(secret, "short"); err != ErrShortNonce {
		t.Fatalf("err = %v, want ErrShortNonce", err)
	}
	// The boundary itself, so a future change to MinNonceLen has to move this
	// deliberately rather than by accident.
	ok := strings.Repeat("a", MinNonceLen)
	if _, err := Proof(secret, ok); err != nil {
		t.Fatalf("a nonce of exactly MinNonceLen was refused: %v", err)
	}
	if _, err := Proof(secret, ok[:MinNonceLen-1]); err != ErrShortNonce {
		t.Fatal("a nonce one byte under MinNonceLen was accepted")
	}
}

func TestVerify(t *testing.T) {
	good, _ := Proof(secret, nonce)
	cases := []struct {
		name                 string
		secret, nonce, proof string
		want                 bool
	}{
		{"the real thing", secret, nonce, good, true},
		{"wrong proof", secret, nonce, strings.Repeat("0", 64), false},
		{"proof for another nonce", secret, strings.Repeat("f", 32), good, false},
		{"wrong secret", strings.Repeat("a", 32), nonce, good, false},
		{"empty proof", secret, nonce, "", false},
		{"no secret at all", "", nonce, good, false},
		// A verifier that compared prefixes, or that treated a shorter
		// string as a match, would accept this.
		{"truncated proof", secret, nonce, good[:32], false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Verify(c.secret, c.nonce, c.proof); got != c.want {
				t.Fatalf("Verify = %v, want %v", got, c.want)
			}
		})
	}
}

// A KNOWN ANSWER, so the two implementations cannot drift apart.
//
// The shell verifies this proof in Node (electron/server-identity.js) and the
// server produces it in Go. Nothing at runtime compares the two, so a change
// to either side — a different hash, hashing the secret as hex bytes rather
// than as its ASCII, a trailing newline in the input — would leave both suites
// green and the handshake permanently failing, which in a packaged build
// means a window that never loads.
//
// The constant was computed by a THIRD implementation (python hmac) rather
// than by either side under test, so it cannot encode a bug in the code it
// checks. electron/server-identity.test.js asserts the same constant.
const knownAnswer = "df1a09ec975204b7127bb8ab1f4734f91707de56ac034d206454a558db08e60c"

func TestProofMatchesTheCrossLanguageKnownAnswer(t *testing.T) {
	got, err := Proof(secret, nonce)
	if err != nil {
		t.Fatal(err)
	}
	if got != knownAnswer {
		t.Fatalf("proof = %s\nwant      %s\n\nIf this changed deliberately, electron/server-identity.test.js\nasserts the same constant and must change with it — otherwise the\nshell will refuse to load a server that is working correctly.", got, knownAnswer)
	}
}
