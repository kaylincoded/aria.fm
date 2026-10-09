//go:build !linux && !darwin

package secretstore

// keyringUnavailable is the stub for Windows, whose Credential Manager cannot
// be absent the way a Secret Service can, so nothing is reclassified.
func keyringUnavailable(error) bool { return false }
