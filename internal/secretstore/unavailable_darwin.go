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
// The case that matters is a login keychain that is locked with nobody able to
// unlock it: an ssh session, a launchd job, CI. macOS answers that with
// errSecInteractionNotAllowed rather than a prompt, and the previous stub
// classified it as a genuine error — so aria-server called it fatal and
// exited before binding its port, with "auth: load persisted token: exit
// status 36". An app that has a whole sign-in stage should show it instead of
// refusing to start (aria.fm-0fp9, found by the darwin P0 gate).
//
// Deliberately narrow: only the no-interaction case. A corrupt keychain, a
// missing security binary, or a permissions failure stays fatal, because those
// are not "no keyring in this session" and hiding them would strand a user
// signing in over and over with no explanation.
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
