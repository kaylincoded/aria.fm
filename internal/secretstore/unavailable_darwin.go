//go:build darwin

package secretstore

import (
	"errors"
	"os/exec"
)

// errSecInteractionNotAllowed is what /usr/bin/security exits with when it
// needs to unlock a keychain and has no way to ask. go-keyring shells out to
// that binary, so this arrives as a bare *exec.ExitError carrying 36 — the
// shell mapping of the Security framework's -25308.
const errSecInteractionNotAllowed = 36

// keyringUnavailable reports whether err means "this session cannot reach the
// Keychain", as opposed to the Keychain answering and having no token
// (ErrNotSignedIn) or failing for a real reason.
//
// The case is a locked login keychain with nobody able to unlock it (ssh,
// launchd, CI), which must start signed out rather than exit (aria.fm-0fp9).
// Deliberately narrow: other failures stay fatal, since hiding them would
// strand a user signing in over and over with no explanation.
func keyringUnavailable(err error) bool {
	if err == nil {
		return false
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode() == errSecInteractionNotAllowed
	}
	return false
}
