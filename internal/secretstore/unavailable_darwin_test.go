//go:build darwin

package secretstore

import (
	"errors"
	"fmt"
	"os/exec"
	"testing"
)

// exitErr builds the shape go-keyring hands back on darwin: a bare
// *exec.ExitError from /usr/bin/security, with no wrapping of its own.
func exitErr(t *testing.T, code int) error {
	t.Helper()
	err := exec.Command("/bin/sh", "-c", fmt.Sprintf("exit %d", code)).Run()
	if err == nil {
		t.Fatalf("expected a non-zero exit for code %d", code)
	}
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected *exec.ExitError, got %T", err)
	}
	return err
}

// The case the P0 gate hit: a locked login keychain in an ssh session. It must
// classify as "no keyring here" so startup comes up signed out rather than
// exiting before it binds a port (aria.fm-0fp9).
func TestLockedKeychainIsUnavailableNotFatal(t *testing.T) {
	if !keyringUnavailable(exitErr(t, errSecInteractionNotAllowed)) {
		t.Fatal("exit 36 (errSecInteractionNotAllowed) must count as an unavailable keyring")
	}
}

// Narrow on purpose. Everything else stays fatal, because "the keychain is
// broken" and "there is no keychain in this session" want different
// behaviour, and silently starting signed out on a real failure strands
// someone signing in repeatedly with no explanation.
func TestOtherSecurityFailuresStayFatal(t *testing.T) {
	for _, code := range []int{1, 2, 44, 45, 51, 128} {
		if keyringUnavailable(exitErr(t, code)) {
			t.Errorf("exit %d must not be treated as an unavailable keyring", code)
		}
	}
	if keyringUnavailable(errors.New("some other failure")) {
		t.Error("a non-exit error must not be treated as an unavailable keyring")
	}
	if keyringUnavailable(nil) {
		t.Error("nil must not be treated as an unavailable keyring")
	}
}

// The wrapped form matters: store.load wraps with %w, and New's switch uses
// errors.Is — so the classifier has to see through wrapping too.
func TestWrappedExitErrorIsStillClassified(t *testing.T) {
	wrapped := fmt.Errorf("keyring get: %w", exitErr(t, errSecInteractionNotAllowed))
	if !keyringUnavailable(wrapped) {
		t.Fatal("a wrapped exit 36 must still classify as unavailable")
	}
}
