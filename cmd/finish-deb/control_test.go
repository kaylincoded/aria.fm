package main

import (
	"archive/tar"
	"bytes"
	"crypto/md5"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// MyGo writes the control file with "Section: utils" (the Electron
// releases' package was in sound), no Homepage, and installs no copyright
// file; lintian says so, and a package index files the player under
// utilities (aria.fm-i24e.33). finish-deb sets the fields it is given and
// installs a copyright file in Debian's machine-readable format, made from
// LICENSE and the third-party notices.

var testUpstream = upstream{name: "aria.fm", contact: "https://aria.fm/support", source: "https://gitlab.com/cmdly/aria.fm"}

const (
	testLicense = "MIT License\n\nCopyright (c) 2026 Cmdly\n\nPermission is hereby granted, free of charge.\n\nTHE SOFTWARE IS PROVIDED \"AS IS\".\n"
	testNotices = "aria.fm: third-party notices\n\nContents\n\n  a module v1.0.0\n\n====\na module v1.0.0\n====\n\nCopyright 2009 Its Authors.\n"
)

func withControl(t *testing.T) (before, after opened, out []byte, o options) {
	t.Helper()
	text, err := copyrightFile(testUpstream, []byte(testLicense), []byte(testNotices))
	if err != nil {
		t.Fatal(err)
	}
	o = options{
		scripts:   []script{{name: "postinst", body: []byte(testPostinst)}},
		keys:      entryKeys(tarballEntry),
		fields:    []string{"Section: sound", "Homepage: https://aria.fm"},
		copyright: text,
	}
	in := fixtureDeb(t)
	if out, err = finish(in, o); err != nil {
		t.Fatal(err)
	}
	return open(t, in), open(t, out), out, o
}

func TestFinishSetsTheControlFields(t *testing.T) {
	_, after, out, o := withControl(t)
	got := string(after.control["./control"].data)
	// The fixture's control with the section replaced where it stood, the
	// homepage before the description, which stays last with its
	// continuation line, and the size of what was added (below).
	want := strings.NewReplacer(
		"Section: utils\n", "Section: sound\n",
		"Description: ", "Homepage: https://aria.fm\nDescription: ",
		"Installed-Size: 36041\n", "Installed-Size: 36042\n",
	).Replace(mygoControl)
	if got != want {
		t.Errorf("the control file is\n%s\nwant\n%s", got, want)
	}

	// Again on its own output: the same file, no field twice.
	twice, err := finish(out, o)
	if err != nil {
		t.Fatal(err)
	}
	if again := string(open(t, twice).control["./control"].data); again != want {
		t.Errorf("a second run changed the control file:\n%s", again)
	}

	// A field whose old value ran over several lines loses all of them.
	folded, err := setFields([]byte("Package: p\nDepends: a,\n b,\n c\nDescription: d\n long\n"), []string{"Depends: z"})
	if err != nil || string(folded) != "Package: p\nDepends: z\nDescription: d\n long\n" {
		t.Errorf("replacing a folded field gave %q, %v", folded, err)
	}
	// With no description to go before, a new field goes last.
	last, err := setFields([]byte("Package: p\nVersion: 1\n"), []string{"Homepage: https://aria.fm"})
	if err != nil || string(last) != "Package: p\nVersion: 1\nHomepage: https://aria.fm\n" {
		t.Errorf("adding to a control with no description gave %q, %v", last, err)
	}
}

func TestFinishInstallsTheCopyrightFile(t *testing.T) {
	before, after, out, o := withControl(t)
	const at = "./usr/share/doc/aria-fm/copyright"
	if _, had := before.data[at]; had {
		t.Fatal("the fixture already has a copyright file")
	}
	got, ok := after.data[at]
	if !ok {
		t.Fatalf("no %s in the package: %q", at, after.names)
	}
	if !bytes.Equal(got.data, o.copyright) {
		t.Errorf("the installed copyright file is not the one given:\n%s", got.data)
	}
	if got.hdr.Mode != 0o644 || got.hdr.Typeflag != tar.TypeReg || got.hdr.Uname != "root" || got.hdr.Uid != 0 {
		t.Errorf("copyright: mode %o, type %q, owner %q (%d); want a root-owned 0644 file", got.hdr.Mode, got.hdr.Typeflag, got.hdr.Uname, got.hdr.Uid)
	}
	if !got.hdr.ModTime.Equal(before.data["./opt/aria-fm/aria-fm"].hdr.ModTime) {
		t.Errorf("copyright is dated %v, the rest of the package %v", got.hdr.ModTime, before.data["./opt/aria-fm/aria-fm"].hdr.ModTime)
	}
	// Its directories exist, as directories, once each and before it; what
	// the package already had comes first and unchanged.
	if !slices.Equal(after.names[:len(before.names)], before.names) {
		t.Errorf("the entries the package had were reordered: %q", after.names)
	}
	if added := after.names[len(before.names):]; !slices.Equal(added, []string{"./usr/share/doc/", "./usr/share/doc/aria-fm/", at}) {
		t.Errorf("added %q, want the two directories and the file, in that order", added)
	}
	for _, dir := range []string{"./usr/share/doc/", "./usr/share/doc/aria-fm/"} {
		if d := after.data[dir]; d.hdr == nil || d.hdr.Typeflag != tar.TypeDir || d.hdr.Mode != 0o755 || d.hdr.Uname != "root" {
			t.Errorf("%s is not a root-owned 0755 directory: %+v", dir, d.hdr)
		}
	}

	// md5sums lists it, truly, and every other line is as it was but the
	// desktop entry's.
	sums := string(after.control["./md5sums"].data)
	if line := fmt.Sprintf("%x  usr/share/doc/aria-fm/copyright\n", md5.Sum(o.copyright)); !strings.Contains(sums, line) {
		t.Errorf("md5sums lacks %q:\n%s", line, sums)
	}
	if b, a := strings.Count(string(before.control["./md5sums"].data), "\n"), strings.Count(sums, "\n"); a != b+1 {
		t.Errorf("md5sums went from %d lines to %d for one file added", b, a)
	}

	// Installed-Size is in KiB and counts the file: the fixture's 36041
	// plus this one's, rounded up.
	kib := (len(o.copyright) + 1023) / 1024
	if want := fmt.Sprintf("\nInstalled-Size: %d\n", 36041+kib); !strings.Contains(string(after.control["./control"].data), want) {
		t.Errorf("the control file lacks %q:\n%s", want, after.control["./control"].data)
	}

	// Again on its own output, with a longer file: replaced, not added, and
	// the size follows the difference.
	longer := o
	longer.copyright = append(slices.Clone(o.copyright), bytes.Repeat([]byte(" more\n"), 1024)...)
	twice, err := finish(out, longer)
	if err != nil {
		t.Fatal(err)
	}
	again := open(t, twice)
	if !slices.Equal(again.names, after.names) {
		t.Errorf("a second run changed the entries: %q", again.names)
	}
	if !bytes.Equal(again.data[at].data, longer.copyright) {
		t.Error("a second run did not replace the copyright file")
	}
	if want := fmt.Sprintf("\nInstalled-Size: %d\n", 36041+(len(longer.copyright)+1023)/1024); !strings.Contains(string(again.control["./control"].data), want) {
		t.Errorf("after a second run the control file lacks %q:\n%s", want, again.control["./control"].data)
	}
	if n := strings.Count(string(again.control["./md5sums"].data), "copyright"); n != 1 {
		t.Errorf("after a second run md5sums names the copyright file %d times", n)
	}
}

// paragraphs reads a machine-readable copyright file as the format defines
// it: paragraphs separated by empty lines, each a list of fields, a field's
// later lines beginning with a space and " ." standing for an empty one.
func paragraphs(t *testing.T, text string) []map[string]string {
	t.Helper()
	var out []map[string]string
	for _, para := range strings.Split(strings.TrimRight(text, "\n"), "\n\n") {
		fields := map[string]string{}
		name := ""
		for _, line := range strings.Split(para, "\n") {
			switch {
			case line == "":
				t.Fatalf("an empty line inside a paragraph:\n%s", para)
			case line[0] == ' ':
				if name == "" {
					t.Fatalf("a continuation line before any field: %q", line)
				}
				if line == " ." {
					line = " "
				}
				fields[name] += "\n" + line[1:]
			default:
				var value string
				var ok bool
				if name, value, ok = strings.Cut(line, ":"); !ok || strings.ContainsAny(name, " \t") {
					t.Fatalf("neither a field nor a continuation: %q", line)
				}
				if _, dup := fields[name]; dup {
					t.Fatalf("the field %s twice in one paragraph", name)
				}
				fields[name] = strings.TrimSpace(value)
			}
		}
		out = append(out, fields)
	}
	return out
}

// The copyright file made from the repository's own LICENSE and notices
// reads as Debian's format 1.0, credits Cmdly, and carries both texts whole.
func TestTheCopyrightFileIsMachineReadable(t *testing.T) {
	license, err := os.ReadFile(filepath.Join("..", "..", "LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	notices, err := os.ReadFile(filepath.Join("..", "..", "THIRD-PARTY-NOTICES.txt"))
	if err != nil {
		t.Fatal(err)
	}
	text, err := copyrightFile(testUpstream, license, notices)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(text, []byte("\n")) || bytes.HasSuffix(text, []byte("\n\n")) || bytes.Contains(text, []byte("\r")) {
		t.Error("the file does not end with exactly one newline, or has carriage returns")
	}
	paras := paragraphs(t, string(text))
	if len(paras) != 2 {
		t.Fatalf("%d paragraphs, want the header and one Files paragraph", len(paras))
	}
	head, files := paras[0], paras[1]
	for name, want := range map[string]string{
		"Format":           "https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/",
		"Upstream-Name":    "aria.fm",
		"Upstream-Contact": "https://aria.fm/support",
		"Source":           "https://gitlab.com/cmdly/aria.fm",
	} {
		if head[name] != want {
			t.Errorf("header %s = %q, want %q", name, head[name], want)
		}
	}
	if !strings.HasPrefix(string(text), "Format: ") {
		t.Error("Format is not the file's first field")
	}
	if files["Files"] != "*" {
		t.Errorf("Files = %q, want the one paragraph for everything", files["Files"])
	}
	if files["Copyright"] != "2026 Cmdly" {
		t.Errorf("Copyright = %q, want LICENSE's holder, Cmdly", files["Copyright"])
	}
	// The short name Debian gives the MIT license as LICENSE words it, then
	// its text: LICENSE from the permission notice on.
	name, body, _ := strings.Cut(files["License"], "\n")
	_, wantBody, found := strings.Cut(string(license), "\n\nPermission is hereby granted")
	if name != "Expat" || !found || body != strings.TrimRight("Permission is hereby granted"+wantBody, "\n") {
		t.Errorf("License is %q with a text that is not LICENSE's:\n%s", name, body)
	}
	// The third-party notices, whole.
	if got := strings.TrimPrefix(files["Comment"], "\n"); got != strings.TrimRight(string(notices), "\n") {
		t.Errorf("Comment is not the notices file: %d bytes against %d", len(got), len(notices))
	}

	// LICENSE in any other shape is not something to label Expat.
	for what, bad := range map[string]string{
		"another license":   "Apache License\nVersion 2.0\n\nCopyright (c) 2026 Cmdly\n\nText.\n",
		"no copyright line": "MIT License\n\nPermission is hereby granted, free of charge.\n",
		"no text":           "MIT License\n\nCopyright (c) 2026 Cmdly\n",
	} {
		if _, err := copyrightFile(testUpstream, []byte(bad), notices); err == nil {
			t.Errorf("%s: a copyright file was made from it", what)
		}
	}
	if _, err := copyrightFile(testUpstream, license, nil); err == nil {
		t.Error("a copyright file was made with no notices")
	}
	if _, err := copyrightFile(upstream{name: "aria.fm"}, license, notices); err == nil {
		t.Error("a copyright file was made with no Source")
	}
}

func TestFinishRefusesFieldsItShouldNotSet(t *testing.T) {
	good := fixtureDeb(t)
	for _, tc := range []struct {
		name, field, want string
	}{
		{"the package's identity", "Package: other", "identity"},
		{"its version", "Version: 9.9.9", "identity"},
		{"its architecture", "architecture: arm64", "identity"},
		{"no value", "Homepage:", "Name: value"},
		{"no name", ": sound", "Name: value"},
		{"two lines", "Section: sound\nPriority: required", "Name: value"},
		{"a name with a space", "Home page: https://aria.fm", "Name: value"},
	} {
		if _, err := finish(good, options{fields: []string{tc.field}}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want one saying %q", tc.name, err, tc.want)
		}
	}
}

// The command with every flag package-native.sh gives it, and the result
// read by dpkg-deb where it is installed (CI's image).
func TestTheCommandSetsTheFieldsAndInstallsTheCopyright(t *testing.T) {
	if testing.Short() || runtime.GOOS == "windows" {
		t.Skip("builds and runs the command, on a system that builds Debian packages")
	}
	dir := t.TempDir()
	deb := filepath.Join(dir, "aria-fm_0.9.0_amd64.deb")
	license, notices := filepath.Join(dir, "LICENSE"), filepath.Join(dir, "NOTICES.txt")
	for p, body := range map[string][]byte{deb: fixtureDeb(t), license: []byte(testLicense), notices: []byte(testNotices)} {
		if err := os.WriteFile(p, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(dir, "finish-deb")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	args := []string{"-deb", deb, "-field", "Section: sound", "-field", "Homepage: https://aria.fm",
		"-license", license, "-notices", notices,
		"-upstream-name", "aria.fm", "-upstream-contact", "https://aria.fm/support", "-source", "https://gitlab.com/cmdly/aria.fm"}
	if out, err := exec.Command(bin, args...).CombinedOutput(); err != nil {
		t.Fatalf("finish-deb: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(deb)
	if err != nil {
		t.Fatal(err)
	}
	got := open(t, raw)
	control := string(got.control["./control"].data)
	for _, want := range []string{"\nSection: sound\n", "\nHomepage: https://aria.fm\n"} {
		if !strings.Contains(control, want) {
			t.Errorf("the command's control file lacks %q:\n%s", want, control)
		}
	}
	want, err := copyrightFile(testUpstream, []byte(testLicense), []byte(testNotices))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.data["./usr/share/doc/aria-fm/copyright"].data, want) {
		t.Errorf("the command installed this copyright file:\n%s", got.data["./usr/share/doc/aria-fm/copyright"].data)
	}

	// Half of what a copyright file is made from is refused, not guessed.
	if out, err := exec.Command(bin, "-deb", deb, "-license", license).CombinedOutput(); err == nil {
		t.Errorf("-license with no -notices was accepted:\n%s", out)
	}

	if _, err := exec.LookPath("dpkg-deb"); err != nil {
		t.Log("dpkg-deb is not installed; skipped")
	} else {
		for field, want := range map[string]string{"Section": "sound", "Homepage": "https://aria.fm", "Package": "aria-fm"} {
			out, err := exec.Command("dpkg-deb", "-f", deb, field).CombinedOutput()
			if err != nil || strings.TrimSpace(string(out)) != want {
				t.Errorf("dpkg-deb -f %s = %q, %v; want %q", field, out, err, want)
			}
		}
		out, err := exec.Command("dpkg-deb", "--contents", deb).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "./usr/share/doc/aria-fm/copyright") {
			t.Errorf("dpkg-deb --contents does not list the copyright file: %v\n%s", err, out)
		}
	}
}
