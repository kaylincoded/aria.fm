//go:build !linux

package auth

// keyringUnavailable is the non-Linux stub, mirroring the mpris/nowplaying
// split. macOS (Keychain) and Windows (Credential Manager) have no separate
// keyring daemon that can be absent the way a Secret Service provider can:
// the store is part of the OS and a failure there is a real failure, not a
// "this session has no keyring" condition. So nothing is reclassified and
// errors propagate unchanged, exactly as before.
func keyringUnavailable(error) bool { return false }
