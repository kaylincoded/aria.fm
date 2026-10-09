package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// codeOf returns f's source with every comment removed, so prose that
// mentions GetSecret does not read as a use of it.
func codeOf(t *testing.T, path string) string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	file.Comments = nil
	ast.Inspect(file, func(n ast.Node) bool {
		if d, ok := n.(*ast.FuncDecl); ok {
			d.Doc = nil
		}
		if d, ok := n.(*ast.GenDecl); ok {
			d.Doc = nil
		}
		return true
	})
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, file); err != nil {
		t.Fatalf("printing %s: %v", path, err)
	}
	return buf.String()
}

// Contract C-2: "Keyring state shown by ENTRY NAME ONLY, never value."
// Checked at the source level: a program cannot call a function it does not
// contain, and the check holds on machines with no keyring.
func TestBinaryNeverReadsASecretValue(t *testing.T) {
	// GetSecret is the only Secret Service call that returns contents;
	// ss.Secret and OpenSession exist solely to serve it.
	forbidden := []string{"GetSecret", "OpenSession", "ss.Secret{", "NewSecret("}

	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no sources found — this test would pass vacuously")
	}
	var checked int
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		code := codeOf(t, f)
		checked++
		for _, bad := range forbidden {
			if strings.Contains(code, bad) {
				t.Errorf("%s references %q — this binary must never be able to read a keyring value", f, bad)
			}
		}
	}
	if checked == 0 {
		t.Fatal("every source was skipped — this test would pass vacuously")
	}
	t.Logf("checked %d non-test source file(s) for %v", checked, forbidden)
}

// The other half: the inventory must search by service alone. A search that
// also pinned username would mirror the app and hide the same duplicates
// (see inventory).
func TestInventorySearchesByServiceAlone(t *testing.T) {
	if _, err := os.Stat("keyring_linux.go"); err != nil {
		t.Skipf("no linux keyring implementation here: %v", err)
	}
	src := codeOf(t, "keyring_linux.go")
	if !strings.Contains(src, `SearchItems(collection, map[string]string{"service": service})`) {
		t.Error("inventory no longer searches by service alone; a narrower search cannot see a shadowed entry")
	}
	if strings.Contains(src, `"username": `) && !strings.Contains(src, `goKeyringAttrs`) {
		t.Error("a username-pinned search appeared in the inventory path")
	}
}
