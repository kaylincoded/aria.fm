// Package shellauth proves to the Electron shell that the process answering
// on the loopback port is the sidecar the shell itself launched
// (aria.fm-36u).
//
// THE THREAT. The shell renders whatever HTML is served on 127.0.0.1:34115.
// An attacker who kills aria-server, or who wins the startup race, can bind
// that port and serve a phishing page inside a window the user trusts.
// electron/shell-guard.js already refuses, in packaged builds, to load a
// listener the shell did not spawn — but that is process bookkeeping, not
// proof: it cannot tell a squatter from our child once the child is gone.
//
// THE SHAPE. The shell generates a per-launch secret and hands it to the
// sidecar in its environment at spawn. Before loading anything, the shell
// sends a fresh random nonce and requires the responder to return
// HMAC-SHA256(secret, nonce). An impostor that can bind the port but cannot
// read the child's environment cannot produce it.
//
// WHAT THIS DOES NOT DEFEND. A full same-user attacker reads /proc/<pid>/environ
// (or the keyring, or replaces the binary) and wins regardless; the ticket
// says so and this package does not pretend otherwise. What it closes is the
// gap below that: a process that can bind a loopback port but cannot read
// another process's environment — a sandboxed app, a compromised dependency,
// a zombie listener, another local user on a shared host.
package shellauth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

// EnvVar is the environment variable the shell sets on the sidecar it spawns.
// Absent means no shell handed us a secret — a hand-started dev server, or a
// test — and the proof endpoint stays off rather than inventing a secret that
// would prove nothing.
const EnvVar = "ARIA_SHELL_SECRET"

// MinNonceLen rejects a nonce short enough to be replayed or precomputed
// against. The shell sends 32 bytes hex-encoded; this is a floor, not a shape
// check.
const MinNonceLen = 16

var (
	// ErrNoSecret means the process was not given a shell secret, so it
	// cannot prove anything. Callers answer with a plain health response
	// rather than a wrong proof: a fabricated proof is worse than none,
	// because it teaches the shell to accept one.
	ErrNoSecret = errors.New("shellauth: no shell secret in the environment")
	// ErrShortNonce means the challenge was too short to be worth answering.
	ErrShortNonce = errors.New("shellauth: nonce is too short")
)

// Proof returns hex(HMAC-SHA256(secret, nonce)).
//
// The secret is never returned or echoed, and the nonce is chosen by the
// caller, so this endpoint is not a way to read the secret back out: an
// attacker who can reach the port collects HMACs over nonces of their
// choosing and learns nothing about the key.
func Proof(secret, nonce string) (string, error) {
	if secret == "" {
		return "", ErrNoSecret
	}
	if len(nonce) < MinNonceLen {
		return "", ErrShortNonce
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(nonce))
	return hex.EncodeToString(mac.Sum(nil)), nil
}

// Verify reports whether got is the proof for nonce under secret, comparing in
// constant time. Present for symmetry and for tests; the shell does its own
// comparison in Node.
func Verify(secret, nonce, got string) bool {
	want, err := Proof(secret, nonce)
	if err != nil {
		return false
	}
	return hmac.Equal([]byte(want), []byte(got))
}
