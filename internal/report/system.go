package report

import (
	"bufio"
	"context"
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
		f, err := os.Open("/etc/os-release")
		if err != nil {
			return ""
		}
		defer func() { _ = f.Close() }()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if v, ok := strings.CutPrefix(sc.Text(), "PRETTY_NAME="); ok {
				return strings.Trim(v, `"'`)
			}
		}
	case "darwin":
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "sw_vers", "-productVersion").Output(); err == nil {
			return "macOS " + strings.TrimSpace(string(out))
		}
	case "windows":
		return "Windows"
	}
	return ""
}
