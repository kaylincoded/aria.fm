package window

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A text size's on sets the face for its size (fontFor), so a mono face set
// on the element inside the call is overwritten by it and the text draws in
// the sans: textXS.on(ui.Text(d).Style(style.Font(fontMono))) is Creato
// Display, whose colon is too faint to read 4:04 as a time (aria.fm-i08o).
// The face goes after: textXS.on(ui.Text(d)).Style(style.Font(fontMono)).
func TestNoMonoFaceIsSetInsideATextSize(t *testing.T) {
	call := regexp.MustCompile(`\b(text[A-Z0-9]\w*|textPx\([^()]*\))\.on\(`)
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(raw)
		for _, m := range call.FindAllStringIndex(src, -1) {
			inner := argument(src, m[1])
			if strings.Contains(inner, "Font(fontMono)") {
				line := strings.Count(src[:m[0]], "\n") + 1
				t.Errorf("%s:%d sets the mono face inside a text size's on, which overwrites it", f, line)
			}
		}
	}
}

// argument is the text of a call's argument list, from just after its
// opening parenthesis at start to its matching close.
func argument(src string, start int) string {
	depth, inString := 1, false
	for j := start; j < len(src); j++ {
		c := src[j]
		switch {
		case inString:
			if c == '\\' {
				j++
			} else if c == '"' {
				inString = false
			}
		case c == '"':
			inString = true
		case c == '(':
			depth++
		case c == ')':
			depth--
			if depth == 0 {
				return src[start:j]
			}
		}
	}
	return src[start:]
}
