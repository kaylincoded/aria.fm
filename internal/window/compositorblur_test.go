package window

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// GTK hands the compositor no region under its 20px threshold, silently:
// an 8px sheet was tried and sent nothing (aria.fm-ln5s).
func TestTheBackdropBlurReachesTheCompositor(t *testing.T) {
	m := regexp.MustCompile(`^window \{ backdrop-filter: blur\((\d+)px\); \}$`).FindStringSubmatch(backdropBlurSheet)
	if m == nil {
		t.Fatalf("sheet %q does not blur behind the window", backdropBlurSheet)
	}
	if px, _ := strconv.Atoi(m[1]); px < 20 {
		t.Errorf("blur radius %dpx, want at least GTK's threshold of 20", px)
	}
	src, err := os.ReadFile("open.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "\n\taskForBackdropBlur(runtime.GOOS)\n") {
		t.Error("Show does not load the sheet")
	}
}

func TestTheBackdropBlurIsAskedForOnlyUnderHyprland(t *testing.T) {
	for _, c := range []struct {
		goos, sig string
		want      bool
	}{
		{"linux", "abc_1", true},
		{"linux", "", false},
		{"darwin", "abc_1", false},
		{"windows", "", false},
	} {
		getenv := func(k string) string {
			if k == "HYPRLAND_INSTANCE_SIGNATURE" {
				return c.sig
			}
			return ""
		}
		if got := wantsBackdropBlur(c.goos, getenv); got != c.want {
			t.Errorf("wantsBackdropBlur(%s, %q) = %v, want %v", c.goos, c.sig, got, c.want)
		}
	}
}
