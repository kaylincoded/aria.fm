//go:build !linux && !darwin && !freebsd

package secretstore

// keyringUnavailable is the stub for platforms with neither a Secret Service
// nor a Keychain — in practice Windows, whose Credential Manager is part of
// the OS and cannot be absent the way a Secret Service provider can. A failure
// there is a real failure, so nothing is reclassified.
//
// Linux and darwin have their own classifiers; darwin got one after the P0
// gate found aria-server refusing to boot in an ssh session (aria.fm-0fp9).
func keyringUnavailable(error) bool { return false }
