package repocheck

import (
	"regexp"
	"strings"
	"testing"
)

// livingDocs are the documents that describe the tree as it is. Records of
// past work (docs/verification, docs/planning-artifacts, release notes) are
// history and name what existed then.
var livingDocs = []string{
	"README.md",
	"docs/features.md",
	"docs/install.md",
	".gitlab/issue_templates/Bug.md",
	"docs/development-guide.md",
	"docs/theming.md",
	"docs/THEME-CREDITS.md",
	"docs/motion-and-shaders.md",
	"packaging/README.md",
	"packaging/flatpak/fm.aria.Client.yml",
	"AGENTS.md",
	"docs/architecture.md",
	"docs/RELEASING.md",
	"docs/index.md",
	"docs/project-overview.md",
	"docs/source-tree-analysis.md",
	"docs/releases/README.md",
}

// repoPath finds a path into the tree written in prose: one of the
// top-level directories, a slash, and the rest.
var repoPath = regexp.MustCompile(`(?:scripts|internal|cmd|app|pkg|packaging|docs|frontend|electron)/[A-Za-z0-9_./-]*[A-Za-z0-9_]`)

// goneOnPurpose are the paths a living document names while saying they no
// longer exist, each with the words on its line that say so. Anything else
// a document names has to be there.
var goneOnPurpose = map[string][]string{
	"docs/theming.md": {
		"scripts/check-theme-tokens.sh",  // "Two gates of the web frontend went with it"
		"scripts/theme-contact-sheet.sh", // the same paragraph
	},
	"docs/architecture.md": {
		"cmd/aria-server", // "Until the cut-over the same backend sat behind …"
	},
	"docs/RELEASING.md": {
		"docs/releases/v0.9.0-rc1.md", // an example: "when there is something to say to testers"
	},
}

// The living documents name files that exist (aria.fm-i24e.19.52). After
// the cut-over they still sent a reader to frontend/dist, internal/webui,
// internal/omarchy, internal/auth/store.go and scripts that were deleted,
// and docs/THEME-CREDITS.md named a generator that was gone.
func TestLivingDocsNameFilesThatExist(t *testing.T) {
	for _, doc := range livingDocs {
		allowed := map[string]bool{}
		for _, p := range goneOnPurpose[doc] {
			allowed[p] = true
		}
		for i, line := range strings.Split(read(t, doc), "\n") {
			for _, loc := range repoPath.FindAllStringIndex(line, -1) {
				path := line[loc[0]:loc[1]]
				if loc[0] > 0 {
					// Part of something longer: a URL, an installed path
					// (/app/share/…), another directory's file, a package
					// path (aria.fm/internal/…).
					if prev := line[loc[0]-1]; prev == '/' || prev == '.' || prev == '-' || prev == '_' ||
						prev >= 'a' && prev <= 'z' || prev >= 'A' && prev <= 'Z' || prev >= '0' && prev <= '9' {
						continue
					}
				}
				rest := line[loc[1]:]
				// A pattern or a placeholder, not a path: dist/aria-fm-*,
				// docs/releases/<tag>.md.
				if strings.HasPrefix(rest, "*") || strings.HasPrefix(rest, "<") || strings.HasPrefix(rest, "-*") ||
					strings.HasPrefix(rest, "/*") || strings.HasPrefix(rest, "/<") || strings.HasPrefix(rest, "…") {
					continue
				}
				if allowed[path] || exists(path) {
					continue
				}
				t.Errorf("%s:%d names %s, which does not exist: %s", doc, i+1, path, strings.TrimSpace(line))
			}
		}
	}
}

// The specific statements the sweep found false, held to what replaced
// them.
func TestDocsSayWhatTheNativeAppDoes(t *testing.T) {
	bug := read(t, ".gitlab/issue_templates/Bug.md")
	for _, stale := range []string{"aria-server", "sidecar", "Settings ▸ About"} {
		if strings.Contains(bug, stale) {
			t.Errorf("the bug template still says %q", stale)
		}
	}
	// A report needs the log, and the app writes it to a file wherever it
	// was started from: "run it from a terminal and paste" got nothing
	// from a launcher.
	for _, want := range []string{"~/.config/aria.fm/logs/aria.log", "~/Library/Logs/aria.fm/aria.log", `%APPDATA%\aria.fm\logs\aria.log`, "Preferences ▸ About"} {
		if !strings.Contains(bug, want) {
			t.Errorf("the bug template does not name %s", want)
		}
	}

	for _, doc := range []string{"README.md", "docs/features.md", "docs/install.md"} {
		if strings.Contains(read(t, doc), "self-contained AppImage") {
			t.Errorf("%s calls the AppImage self-contained; it holds the executable and needs the system's GTK 3 and ALSA", doc)
		}
	}

	motion := read(t, "docs/motion-and-shaders.md")
	if strings.Contains(motion, "**Stack reality:** React") {
		t.Errorf("docs/motion-and-shaders.md still gives React, Tailwind and Electron as the stack")
	}

	credits := read(t, "docs/THEME-CREDITS.md")
	if strings.Contains(credits, "gen-theme-credits") {
		t.Errorf("docs/THEME-CREDITS.md names the deleted generator")
	}

	// What task lint needs is written down where the task is documented.
	if guide := read(t, "docs/development-guide.md"); !strings.Contains(guide, "`task lint` needs a golangci-lint built with a Go at least as new") {
		t.Errorf("docs/development-guide.md does not say what task lint needs")
	}
}

// MyGo's single-instance lock answers "only instance" whenever it cannot
// take the lock, and offers nothing to ask afterwards whether it holds one,
// so the app cannot log a lock that failed open (aria.fm-i24e.33). What is
// left is the list of ways it does, in docs/architecture.md, for whoever
// reads a report of two instances. The list was read from one version of
// MyGo's single_instance.go: this fails when go.mod moves to another, until
// the file has been read again and the paragraph says so.
func TestTheLockNotesAreForThePinnedMyGo(t *testing.T) {
	m := regexp.MustCompile(`(?m)^\s*github\.com/egoist/mygo (v\S+)`).FindStringSubmatch(read(t, "go.mod"))
	if m == nil {
		t.Fatal("go.mod no longer requires github.com/egoist/mygo")
	}
	doc := read(t, "docs/architecture.md")
	if want := "Read from MyGo " + m[1] + "'s `single_instance.go`"; !strings.Contains(doc, want) {
		t.Errorf("docs/architecture.md does not say %q: where the single-instance lock fails open is described from another version of MyGo, or not at all. Read that file in the version go.mod has and bring the list up to date", want)
	}
	for _, way := range []string{"$XDG_RUNTIME_DIR", "100 bytes", "Flatpak", "`go build`", "within a second", "`aria.fm: logging to`"} {
		if !strings.Contains(doc, way) {
			t.Errorf("docs/architecture.md's notes on the lock no longer mention %s", way)
		}
	}
	// The line the notes tell a reader to look for is the one the app logs.
	if !strings.Contains(read(t, "internal/platform/applog.go"), `appLog.Info("aria.fm: logging to "`) {
		t.Error("cmd/aria.fm/applog.go no longer logs \"aria.fm: logging to …\", which docs/architecture.md tells a reader to count")
	}
}

// The living documents were read against the tree after the two fix runs
// (aria.fm-i24e.19, aria.fm-i24e.21 to .25) and this round, and described
// several things as they were before: where the backend is built, what the
// log does with a terminal or a pipe, how an AppImage is updated, how long
// the tests take, a perf gate "being rebuilt" that had been, and a license
// claim the notices contradict (aria.fm-i24e.33). Each statement that was
// false is held gone, and what replaced it held present, with the code it
// describes checked where one line can say it.
func TestDocsFollowTheFixRuns(t *testing.T) {
	flat := func(rel string) string { return strings.Join(strings.Fields(read(t, rel)), " ") }
	for _, c := range []struct {
		doc    string
		gone   []string
		states []string
	}{
		{"docs/architecture.md",
			[]string{"`openApp()`", "about 2.5 minutes", "The UI offers a restart through MyGo's `App.Relaunch`.", "Without a terminal the file takes over fds 1 and 2, which also catches"},
			[]string{"`boot.Open()`", "`$APPDIR`", "`internal/platform/bootfail.go`", "`internal/platform/hangup_unix.go`", "`AppImageMovedError`", "`settings.Open`", "`cmd/finish-deb`", "can't update itself"}},
		{"docs/RELEASING.md",
			[]string{"about 2.5 minutes", "the AppImage replaces the file at `$APPIMAGE`;"},
			[]string{"`$APPDIR`", "moved or renamed while it runs"}},
		{"docs/development-guide.md",
			[]string{"~2.5 min", "is being rebuilt", "Launched without a terminal, the file also takes stdout/stderr, so it catches"},
			[]string{"settings.unreadable-", "`scripts/perf-harness.sh`", "a pipe, a file or the journal"}},
		{"AGENTS.md", []string{"2.5 minutes"}, nil},
		{"README.md", []string{"MIT throughout"}, []string{"THIRD-PARTY-NOTICES.txt"}},
		// The README's feature list, moved out of it (aria.fm-e3gq).
		{"docs/features.md", []string{"MIT throughout"}, []string{"`cmd/finish-deb`", "THIRD-PARTY-NOTICES.txt"}},
		{"docs/source-tree-analysis.md",
			[]string{"openApp", "mac-sign-app"},
			[]string{"boot/", "repocheck/", "finish-deb/", "boot.Open"}},
		{"docs/index.md", []string{"openApp"}, []string{"internal/boot"}},
		{"docs/project-overview.md", []string{"is being rebuilt"}, []string{"`scripts/perf-harness.sh`"}},
		{"docs/theming.md", []string{"(`main.go`) — the pre-paint"}, []string{"(`window.go`)"}},
	} {
		text := flat(c.doc)
		for _, stale := range c.gone {
			if strings.Contains(text, stale) {
				t.Errorf("%s still says %q", c.doc, stale)
			}
		}
		for _, want := range c.states {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not say %q", c.doc, want)
			}
		}
	}

	// The code those statements describe.
	for file, has := range map[string]string{
		"internal/window/open.go":      "boot.Open()",
		"internal/window/window.go":    `BackgroundColor: windowGround(s)`,
		"internal/platform/applog.go":  "alsoTo{file: f, also: os.Stderr}",
		"internal/updater/appimage.go": "type AppImageMovedError struct",
		"internal/boot/boot.go":        "settings.Open(",
		"scripts/package-native.sh":    "go run ./cmd/finish-deb",
	} {
		if !strings.Contains(read(t, file), has) {
			t.Errorf("%s no longer has %q, which the documents describe: read them again", file, has)
		}
	}
	if exists("scripts/mac-sign-app.sh") || !exists("scripts/perf-harness.sh") || !exists("cmd/perf-harness") {
		t.Error("the scripts the documents name, or leave out, are not as they were read")
	}
}
