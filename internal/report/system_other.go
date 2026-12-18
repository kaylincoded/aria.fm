//go:build !windows

package report

// windowsOSVersion is only asked on Windows (system_windows.go).
func windowsOSVersion() string { return "Windows" }
