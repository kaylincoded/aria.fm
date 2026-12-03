package window

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// icons_gen.go is tools/icons.txt generated (aria.fm-i24e.10): a name added
// to the list without regenerating, or a glyph left in the table after its
// name was dropped, fails here rather than at the first draw.
func TestIconsGenMatchesList(t *testing.T) {
	b, err := os.ReadFile("tools/icons.txt")
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			list = append(list, l)
		}
	}
	slices.Sort(list)
	list = slices.Compact(list)
	var gen []string
	for k := range lucideGen {
		gen = append(gen, k)
	}
	slices.Sort(gen)
	if !slices.Equal(list, gen) {
		t.Errorf("icons_gen.go is stale: run go generate (tools/genicons.py)\n icons.txt: %v\n generated: %v", list, gen)
	}
}

// Every glyph in the table is named somewhere in the app: one no page
// draws is dead weight in the binary and in tools/icons.txt.
func TestEveryIconIsUsed(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	var src strings.Builder
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "icons_gen.go" {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src.Write(b)
	}
	for k := range lucideGen {
		if !strings.Contains(src.String(), `"`+k+`"`) {
			t.Errorf("glyph %q is never named outside icons_gen.go", k)
		}
	}
}
