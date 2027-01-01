//go:build !linux

package firewall

import "net/netip"

// Blocked knows no firewall here. Windows and macOS ask about a program that
// listens by themselves.
func Blocked(int) []netip.Prefix { return nil }

// Open has nothing to open.
func Open([]netip.Prefix, int) (shut func(), done <-chan struct{}, err error) {
	return nil, nil, ErrCannotAsk
}
