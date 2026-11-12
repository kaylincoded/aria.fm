package repocheck

import (
	"strings"
	"testing"
)

// What the cut-over left with nothing to call it stays gone
// (aria.fm-i24e.19.52): a script for signing an Electron bundle by hand
// (mygo signs), a report renderer run with bun, the method the web
// frontend's console was piped through, the image proxy's HTTP handler, and
// the ignore rule for a binary no command builds.
func TestRetiredCodeStaysGone(t *testing.T) {
	for _, file := range []string{"scripts/mac-sign-app.sh", "scripts/render-report.mjs"} {
		if exists(file) {
			t.Errorf("%s is back; nothing calls it", file)
		}
	}
	for file, gone := range map[string]string{
		"app/app.go":                    "func (a *App) LogFrontend(",
		"internal/imgproxy/imgproxy.go": "func (s *Service) ServeHTTP(",
		".gitignore":                    "\n/aria-server\n",
	} {
		if strings.Contains(read(t, file), gone) {
			t.Errorf("%s still has %q", file, strings.TrimSpace(gone))
		}
	}
}
