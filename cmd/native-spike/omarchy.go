package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Following the desktop's Omarchy theme (docs/theming.md, aria.fm-q6ub).
//
// Detection is file presence AND linux. Every other platform is untouched,
// and nothing selects Omarchy automatically: it is one row in the picker
// that only appears when a desktop theme was found.

// omarchyCurrent is the directory omarchy-theme-set swaps a theme into.
//
// THE SWAP TRAP: it applies a theme by `rm -rf current/theme; mv
// next-theme current/theme`, so anything watching current/theme goes stale
// the first time the user switches. Watch the parent, which survives.
func omarchyCurrent() string {
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		state = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(state, "omarchy", "current")
}

// omarchyColorFile is the file the palette is read from: a theme author's
// own aria-fm.toml wins over colors.toml.
//
// omarchy-theme-set copies an installed theme's files except .lua and the
// terminal configs, so an aria-fm.toml beside colors.toml is staged like
// any other colour file. That is a free per-theme override with no upstream
// change (docs/theming.md).
func omarchyColorFile() string {
	dir := filepath.Join(omarchyCurrent(), "theme")
	for _, name := range []string{"aria-fm.toml", "colors.toml"} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

// readOmarchy is the live desktop palette as a tier-C document, or ok
// false when there is nothing to follow.
func readOmarchy() (themeDoc, bool) {
	if runtime.GOOS != "linux" {
		return themeDoc{}, false
	}
	path := omarchyColorFile()
	if path == "" {
		return themeDoc{}, false
	}
	keys := parseOmarchyColors(path)
	if len(keys) == 0 {
		// A legacy theme that predates colors.toml. The canonical resolver
		// handles alias resolution and the derived shades, so it is the
		// fallback rather than a second parser here.
		keys = omarchyThemeColorAll(path)
	}
	background, foreground := keys["background"], keys["foreground"]
	if !hexPattern.MatchString(background) || !hexPattern.MatchString(foreground) {
		return themeDoc{}, false
	}
	mode := keys["mode"]
	if mode == "" {
		mode = keys["theme_type"]
	}
	if mode != "dark" && mode != "light" {
		mode = inferMode(background)
	}
	doc := themeDoc{
		schema:  schemaVersion,
		slug:    "omarchy",
		name:    omarchyName(),
		mode:    mode,
		tier:    "C",
		source:  "omarchy",
		anchors: themeAnchors{background: background, foreground: foreground},
	}
	if accent := keys["accent"]; hexPattern.MatchString(accent) {
		doc.accent = accent
	}
	return doc, true
}

// omarchyName is the display name omarchy-theme-set writes beside the
// theme directory, title-cased as the desktop shows it.
func omarchyName() string {
	data, err := os.ReadFile(filepath.Join(omarchyCurrent(), "theme.name"))
	name := strings.TrimSpace(string(data))
	if err != nil || name == "" {
		return "desktop theme"
	}
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' })
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// parseOmarchyColors reads the `key = "value"` lines colors.toml is, which
// is all the file is: a flat table of strings with comments. Anything with
// a section header or an array is left to the resolver below.
func parseOmarchyColors(path string) map[string]string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		value = strings.Trim(value, `"'`)
		out[strings.TrimSpace(key)] = value
	}
	return out
}

// omarchyThemeColorAll asks the canonical resolver for every colour,
// tab-separated: it handles alias resolution, the derived shades
// (dark_bg, lighter_bg, muted, selection) and the mode / theme_type key
// for themes that predate colors.toml.
func omarchyThemeColorAll(path string) map[string]string {
	cmd := exec.Command("omarchy-theme-color", "--file", path, "--all")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	keys := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		name, value, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		keys[strings.TrimSpace(name)] = strings.TrimSpace(value)
	}
	return keys
}

// omarchyPoll is how often the follower looks for a swap. A poll rather
// than an inotify watch on the parent directory: the spike adds no
// dependency for it, and the cost of a stat a second is nothing beside a
// frame.
const omarchyPoll = time.Second

// omarchyKey is the palette a document carries, as one string: what the
// follower compares, so a rewritten file whose colours did not move emits
// nothing.
func omarchyKey(doc themeDoc) string {
	return strings.Join([]string{doc.name, doc.mode, doc.anchors.background, doc.anchors.foreground, doc.accent}, "\x00")
}

// followOmarchy re-reads the desktop palette until stop closes, applying
// it on change only — a swap rewrites every file under current/, so the
// palette itself is what says whether anything moved.
//
// It runs only while omarchy is selected (docs/theming.md).
func (s *shell) followOmarchy(stop <-chan struct{}) {
	last, _ := readOmarchy()
	key := omarchyKey(last)
	for {
		select {
		case <-stop:
			return
		case <-time.After(omarchyPoll):
		}
		doc, ok := readOmarchy()
		if !ok || omarchyKey(doc) == key {
			continue
		}
		key = omarchyKey(doc)
		s.update(func() {
			if s.theme().ref != "omarchy" {
				return // the listener moved on while this was in flight
			}
			s.theme().ctx.omarchy = &doc
			s.applyTheme("omarchy")
		})
	}
}
