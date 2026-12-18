//go:build windows

package report

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// windowsOSVersion reads the version from the kernel (RtlGetVersion, which
// no compatibility shim lies to) and the feature update and revision from
// the registry, when it can (aria.fm-gxdu.5).
func windowsOSVersion() string {
	v := windows.RtlGetVersion()
	var display string
	var ubr uint64
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE); err == nil {
		display, _, _ = k.GetStringValue("DisplayVersion")
		ubr, _, _ = k.GetIntegerValue("UBR")
		_ = k.Close()
	}
	return windowsVersion(v.MajorVersion, v.MinorVersion, v.BuildNumber, display, uint32(ubr))
}
