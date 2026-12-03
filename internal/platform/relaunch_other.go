//go:build !linux

package platform

// keepInheritedFromChildren has nothing to do off Linux: only an AppImage
// restart needs it (relaunch_linux.go).
func keepInheritedFromChildren() {}
