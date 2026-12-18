package report

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// System is what the report always carries about the machine: the build and
// the operating system, nothing that identifies the listener.
type System struct {
	Version   string `json:"version"`
	OS        string `json:"os"`
	OSVersion string `json:"osVersion"`
	Arch      string `json:"arch"`
}

var (
	unsafeVersion   = regexp.MustCompile(`[^0-9A-Za-z.+-]`)
	unsafeOSVersion = regexp.MustCompile(`[^A-Za-z0-9 ._()+-]`)
)

// CleanSystem fits each field to the characters the service accepts
// (aria.fm-report, src/validate.ts), dropping the rest rather than failing
// the report over a decoration in a version string.
func CleanSystem(s System) System {
	v := s.Version
	if i := strings.IndexByte(v, ' '); i >= 0 {
		v = v[:i] // "v1.2.3 (devel)" → "v1.2.3"
	}
	v = unsafeVersion.ReplaceAllString(v, "")
	if len(v) > 40 {
		v = v[:40]
	}
	if v == "" || v == "v" {
		v = "unknown"
	}
	osv := strings.Join(strings.Fields(unsafeOSVersion.ReplaceAllString(s.OSVersion, " ")), " ")
	if len(osv) > 80 {
		osv = strings.TrimSpace(osv[:80])
	}
	return System{Version: v, OS: s.OS, OSVersion: osv, Arch: s.Arch}
}

// ThisSystem describes the running machine for a build of version.
func ThisSystem(version string) System {
	return CleanSystem(System{Version: version, OS: runtime.GOOS, OSVersion: osVersion(), Arch: runtime.GOARCH})
}

func osVersion() string {
	switch runtime.GOOS {
	case "linux":
		rel, _ := os.ReadFile("/etc/os-release")
		kernel, _ := os.ReadFile("/proc/sys/kernel/osrelease")
		return linuxVersion(string(rel), string(kernel))
	case "darwin":
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "sw_vers", "-productVersion").Output()
		if err != nil {
			return "macOS"
		}
		v := "macOS " + strings.TrimSpace(string(out))
		if b, err := exec.CommandContext(ctx, "sw_vers", "-buildVersion").Output(); err == nil && len(bytes.TrimSpace(b)) > 0 {
			v += " (" + strings.TrimSpace(string(b)) + ")"
		}
		return v
	case "windows":
		return windowsOSVersion()
	}
	return ""
}

// linuxVersion names the distribution with its release, and the kernel:
// "Omarchy 4.6.1 (kernel 7.3.6-17-omarchy)". PRETTY_NAME alone can be the
// bare name (Omarchy's is), so VERSION_ID is added when it does not carry
// it; a rolling release has none, and the kernel says the rest.
func linuxVersion(osRelease, kernel string) string {
	field := map[string]string{}
	for _, line := range strings.Split(osRelease, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			field[k] = strings.Trim(v, `"'`)
		}
	}
	name := field["PRETTY_NAME"]
	if name == "" {
		name = field["NAME"]
	}
	if name == "" {
		name = "Linux"
	}
	if v := field["VERSION_ID"]; v != "" && !strings.Contains(name, v) {
		name += " " + v
	}
	if k := strings.TrimSpace(kernel); k != "" {
		name += " (kernel " + k + ")"
	}
	return name
}

// windowsVersion names the release, its feature update and build:
// "Windows 11 24H2 (build 26100.2894)". Windows 11 still reports 10.0,
// and is told by its build, 22000 and later.
func windowsVersion(major, minor, build uint32, display string, ubr uint32) string {
	name := fmt.Sprintf("Windows %d.%d", major, minor)
	if major == 10 && minor == 0 {
		name = "Windows 10"
		if build >= 22000 {
			name = "Windows 11"
		}
	}
	if display != "" {
		name += " " + display
	}
	b := fmt.Sprint(build)
	if ubr != 0 {
		b += fmt.Sprintf(".%d", ubr)
	}
	return name + " (build " + b + ")"
}
