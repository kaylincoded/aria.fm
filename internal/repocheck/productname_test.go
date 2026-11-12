package repocheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The product is aria.fm. "aria" on its own, where the product is meant, is
// not its name: two toasts said it, as the TSX they were ported from did,
// and every line the player core logs began "aria:" (aria.fm-i24e.22).

var ariaWord = regexp.MustCompile(`(?i)aria`)

func wordByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// bareName reports whether s has "aria" standing as a word of its own. Part
// of a longer name it is something else's name and passes: aria.fm, aria-fm,
// aria.log, /usr/bin/aria, fm.aria.Client, ARIA_SHOTS.
func bareName(s string) bool {
	for _, m := range ariaWord.FindAllStringIndex(s, -1) {
		i, j := m[0], m[1]
		if i > 0 && (wordByte(s[i-1]) || strings.IndexByte("/.-", s[i-1]) >= 0) {
			continue
		}
		if j < len(s) && wordByte(s[j]) {
			continue
		}
		if j+1 < len(s) && strings.IndexByte("/.-", s[j]) >= 0 && wordByte(s[j+1]) {
			continue
		}
		return true
	}
	return false
}

func TestBareName(t *testing.T) {
	for s, want := range map[string]bool{
		"aria isn't showing up yet":            true,
		"lost sight of aria for a moment":      true,
		"so aria can't stream":                 true,
		"aria: update available":               true,
		"Aria's full surface":                  true,
		"and aria has none: the volume":        true,
		"it runs under aria.":                  true,
		"aria.fm isn't showing up yet":         false,
		"Using aria.fm's palette.":             false,
		"aria.fm: update available":            false,
		"~/.config/aria.fm/logs/aria.log":      false,
		"/usr/bin/aria":                        false,
		"aria-fm --version":                    false,
		"org.mpris.MediaPlayer2.aria":          false,
		"fm.aria.Client":                       false,
		"ARIA_SHOTS":                           false,
		"an aria-label, a variable":            false,
		"Arial":                                false,
		"the malaria of copy":                  false,
		"Quit the old aria.fm, then aria.fm.":  false,
		"Quit the old aria.fm, then aria too.": true,
	} {
		if got := bareName(s); got != want {
			t.Errorf("bareName(%q) = %v, want %v", s, got, want)
		}
	}
}

// productNameGo are the directories whose string literals someone reads:
// the UI's copy, what the app and its packages write to aria.log, and what
// the probes and tools under cmd/ print, or leave on the account they are
// run against: one created a playlist named with the bare word
// (aria.fm-i24e.33).
var productNameGo = []string{"cmd/", "app/", "internal/", "pkg/"}

// nameAsValue lists, by file, the literals where the word is a value and
// not copy. Each was looked at.
var nameAsValue = map[string][]string{
	// The wordmark: "aria" and ".fm" are two runs side by side, the second
	// in the accent color.
	"cmd/aria.fm/chrome.go": {"aria"},
	"cmd/aria.fm/stages.go": {"aria"},
	// The native palette's id in settings.json's ui.theme, and the pattern
	// a theme reference is held to.
	"cmd/aria.fm/themepref.go":      {"aria"},
	"cmd/aria.fm/fixture_prefs.go":  {"aria"},
	"internal/settings/settings.go": {"aria"},
	"app/preferences.go":            {`^(?:aria|omarchy|(?:builtin|custom):[a-z0-9]+(?:-[a-z0-9]+)*)$`},
	// The MPRIS bus name's last element: org.mpris.MediaPlayer2.aria.
	"app/mpris_bridge.go": {"aria"},
	// An event's name.
	"app/app.go":                     {"aria:heartbeat"},
	"internal/signinproof/events.go": {"aria:heartbeat"},
}

// productNameProse are the files a user reads as text: the README, the
// packaging recipes and their notes, and the release notes What's New shows.
var productNameProse = []string{"README.md", "packaging/", "docs/releases/"}

var (
	codeSpan  = regexp.MustCompile("`[^`\n]*`")
	codeFence = regexp.MustCompile("(?ms)^```.*?^```[^\n]*$")
)

func TestTheProductIsNeverBareAria(t *testing.T) {
	under := func(rel string, roots []string) bool {
		for _, r := range roots {
			if rel == r || strings.HasSuffix(r, "/") && strings.HasPrefix(rel, r) {
				return true
			}
		}
		return false
	}

	literals, files := 0, 0
	walk(t, func(rel string) {
		if !under(rel, productNameGo) || strings.HasSuffix(rel, "_test.go") {
			return
		}
		files++
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, filepath.Join(root, rel), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		// An argument of filepath.Join is a path's element, a directory's
		// name: <cache>/aria/lib.
		pathElement := map[token.Pos]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			if _, ok := n.(*ast.ImportSpec); ok {
				return false
			}
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Join" {
					if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "filepath" {
						for _, arg := range call.Args {
							pathElement[arg.Pos()] = true
						}
					}
				}
				return true
			}
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING || pathElement[lit.Pos()] {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatalf("%s: %v", fset.Position(lit.Pos()), err)
			}
			literals++
			if !bareName(s) {
				return true
			}
			for _, value := range nameAsValue[rel] {
				if s == value {
					return true
				}
			}
			t.Errorf("%s:%d says \"aria\" where the product is aria.fm: %q", rel, fset.Position(lit.Pos()).Line, s)
			return true
		})
	}, ".go")
	if files < 50 || literals < 1000 {
		t.Fatalf("read %d string literals in %d files; the walk is not reaching the source", literals, files)
	}

	prose := 0
	walk(t, func(rel string) {
		if !under(rel, productNameProse) {
			return
		}
		prose++
		text := read(t, rel)
		// A fenced block or a `span` holds a command or a path: `aria` there
		// is the name of the symlink the packages install.
		text = codeSpan.ReplaceAllString(codeFence.ReplaceAllString(text, ""), "")
		for i, line := range strings.Split(text, "\n") {
			if bareName(line) {
				t.Errorf("%s says \"aria\" where the product is aria.fm (line %d with code removed): %.160s", rel, i+1, strings.TrimSpace(line))
			}
		}
	}, ".md", "PKGBUILD", ".SRCINFO", ".spec", ".rb", ".yml", ".xml", ".desktop")
	if prose < 20 {
		t.Fatalf("read %d prose files; the walk is not reaching them", prose)
	}
}
