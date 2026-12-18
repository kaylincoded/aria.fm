package report

import "testing"

// The OS version says which release of the system, not only its name: a
// bug that shows on one kernel or one Windows feature update and not the
// next is told apart by it (aria.fm-gxdu.5).
func TestLinuxVersionNamesTheReleaseAndTheKernel(t *testing.T) {
	cases := []struct{ name, osRelease, kernel, want string }{
		{"name without its version", "NAME=\"Omarchy\"\nPRETTY_NAME=\"Omarchy\"\nID=omarchy\nBUILD_ID=\"4.6.1\"\nVERSION_ID=\"4.6.1\"\n", "7.3.6-17-omarchy\n", "Omarchy 4.6.1 (kernel 7.3.6-17-omarchy)"},
		{"name that carries it", "PRETTY_NAME=\"Ubuntu 24.04.1 LTS\"\nVERSION_ID=\"24.04\"\n", "6.8.0-49-generic", "Ubuntu 24.04.1 LTS (kernel 6.8.0-49-generic)"},
		{"rolling release", "NAME=\"Arch Linux\"\nPRETTY_NAME=\"Arch Linux\"\nBUILD_ID=rolling\n", "6.12.4-arch1-1", "Arch Linux (kernel 6.12.4-arch1-1)"},
		{"no os-release", "", "6.1.0", "Linux (kernel 6.1.0)"},
		{"no kernel", "PRETTY_NAME='Fedora Linux 41 (Workstation Edition)'\n", "", "Fedora Linux 41 (Workstation Edition)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := linuxVersion(c.osRelease, c.kernel); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestWindowsVersionNamesTheFeatureUpdateAndBuild(t *testing.T) {
	cases := []struct {
		name                string
		major, minor, build uint32
		display             string
		ubr                 uint32
		want                string
	}{
		{"windows 11", 10, 0, 26100, "24H2", 2894, "Windows 11 24H2 (build 26100.2894)"},
		{"windows 10", 10, 0, 19045, "22H2", 5247, "Windows 10 22H2 (build 19045.5247)"},
		{"no registry", 10, 0, 22631, "", 0, "Windows 11 (build 22631)"},
		{"older", 6, 3, 9600, "", 0, "Windows 6.3 (build 9600)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := windowsVersion(c.major, c.minor, c.build, c.display, c.ubr); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// Every shape above survives CleanSystem whole: the service's character
// set takes parentheses and dots.
func TestTheVersionsSurviveCleaning(t *testing.T) {
	for _, v := range []string{"Omarchy 4.6.1 (kernel 7.3.6-17-omarchy)", "Windows 11 24H2 (build 26100.2894)", "macOS 15.2 (24C101)"} {
		if got := CleanSystem(System{Version: "v1", OSVersion: v}).OSVersion; got != v {
			t.Errorf("%q cleaned to %q", v, got)
		}
	}
}
