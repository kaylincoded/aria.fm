//go:build windows

package window

import "golang.org/x/sys/windows/registry"

func init() { machineUninstallEntry = readMachineUninstallEntry }

// readMachineUninstallEntry reads the three values the notice uses from an
// uninstall entry under HKEY_LOCAL_MACHINE. The Electron app was a 64-bit
// program and its installer wrote the 64-bit view of the registry
// (electron-builder's check64BitAndSetRegView); the 32-bit view is read
// after it, for an install made by a 32-bit build. The key is opened to
// query values and nothing else.
func readMachineUninstallEntry(key string) (map[string]string, bool) {
	for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, key, registry.QUERY_VALUE|view)
		if err != nil {
			continue
		}
		values := map[string]string{}
		for _, name := range []string{"DisplayName", "DisplayVersion", "UninstallString"} {
			if v, _, err := k.GetStringValue(name); err == nil {
				values[name] = v
			}
		}
		_ = k.Close()
		return values, true
	}
	return nil, false
}
