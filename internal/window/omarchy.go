package window

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"aria.fm/internal/theme"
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
func readOmarchy() (theme.ThemeDoc, bool) {
	if runtime.GOOS != "linux" {
		return theme.ThemeDoc{}, false
	}
	path := omarchyColorFile()
	if path == "" {
		return theme.ThemeDoc{}, false
	}
	keys := parseOmarchyColors(path)
	if len(keys) == 0 {
		// A legacy theme that predates colors.toml. The canonical resolver
		// handles alias resolution and the derived shades, so it is the
		// fallback rather than a second parser here.
		keys = omarchyThemeColorAll(path)
	}
	background, foreground := keys["background"], keys["foreground"]
	if !theme.HexPattern.MatchString(background) || !theme.HexPattern.MatchString(foreground) {
		return theme.ThemeDoc{}, false
	}
	mode := keys["mode"]
	if mode == "" {
		mode = keys["theme_type"]
	}
	if mode != "dark" && mode != "light" {
		mode = theme.InferMode(background)
	}
	doc := theme.ThemeDoc{
		Schema:  theme.SchemaVersion,
		Slug:    "omarchy",
		Name:    omarchyName(),
		Mode:    mode,
		Tier:    "C",
		Source:  "omarchy",
		Anchors: theme.ThemeAnchors{Background: background, Foreground: foreground},
	}
	if accent := keys["accent"]; theme.HexPattern.MatchString(accent) {
		doc.Accent = accent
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
	defer func() { _ = f.Close() }()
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
// than an inotify watch on the parent directory: the app adds no
// dependency for it, and the cost of a stat a second is nothing beside a
// frame.
const omarchyPoll = time.Second

// omarchyKey is the palette a document carries, as one string: what the
// follower compares, so a rewritten file whose colours did not move emits
// nothing.
func omarchyKey(doc theme.ThemeDoc) string {
	return strings.Join([]string{doc.Name, doc.Mode, doc.Anchors.Background, doc.Anchors.Foreground, doc.Accent}, "\x00")
}

// followOmarchy re-reads the desktop palette until stop closes, applying
// it on change only — a swap rewrites every file under current/, so the
// palette itself is what says whether anything moved.
//
// applied is the key of the palette the app wears as the follower starts,
// "" for none, and the first read is made at once: what is compared is what
// was applied, not the file as it happens to be now, so a desktop that
// moved between the last read and the pick is caught on the spot instead of
// never (aria.fm-i24e.19.33).
//
// It runs only while omarchy is selected (docs/theming.md).
func (s *Shell) followOmarchy(stop <-chan struct{}, applied string) {
	key := applied
	for {
		if doc, ok := readOmarchy(); ok && omarchyKey(doc) != key {
			key = omarchyKey(doc)
			s.update(func() {
				t := s.theme()
				if t.ref != "omarchy" {
					return // the listener moved on while this was in flight
				}
				t.ctx.omarchy = &doc
				s.applyTheme("omarchy")
				// A pick's cross-fade still in flight ends on the desktop's
				// palette, not on the one it set out for.
				if t.fade != nil {
					t.fade.to = s.k
				}
			})
		}
		select {
		case <-stop:
			return
		case <-time.After(omarchyPoll):
		}
	}
}

// rereadOmarchy reads the desktop palette again, beside the main thread,
// for the picker: the theme the desktop wore at boot is not the one it
// wears when Preferences opens, and one may have appeared or gone since.
// While Omarchy is selected the follower keeps it current, and holds the
// palette in use when the desktop's goes away, so this leaves it alone.
func (s *Shell) rereadOmarchy() {
	if runtime.GOOS != "linux" {
		return
	}
	background(func() {
		doc, ok := readOmarchy()
		s.update(func() {
			t := s.theme()
			switch {
			case t.ref == "omarchy":
			case ok:
				t.ctx.omarchy = &doc
			default:
				t.ctx.omarchy = nil
			}
		})
	})
}
