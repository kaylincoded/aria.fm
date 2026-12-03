package repocheck

import (
	"regexp"
	"strings"
	"testing"
)

// oldShell are the words for what the app used to be made of: a web
// frontend, a Wails binding layer, a sidecar process beside a shell.
var oldShell = regexp.MustCompile(`(?i)frontend|wails|sidecar`)

// history marks a line that speaks of the old shell as the past, which is
// accurate and stays: "as the old cmd/aria-server sidecar did", "the handler
// went with the frontend".
var history = regexp.MustCompile(`(?i)\b(old|was|were|did|had|used to|went|gone|began|former|formerly|electron|tsx|web frontend|no longer)\b`)

// otherMeaning are the files where "sidecar" is a file kept beside another
// file, which is still what they do.
var otherMeaning = map[string]string{
	"internal/cache/cache.go":         "sidecar",
	"internal/imgproxy/imgproxy.go":   "sidecar",
	"internal/imgproxy/sniff_test.go": "sidecar",
}

// The player core's comments describe the app it is part of
// (aria.fm-i24e.19.52). After the cut-over 77 lines under app/, internal/
// and pkg/ still said what "the frontend" does with a value, called App
// "the Wails service layer" and told the reader to keep a Go type in sync
// with frontend/src/types. The UI is cmd/aria.fm, in the same process.
func TestCoreCommentsDescribeTheNativeApp(t *testing.T) {
	n := 0
	walk(t, func(rel string) {
		// internal/migrate/electron's subject is the old shell itself: it
		// closes a running 0.8.x app and sweeps its profile, so it names the
		// sidecar and the Electron layout in the present tense on purpose
		// (aria.fm-supe.8.1). internal/window is the UI ported 1:1 from that
		// shell's TSX, and its parity tests name the frontend they match on
		// purpose; it was cmd/aria.fm, outside this rule, until aria.fm-supe.8.2.
		if !strings.HasPrefix(rel, "app/") && !strings.HasPrefix(rel, "internal/") && !strings.HasPrefix(rel, "pkg/") ||
			strings.HasPrefix(rel, "internal/repocheck/") || strings.HasPrefix(rel, "internal/migrate/electron/") ||
			strings.HasPrefix(rel, "internal/window/") {
			return
		}
		n++
		for i, line := range strings.Split(read(t, rel), "\n") {
			if !oldShell.MatchString(line) || history.MatchString(line) {
				continue
			}
			if other, ok := otherMeaning[rel]; ok && strings.Contains(strings.ToLower(line), strings.ToLower(other)) {
				continue
			}
			t.Errorf("%s:%d describes the old shell in the present tense: %s", rel, i+1, strings.TrimSpace(line))
		}
	}, ".go")
	if n < 50 {
		t.Fatalf("read %d files under app, internal and pkg; the walk is not reaching them", n)
	}
}
