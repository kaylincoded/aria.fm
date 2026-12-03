package window

import (
	"strings"
	"testing"

	"aria.fm/internal/webapi"
)

// aria.fm-4n0l.3. A play the player refused is a 403 too, "Restriction
// violated", and read as one it told the listener to sign in again, which
// fixes nothing: Start radio failed that way on 2026-11-14 with the account
// signed in and playing.
func TestARefusedPlayDoesNotBlameSignIn(t *testing.T) {
	refused := &webapi.APIError{Status: 403, Message: "Player command failed: Restriction violated", Reason: "UNKNOWN"}
	got := formatError(refused, "Could not start radio")
	if strings.Contains(got, "sign in") {
		t.Errorf("a refused play reads %q; signing in again does not help", got)
	}
	if !strings.HasPrefix(got, "Could not start radio: ") || strings.Contains(got, "Restriction violated") {
		t.Errorf("a refused play reads %q; want the prefix and plain words", got)
	}
}

// Every other 401 and 403 still says it: those are the account's.
func TestOtherForbiddenErrorsStillSaySignIn(t *testing.T) {
	for _, err := range []error{
		&webapi.APIError{Status: 401, Message: "The access token expired"},
		&webapi.APIError{Status: 403, Message: "Premium required"},
	} {
		if got := formatError(err, ""); !strings.Contains(got, "sign in again") {
			t.Errorf("%v reads %q; want the sign-in advice", err, got)
		}
	}
}
