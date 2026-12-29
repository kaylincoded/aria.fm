package ariafm

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode"
)

var update = flag.Bool("update", false, "rewrite THIRD-PARTY-NOTICES.txt from the module graph and the files it names")

// repoRoot is the repository's top: this package's directory.
const repoRoot = "."

// targets are the platforms a release ships. A module linked on any of them
// is in the notices: one file serves every package.
var targets = []string{"linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64", "windows/amd64"}

// firstParty are this project's own modules, under the app's license.
func firstParty(module string) bool {
	return module == "aria.fm" || strings.HasPrefix(module, "aria.fm/")
}

// licenseFile matches the files a module states its terms in.
var licenseFile = regexp.MustCompile(`(?i)^(licen[sc]e|copying|notice|patents|authors|copyright)([-._].*)?$`)

// component is one thing the app includes that isn't a Go module: its
// license text is a file in this repository.
type component struct {
	name, what, url string
	files           []string // repo-relative
}

// components is kept by hand: nothing lists these the way go.mod lists
// modules. TestEveryEmbeddedFontHasANotice holds the fonts to it.
var components = []component{
	{
		name: "Go standard library and runtime",
		what: "Compiled into the executable.",
		url:  "https://go.dev",
		// The x/ modules below carry the same text with their PATENTS
		// grant; a distribution's Go may not ship the file at all.
		files: []string{"packaging/licenses/go.txt"},
	},
	{
		// noticeComponents finishes what, with where the crates linked
		// with it are listed.
		name: librespotName,
		what: "The Spotify playback library inside the librespot-ffi library the app loads " +
			"(gitlab.com/cmdly/librespot-ffi, part of this project and under its license; " +
			"built from the fork at gitlab.com/cmdly/librespot).",
		url:   "https://github.com/librespot-org/librespot",
		files: []string{"packaging/licenses/librespot.txt"},
	},
	{
		name:  "Creato Display",
		what:  "The app's typeface, embedded.",
		files: []string{"internal/window/fonts/LICENSE-creato-display.txt"},
	},
	{
		name:  "aria.fm Sans Text",
		what:  "Creato Display with a wider word space, for the app's smaller text; embedded.",
		files: []string{"internal/window/fonts/LICENSE-aria-fm-sans-text.txt"},
	},
	{
		name:  "Louis George Café",
		what:  "The wordmark's typeface, embedded.",
		files: []string{"internal/window/fonts/LICENSE-louis-george-cafe.txt"},
	},
	{
		name:  "Lucide",
		what:  "The icons, as path data.",
		url:   "https://lucide.dev",
		files: []string{"packaging/licenses/lucide.txt"},
	},
	{
		name:  "node-vibrant",
		what:  "The album palette extraction is a Go port of its quantizer and generator.",
		url:   "https://github.com/Vibrant-Colors/node-vibrant",
		files: []string{"packaging/licenses/node-vibrant.txt"},
	},
	{
		name: "Spotifast",
		what: "The rules for reading a pasted Spotify link are a Go port of its src/link.rs, and " +
			"playing through Soloist, its setup and the client ID steps follow its src/soloist and src/ui.",
		url:   "https://github.com/crmne/spotifast",
		files: []string{"packaging/licenses/spotifast.txt"},
	},
	{
		name:  "Color themes",
		what:  "The built-in themes take a palette and a name from the projects credited here.",
		files: []string{"docs/THEME-CREDITS.md"},
	},
}

const (
	librespotName = "librespot"
	// crateNoticesName heads the crates' section.
	crateNoticesName = "Rust crates in librespot-ffi"
	// crateNotices is the license texts of the Rust crates the librespot-ffi
	// library is built from: 287 at v0.1.9, which this repository never
	// sees, since it fetches the finished library. The file is made from
	// the pinned tag's Cargo.lock by scripts/gen-crate-notices.sh
	// (cargo-about), or taken by scripts/pin-librespot-ffi.sh from the copy
	// a librespot-ffi version publishes beside its libraries, and is
	// tracked, so the notices are generated from the tree alone.
	crateNotices = "packaging/licenses/librespot-ffi-crates.txt"
	// crateNoticesArtifact is the published copy's name in librespot-ffi's
	// package registry, and in librespot-ffi.sha256 once a version has one.
	crateNoticesArtifact = "librespot-ffi-THIRD-PARTY-NOTICES.txt"
)

// crateNoticesHeading is the first line of crateNotices for a librespot-ffi
// version: what ties the file to the version the tree pins.
func crateNoticesHeading(ffiVersion string) string {
	return "librespot-ffi " + ffiVersion + ": third-party Rust crates"
}

// noticeComponents is components with the librespot entry pointing at the
// crates' section, and that section after it, for the librespot-ffi version
// this tree pins.
func noticeComponents(ffiVersion string) []component {
	out := make([]component, 0, len(components)+1)
	for _, c := range components {
		if c.name != librespotName {
			out = append(out, c)
			continue
		}
		c.what += " librespot-ffi also links Rust crates, each under its own license: their notices " +
			"are below, under \"" + crateNoticesName + "\"."
		out = append(out, c, component{
			name: crateNoticesName,
			what: "Compiled into the librespot-ffi library the app loads. The list and the license " +
				"texts are generated from the Cargo.lock of librespot-ffi " + ffiVersion + ".",
			url:   "https://gitlab.com/cmdly/librespot-ffi",
			files: []string{crateNotices},
		})
	}
	return out
}

// ffiVersion is the librespot-ffi version this tree pins.
func ffiVersion(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot, "librespot-ffi.version"))
	if err != nil {
		t.Fatal(err)
	}
	v := strings.TrimSpace(string(b))
	if v == "" {
		t.Fatal("librespot-ffi.version is empty")
	}
	return v
}

// module is one Go module the app links, with the license files found at
// its root and beside the packages linked from it.
type module struct {
	path, version, dir string
	files              []string // absolute
}

// linkedModules asks the go tool what cmd/aria.fm links on every target.
func linkedModules(t *testing.T) []module {
	t.Helper()
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skipf("no go tool on PATH to read the module graph with: %v", err)
	}
	abs, err := filepath.Abs(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	type key struct{ path, version string }
	mods := map[key]*module{}
	seen := map[string]bool{}
	for _, target := range targets {
		goos, goarch, _ := strings.Cut(target, "/")
		// -e: the darwin loader embeds a dylib a checkout doesn't have,
		// which is an error on that package and no reason to lose its
		// imports.
		cmd := exec.Command(goTool, "list", "-e", "-deps",
			"-f", "{{with .Module}}{{.Path}}\t{{.Version}}\t{{.Dir}}\t{{$.Dir}}{{end}}", "./cmd/aria.fm")
		cmd.Dir = abs
		cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED=0", "GOFLAGS=")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list for %s: %v\n%s", target, err, stderr.String())
		}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			f := strings.Split(line, "\t")
			if len(f) != 4 || firstParty(f[0]) {
				continue
			}
			if f[2] == "" {
				t.Fatalf("%s %s has no directory: is the module downloaded?", f[0], f[1])
			}
			m := mods[key{f[0], f[1]}]
			if m == nil {
				m = &module{path: f[0], version: f[1], dir: f[2]}
				mods[key{f[0], f[1]}] = m
			}
			// A package's directory and each one above it, up to the
			// module's root: a module can hold code under other terms
			// in one corner (MyGo's shader compiler is Apache-2.0).
			for dir := f[3]; strings.HasPrefix(dir, m.dir); dir = filepath.Dir(dir) {
				if seen[dir] {
					break
				}
				seen[dir] = true
				entries, err := os.ReadDir(dir)
				if err != nil {
					t.Fatal(err)
				}
				for _, e := range entries {
					if e.Type().IsRegular() && licenseFile.MatchString(e.Name()) {
						m.files = append(m.files, filepath.Join(dir, e.Name()))
					}
				}
				if dir == m.dir {
					break
				}
			}
		}
	}
	if len(mods) < 10 {
		t.Fatalf("found %d third-party modules; the listing is not reading the module graph", len(mods))
	}
	list := make([]module, 0, len(mods))
	for _, m := range mods {
		sort.Strings(m.files)
		list = append(list, *m)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].path != list[j].path {
			return list[i].path < list[j].path
		}
		return list[i].version < list[j].version
	})
	return list
}

const rule = "================================================================================\n"

// text reads a license file as it goes into the notices: LF line endings,
// no trailing space, one newline at the end.
func text(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t\r")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n") + "\n"
}

// generate renders the notices.
func generate(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("aria.fm: third-party notices\n\n")
	b.WriteString("aria.fm is released under the MIT License (https://gitlab.com/cmdly/aria.fm).\n")
	b.WriteString("It includes the software, fonts and artwork listed below, each under the terms\n")
	b.WriteString("that follow its name.\n\n")
	b.WriteString("Contents\n\n")
	parts := noticeComponents(ffiVersion(t))
	for _, c := range parts {
		fmt.Fprintf(&b, "  %s\n", c.name)
	}
	mods := linkedModules(t)
	for _, m := range mods {
		fmt.Fprintf(&b, "  %s %s\n", m.path, m.version)
	}
	for _, c := range parts {
		b.WriteString("\n" + rule)
		b.WriteString(c.name + "\n")
		b.WriteString(wrap(c.what, 80))
		if c.url != "" {
			b.WriteString(c.url + "\n")
		}
		b.WriteString(rule)
		for _, f := range c.files {
			b.WriteString("\n" + text(t, filepath.Join(repoRoot, f)))
		}
	}
	for _, m := range mods {
		b.WriteString("\n" + rule)
		fmt.Fprintf(&b, "%s %s\n", m.path, m.version)
		b.WriteString("A Go module compiled into the executable.\n")
		b.WriteString(rule)
		if len(m.files) == 0 {
			t.Errorf("%s %s has no license file at its root or beside its packages", m.path, m.version)
		}
		for _, f := range m.files {
			rel, err := filepath.Rel(m.dir, f)
			if err != nil {
				t.Fatal(err)
			}
			if len(m.files) > 1 {
				fmt.Fprintf(&b, "\n[%s]\n", filepath.ToSlash(rel))
			}
			b.WriteString("\n" + text(t, f))
		}
	}
	return b.String()
}

// wrap breaks s at spaces into lines of at most width.
func wrap(s string, width int) string {
	var b strings.Builder
	n := 0
	for i, word := range strings.Fields(s) {
		switch {
		case i == 0:
		case n+1+len(word) > width:
			b.WriteByte('\n')
			n = 0
		default:
			b.WriteByte(' ')
			n++
		}
		b.WriteString(word)
		n += len(word)
	}
	b.WriteByte('\n')
	return b.String()
}

// The embedded notices are what the module graph and the named files
// produce now. A dependency added, bumped or dropped, a font or a theme
// credit changed, and this fails until the file is regenerated with -update.
func TestNoticesAreCurrent(t *testing.T) {
	if testing.Short() {
		t.Skip("lists the module graph for five targets")
	}
	want := generate(t)
	if t.Failed() {
		return
	}
	if *update {
		if err := os.WriteFile(NoticesFile, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s (%d bytes)", NoticesFile, len(want))
		return
	}
	if Notices == want {
		return
	}
	gotLines, wantLines := strings.Split(Notices, "\n"), strings.Split(want, "\n")
	for i := 0; i < len(gotLines) || i < len(wantLines); i++ {
		var g, w string
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if g != w {
			t.Fatalf("%s is stale; first difference at line %d:\n  have: %q\n  want: %q\n"+
				"regenerate: go test . -run TestNoticesAreCurrent -update", NoticesFile, i+1, g, w)
		}
	}
}

// The notices name what the bead found missing and carry its terms, read
// from the embedded text alone: this is what a user's copy says.
func TestNoticesCarryEveryLinkedLicense(t *testing.T) {
	for _, want := range []string{
		"github.com/egoist/mygo v",       // MIT
		"github.com/ebitengine/purego v", // Apache-2.0
		"github.com/ebitengine/oto/v3 v", // Apache-2.0, darwin and windows
		"modernc.org/sqlite v",           // BSD-3-Clause
		"github.com/godbus/dbus/v5 v",    // BSD-2-Clause
		"golang.org/x/image v",
		"github.com/go-text/typesetting v",
		"github.com/danieljoos/wincred v", // windows only
		"librespot",
		"Copyright (c) 2015 Paul Lietar",
		"Creato Display",
		"SIL OPEN FONT LICENSE Version 1.1",
		"Lucide Icons and Contributors",
		"Copyright (c) 2015 Jari Zwarts",
		"The Go Authors",
		"Apache License",
		"Theme credits",
	} {
		if !strings.Contains(Notices, want) {
			t.Errorf("the notices lack %q", want)
		}
	}
	// Attribution is the project's (Cmdly, in About); the notices are other
	// people's terms. This project's own license is not one of them, so
	// its copyright line is not in here.
	if holder := licenseHolder(t); strings.Contains(Notices, holder) {
		t.Errorf("the notices carry this project's own copyright holder; they are for third parties")
	}
	// Nor is the person LICENSE named before its holder was Cmdly, who is
	// the one this check was written against (aria.fm-i24e.19.52).
	if creditsName(Notices, formerHolder, formerHolderWords) {
		t.Errorf("the notices credit the person LICENSE used to name; attribution is Cmdly's")
	}
}

// licenseHolder is who LICENSE's copyright line names.
func licenseHolder(t *testing.T) string {
	t.Helper()
	own, err := os.ReadFile(filepath.Join(repoRoot, "LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	holder := regexp.MustCompile(`(?m)^Copyright \(c\) \d{4} (.+)$`).FindSubmatch(own)
	if holder == nil {
		t.Fatal("LICENSE has no copyright line to look for")
	}
	return string(holder[1])
}

// formerHolder is the SHA-256 of the name LICENSE's copyright line carried
// until its holder became Cmdly (aria.fm-i24e.22): lower case, its
// formerHolderWords words joined by single spaces. The notices check read
// that name from LICENSE so that the source would name no one; with LICENSE
// no longer carrying it, the digest is how the check still knows what to
// look for, and the source still names no one.
const (
	formerHolder      = "a5b911686369a1e0d4e7b802953c64698923cbb34ac8564f2449ce2d8826050c"
	formerHolderWords = 2
)

// creditsName reports whether text holds, as consecutive words in any case
// and with anything but letters between them, the name whose digest this is.
func creditsName(text, digest string, words int) bool {
	tokens := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) })
	for i := 0; i+words <= len(tokens); i++ {
		sum := sha256.Sum256([]byte(strings.Join(tokens[i:i+words], " ")))
		if hex.EncodeToString(sum[:]) == digest {
			return true
		}
	}
	return false
}

// The scan finds a name by its digest: one the notices do carry, a third
// party's, is found, across a line break and in capitals too.
func TestCreditsNameFindsANameByItsDigest(t *testing.T) {
	sum := sha256.Sum256([]byte("paul lietar"))
	digest := hex.EncodeToString(sum[:])
	for text, want := range map[string]bool{
		Notices:                          true,
		"Copyright (c) 2015 Paul Lietar": true,
		"maintained by PAUL\n    LIETAR <p@example.com>": true,
		"Paul and Lietar":         false,
		"Copyright (c) 2015 Paul": false,
		"":                        false,
	} {
		if got := creditsName(text, digest, 2); got != want {
			t.Errorf("creditsName(%.40q…) = %v, want %v", text, got, want)
		}
	}
}

// LICENSE is the MIT License with Cmdly as the copyright holder
// (aria.fm-i24e.22): attribution is the project's wherever a user reads it,
// and LICENSE ships in every package.
func TestLicenseHolderIsCmdly(t *testing.T) {
	if got := licenseHolder(t); got != "Cmdly" {
		// Not printed: the line may name a person.
		t.Errorf("LICENSE's copyright line names someone other than Cmdly")
	}
	own, err := os.ReadFile(filepath.Join(repoRoot, "LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	if creditsName(string(own), formerHolder, formerHolderWords) {
		t.Errorf("LICENSE names the person it used to; attribution is Cmdly's")
	}
	for _, want := range []string{
		"MIT License\n",
		"Permission is hereby granted, free of charge, to any person obtaining a copy",
		"The above copyright notice and this permission notice shall be included in all",
		"THE SOFTWARE IS PROVIDED \"AS IS\", WITHOUT WARRANTY OF ANY KIND",
	} {
		if !strings.Contains(string(own), want) {
			t.Errorf("LICENSE lacks %q: the license text is the MIT License's", want)
		}
	}
}

// Every font the app embeds is in the notices: the list of components is
// kept by hand, and a face added without its license is the gap this
// closes for the one kind of asset that has a directory to check.
func TestEveryEmbeddedFontHasANotice(t *testing.T) {
	dir := filepath.Join(repoRoot, "internal/window/fonts")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, c := range components {
		for _, f := range c.files {
			listed[filepath.Base(f)] = true
		}
	}
	fonts := 0
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".ttf") {
			continue
		}
		fonts++
		// creato-display-300.ttf is covered by LICENSE-creato-display.txt.
		family := name[:strings.LastIndex(name, "-")]
		if !listed["LICENSE-"+family+".txt"] {
			t.Errorf("fonts/%s is embedded and LICENSE-%s.txt is not a component of the notices", name, family)
		}
	}
	if fonts == 0 {
		t.Fatal("found no fonts in internal/window/fonts")
	}
}

func TestWriteNotices(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "not", "there", "yet")
	path, err := WriteNotices(dir)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, NoticesFile) {
		t.Errorf("path = %q", path)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != Notices || len(got) == 0 {
		t.Errorf("wrote %d bytes, the notices are %d", len(got), len(Notices))
	}
	// Again, over the old copy: an upgrade's notices replace the last.
	if _, err := WriteNotices(dir); err != nil {
		t.Errorf("second write: %v", err)
	}
}

// The notices carry the license of every Rust crate in the librespot-ffi
// library (aria.fm-i24e.25). They listed none and pointed at a Cargo.lock: a
// reader took the file for the whole of what the app ships. Read from the
// embedded text, which is what a user's copy says.
func TestNoticesCarryTheCrateLicenses(t *testing.T) {
	body := text(t, filepath.Join(repoRoot, crateNotices))
	if !strings.Contains(Notices, "\n"+crateNoticesName+"\n") {
		t.Fatalf("the notices have no %q section", crateNoticesName)
	}
	if !strings.Contains(Notices, body) {
		t.Errorf("the notices do not carry %s whole", crateNotices)
	}
	if !strings.Contains(Notices, "\n  "+crateNoticesName+"\n") {
		t.Errorf("the contents do not list %q", crateNoticesName)
	}
	// What the playback library is built on, each with terms of its own,
	// and the one license in the tree that is not a permissive one.
	for _, want := range []string{
		"\ntokio ", "\nrustls ", "\nring ", "\nsymphonia ", "\nlibrespot-core ",
		"Mozilla Public License 2.0 (MPL-2.0)", "Apache License 2.0 (Apache-2.0)",
	} {
		if !strings.Contains(Notices, want) {
			t.Errorf("the notices lack %q", strings.TrimSpace(want))
		}
	}
}

// The generator puts the crates' section right after librespot's entry,
// which points at it, and leaves the list kept by hand as it was.
func TestNoticeComponentsPlaceTheCrates(t *testing.T) {
	find := func(parts []component, name string) (component, int) {
		for i, c := range parts {
			if c.name == name {
				return c, i
			}
		}
		return component{}, -1
	}
	parts := noticeComponents("v9.9.9")
	lib, at := find(parts, librespotName)
	crates, next := find(parts, crateNoticesName)
	if at < 0 || next != at+1 {
		t.Fatalf("librespot at %d, the crates' section at %d; want it right after", at, next)
	}
	if len(crates.files) != 1 || crates.files[0] != crateNotices || !strings.Contains(crates.what, "librespot-ffi v9.9.9") {
		t.Errorf("the crates' section: %+v", crates)
	}
	if !strings.Contains(lib.what, crateNoticesName) {
		t.Errorf("librespot's entry does not point at the crates' section: %q", lib.what)
	}
	if len(parts) != len(components)+1 {
		t.Errorf("%d components, want the %d listed and the crates", len(parts), len(components))
	}
	if c, _ := find(components, librespotName); strings.Contains(c.what, "Rust crates") {
		t.Errorf("noticeComponents wrote into components: %q", c.what)
	}
}

// crateLine is a line of the crates' list: name, version, and the license
// expression the crate declares.
var crateLine = regexp.MustCompile(`^(\S+) (\d\S*) \((.+)\)$`)

// The crates' notices are the pinned version's, and whole (aria.fm-i24e.25).
//
// The first line names the librespot-ffi version the list was made for, and
// must be the one librespot-ffi.version pins: a bump that does not
// regenerate the list fails here, with what to run. Every crate in the
// list has a version and a license expression, and stands under at least
// one license text; nothing is listed as unknown. Where the pinned version
// publishes its own copy (a line in librespot-ffi.sha256), the file is that
// copy, byte for byte.
func TestCrateNoticesAreThePinnedVersions(t *testing.T) {
	version := ffiVersion(t)
	raw, err := os.ReadFile(filepath.Join(repoRoot, crateNotices))
	if err != nil {
		t.Fatalf("%v\nthe third-party notices need it: scripts/gen-crate-notices.sh makes it for %s", err, version)
	}
	lines := strings.Split(string(raw), "\n")
	if want := crateNoticesHeading(version); lines[0] != want {
		t.Fatalf("%s begins %q; librespot-ffi.version pins %s, so it must begin %q.\n"+
			"The list is another version's: run scripts/pin-librespot-ffi.sh, then scripts/gen-crate-notices.sh "+
			"if that version publishes none, then go test . -run TestNoticesAreCurrent -update",
			crateNotices, lines[0], version, want)
	}

	// The list, then the license sections: a rule, "Name (SPDX-id)", the
	// crates under it indented, a rule, the text.
	crates := map[string]string{}
	covered := map[string]bool{}
	rule := strings.Repeat("-", 80)
	sections := 0
	for i, line := range lines {
		if m := crateLine.FindStringSubmatch(line); m != nil && sections == 0 {
			crates[m[1]+" "+m[2]] = m[3]
			continue
		}
		if line != rule || i+2 >= len(lines) || !strings.HasSuffix(lines[i+1], ")") || strings.HasPrefix(lines[i+1], " ") {
			continue
		}
		sections++
		for j := i + 2; j < len(lines) && strings.HasPrefix(lines[j], "  "); j++ {
			covered[strings.TrimSpace(lines[j])] = true
		}
	}
	if len(crates) < 100 || sections < 5 {
		t.Fatalf("%s lists %d crates and %d license texts; the library is built from a few hundred", crateNotices, len(crates), sections)
	}
	for crate, expr := range crates {
		if strings.TrimSpace(expr) == "" || strings.Contains(expr, "Unknown") || strings.Contains(expr, "Ignore") {
			t.Errorf("%s has no license expression: %q", crate, expr)
		}
		if !covered[crate] {
			t.Errorf("%s is listed and stands under no license text", crate)
		}
	}
	for crate := range covered {
		if _, ok := crates[crate]; !ok {
			t.Errorf("%s stands under a license text and is not in the list", crate)
		}
	}

	pins, err := os.ReadFile(filepath.Join(repoRoot, "librespot-ffi.sha256"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(pins), "\n") {
		if f := strings.Fields(line); len(f) == 2 && !strings.HasPrefix(line, "#") && f[1] == crateNoticesArtifact {
			if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != f[0] {
				t.Errorf("%s has sha256 %s; %s publishes %s with %s, and the published copy is the one to ship (scripts/pin-librespot-ffi.sh writes it)",
					crateNotices, got, version, crateNoticesArtifact, f[0])
			}
		}
	}
}
