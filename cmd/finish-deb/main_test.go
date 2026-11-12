package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/md5"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// The fixture is a package in the shape `mygo build` writes (MyGo v0.7.3,
// cmd/mygo/deb.go: an ar archive of debian-binary, control.tar.gz with
// control and md5sums, and data.tar.gz), written here with nothing of
// main.go's, so the reader under test is checked against an independent
// writer.

const (
	mygoEntry = "[Desktop Entry]\nType=Application\nName=aria.fm\nComment=A desktop client\nExec=/opt/aria-fm/aria-fm\nIcon=aria-fm\nCategories=AudioVideo;Audio;Player;\nTerminal=false\n"
	// The entry the tarball ships: MyGo's with Exec as a command, and the
	// two keys package-native.sh appends.
	tarballEntry = "[Desktop Entry]\nType=Application\nName=aria.fm\nComment=A desktop client\nExec=aria-fm\nIcon=aria-fm\nCategories=AudioVideo;Audio;Player;\nTerminal=false\nKeywords=Music;Player;Streaming;\nStartupWMClass=aria-fm\n"
	mygoControl  = "Package: aria-fm\nVersion: 0.9.0\nArchitecture: amd64\nMaintainer: Cmdly\nInstalled-Size: 36041\nDepends: libgtk-3-0 | libgtk-3-0t64\nSection: utils\nPriority: optional\nDescription: A desktop client\n aria.fm is a desktop application.\n"
	entryPath    = "usr/share/applications/aria-fm.desktop"
)

type fixtureFile struct {
	name string // without "./"; a trailing slash for a directory
	data string
	mode int64
	link string
}

var fixtureData = []fixtureFile{
	{name: "opt/"}, {name: "opt/aria-fm/"}, {name: "usr/"}, {name: "usr/share/"}, {name: "usr/share/applications/"},
	// An odd length, so the ar member after it starts on padding.
	{name: "opt/aria-fm/aria-fm", data: "\x7fELF the executable, an odd number of bytes", mode: 0o755},
	{name: "opt/aria-fm/LICENSE", data: "MIT License\n", mode: 0o644},
	{name: "usr/bin/"},
	{name: "usr/bin/aria-fm", link: "../../opt/aria-fm/aria-fm"},
	{name: entryPath, data: mygoEntry, mode: 0o644},
	{name: "usr/share/icons/"},
	{name: "usr/share/icons/hicolor/256x256/apps/aria-fm.png", data: "\x89PNG 256", mode: 0o644},
}

func fixtureTarGz(t *testing.T, files []fixtureFile) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	tw := tar.NewWriter(gz)
	when := time.Date(2026, 11, 11, 18, 15, 0, 0, time.UTC)
	for _, f := range files {
		hdr := &tar.Header{Name: "./" + f.name, ModTime: when, Uname: "root", Gname: "root"}
		switch {
		case strings.HasSuffix(f.name, "/"):
			hdr.Typeflag, hdr.Mode = tar.TypeDir, 0o755
		case f.link != "":
			hdr.Typeflag, hdr.Linkname, hdr.Mode = tar.TypeSymlink, f.link, 0o777
		default:
			hdr.Typeflag, hdr.Mode, hdr.Size = tar.TypeReg, f.mode, int64(len(f.data))
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// fixtureDeb is the package before finish-deb.
func fixtureDeb(t *testing.T) []byte {
	t.Helper()
	var sums strings.Builder
	for _, f := range fixtureData {
		if !strings.HasSuffix(f.name, "/") && f.link == "" {
			fmt.Fprintf(&sums, "%x  %s\n", md5.Sum([]byte(f.data)), f.name)
		}
	}
	control := fixtureTarGz(t, []fixtureFile{
		{name: "control", data: mygoControl, mode: 0o644},
		{name: "md5sums", data: sums.String(), mode: 0o644},
	})
	var deb bytes.Buffer
	deb.WriteString("!<arch>\n")
	for _, m := range []struct {
		name string
		data []byte
	}{{"debian-binary", []byte("2.0\n")}, {"control.tar.gz", control}, {"data.tar.gz", fixtureTarGz(t, fixtureData)}} {
		fmt.Fprintf(&deb, "%-16s%-12d%-6d%-6d%-8s%-10d`\n", m.name, 1794420900, 0, 0, "100644", len(m.data))
		deb.Write(m.data)
		if len(m.data)%2 == 1 {
			deb.WriteByte('\n')
		}
	}
	return deb.Bytes()
}

// opened is a package read back: its members by name, and both archives.
type opened struct {
	order   []string
	members map[string]arMember
	control map[string]tarFile
	data    map[string]tarFile
	names   []string // data's entries, in order
}

func open(t *testing.T, deb []byte) opened {
	t.Helper()
	members, err := readAr(deb)
	if err != nil {
		t.Fatal(err)
	}
	o := opened{members: map[string]arMember{}, control: map[string]tarFile{}, data: map[string]tarFile{}}
	for _, m := range members {
		o.order = append(o.order, m.name)
		o.members[m.name] = m
	}
	ctl, err := readTarGz(o.members["control.tar.gz"].data)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range ctl {
		o.control[f.hdr.Name] = f
	}
	data, err := readTarGz(o.members["data.tar.gz"].data)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range data {
		o.data[f.hdr.Name] = f
		o.names = append(o.names, f.hdr.Name)
	}
	return o
}

const testPostinst = "#!/bin/sh\nset -e\nexit 0\n"

func finished(t *testing.T) (before, after opened, out []byte) {
	t.Helper()
	in := fixtureDeb(t)
	out, err := finish(in, options{
		scripts: []script{{name: "postinst", body: []byte(testPostinst)}},
		keys:    entryKeys(tarballEntry),
	})
	if err != nil {
		t.Fatal(err)
	}
	return open(t, in), open(t, out), out
}

// The package gets a maintainer script dpkg will run. MyGo's package had
// none, so nothing could clear what the Electron releases' package left
// registered (aria.fm-i24e.25).
func TestFinishAddsTheMaintainerScript(t *testing.T) {
	before, after, _ := finished(t)
	if _, had := before.control["./postinst"]; had {
		t.Fatal("the fixture already has a postinst")
	}
	got, ok := after.control["./postinst"]
	if !ok {
		t.Fatalf("no postinst in the control archive: %q", keysOf(after.control))
	}
	if string(got.data) != testPostinst {
		t.Errorf("postinst = %q", got.data)
	}
	if got.hdr.Mode != 0o755 || got.hdr.Typeflag != tar.TypeReg {
		t.Errorf("postinst has mode %o, type %q; dpkg runs an executable regular file", got.hdr.Mode, got.hdr.Typeflag)
	}
	if got.hdr.Uname != "root" || got.hdr.Uid != 0 {
		t.Errorf("postinst is owned by %q (%d)", got.hdr.Uname, got.hdr.Uid)
	}
	if string(after.control["./control"].data) != mygoControl {
		t.Errorf("the control file changed: %q", after.control["./control"].data)
	}
}

// The deb's desktop entry gets the keys the tarball's has and it lacked,
// and keeps its own Exec (aria.fm-i24e.25: a search for a keyword did not
// find the deb's launcher, and no StartupWMClass tied its window to it).
func TestFinishGivesTheDesktopEntryTheTarballsKeys(t *testing.T) {
	_, after, _ := finished(t)
	got := string(after.data["./"+entryPath].data)
	want := mygoEntry + "Keywords=Music;Player;Streaming;\nStartupWMClass=aria-fm\n"
	if got != want {
		t.Errorf("the entry is\n%s\nwant\n%s", got, want)
	}
	if hdr := after.data["./"+entryPath].hdr; hdr.Size != int64(len(want)) || hdr.Mode != 0o644 {
		t.Errorf("the entry's header: size %d, mode %o", hdr.Size, hdr.Mode)
	}

	// Again on its own output: nothing is added twice.
	_, _, out := finished(t)
	twice, err := finish(out, options{
		scripts: []script{{name: "postinst", body: []byte(testPostinst)}},
		keys:    entryKeys(tarballEntry),
	})
	if err != nil {
		t.Fatal(err)
	}
	again := open(t, twice)
	if string(again.data["./"+entryPath].data) != want {
		t.Errorf("a second run changed the entry:\n%s", again.data["./"+entryPath].data)
	}
	if n := strings.Count(strings.Join(keysOf(again.control), " "), "./postinst"); n != 1 {
		t.Errorf("a second run left %d postinst entries", n)
	}

	// An entry with a second group: the keys go into the main one.
	grouped := addEntryKeys([]byte("[Desktop Entry]\nName=x\n\n[Desktop Action Play]\nName=Play\n"), []string{"Keywords=a;", "Name=other"})
	if string(grouped) != "[Desktop Entry]\nName=x\n\nKeywords=a;\n[Desktop Action Play]\nName=Play\n" {
		t.Errorf("keys landed outside the main group, or replaced one it had:\n%s", grouped)
	}
}

// md5sums stays true: `dpkg --verify` compares the installed files against
// it, and a line left over from the entry MyGo wrote would report the
// launcher as modified on every machine.
func TestFinishKeepsMd5sumsTrue(t *testing.T) {
	before, after, _ := finished(t)
	lines := strings.Split(strings.TrimRight(string(after.control["./md5sums"].data), "\n"), "\n")
	listed := map[string]bool{}
	for _, line := range lines {
		sum, p, ok := strings.Cut(line, "  ")
		if !ok {
			t.Fatalf("md5sums line %q", line)
		}
		f, there := after.data["./"+p]
		if !there {
			t.Errorf("md5sums lists %s, which the package does not install", p)
			continue
		}
		if want := fmt.Sprintf("%x", md5.Sum(f.data)); sum != want {
			t.Errorf("md5sums has %s for %s, the file's is %s", sum, p, want)
		}
		listed[p] = true
	}
	for name, f := range after.data {
		if f.hdr.Typeflag == tar.TypeReg && !listed[strings.TrimPrefix(name, "./")] {
			t.Errorf("%s is installed and not in md5sums", name)
		}
	}
	if b, a := strings.Count(string(before.control["./md5sums"].data), "\n"), len(lines); a != b {
		t.Errorf("md5sums went from %d lines to %d with no file added", b, a)
	}
}

// Nothing else in the package changes: same members in the same order,
// every other file with its bytes, mode, type and link.
func TestFinishChangesNothingElse(t *testing.T) {
	before, after, out := finished(t)
	if !slices.Equal(after.order, []string{"debian-binary", "control.tar.gz", "data.tar.gz"}) {
		t.Fatalf("members %q", after.order)
	}
	if string(after.members["debian-binary"].data) != "2.0\n" {
		t.Errorf("debian-binary = %q", after.members["debian-binary"].data)
	}
	if !slices.Equal(before.names, after.names) {
		t.Errorf("the data archive's entries are %q, were %q", after.names, before.names)
	}
	for name, b := range before.data {
		if name == "./"+entryPath {
			continue
		}
		a := after.data[name]
		if !bytes.Equal(a.data, b.data) || a.hdr.Mode != b.hdr.Mode || a.hdr.Typeflag != b.hdr.Typeflag ||
			a.hdr.Linkname != b.hdr.Linkname || a.hdr.Uname != b.hdr.Uname || !a.hdr.ModTime.Equal(b.hdr.ModTime) {
			t.Errorf("%s changed: %+v, was %+v", name, a.hdr, b.hdr)
		}
	}
	// Each ar header still says how long its member is, and the file ends
	// where the last one does.
	members, err := readAr(out)
	if err != nil {
		t.Fatal(err)
	}
	total := len(arMagic)
	for _, m := range members {
		total += 60 + len(m.data) + len(m.data)%2
	}
	if total != len(out) {
		t.Errorf("the members add up to %d bytes, the file is %d", total, len(out))
	}
}

// A package that is not the shape MyGo writes is refused, with the reason,
// and so is anything dpkg would not run.
func TestFinishRefusesWhatItDoesNotKnow(t *testing.T) {
	good := fixtureDeb(t)
	for _, tc := range []struct {
		name string
		deb  []byte
		o    options
		want string
	}{
		{"not a package", []byte("PK\x03\x04 a zip"), options{}, "not an ar archive"},
		{"cut short", good[:len(good)/2], options{}, "does not fit"},
		{"xz members", bytes.ReplaceAll(good, []byte("control.tar.gz  "), []byte("control.tar.xz  ")), options{}, "change shape"},
		{"a script dpkg does not run", good, options{scripts: []script{{name: "postinst.sh", body: []byte(testPostinst)}}}, "not a maintainer script"},
		{"a script with no interpreter", good, options{scripts: []script{{name: "postinst", body: []byte("exit 0\n")}}}, "#!"},
	} {
		if _, err := finish(tc.deb, tc.o); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want one saying %q", tc.name, err, tc.want)
		}
	}
	// No desktop entry to give keys to.
	var bare []fixtureFile
	for _, f := range fixtureData {
		if f.name != entryPath {
			bare = append(bare, f)
		}
	}
	members, _ := readAr(good)
	members[2].data = fixtureTarGz(t, bare)
	if _, err := finish(writeAr(members), options{keys: []string{"Keywords=a;"}}); err == nil || !strings.Contains(err.Error(), "no desktop entry") {
		t.Errorf("a package with no desktop entry: err = %v", err)
	}
}

// The command, as package-native.sh runs it, on a file; and the result read
// by the system's own tools where there are any: ar and tar always on a
// build machine, dpkg-deb on a Debian one (CI's image), desktop-file-validate
// where it is installed.
func TestTheCommandFinishesAPackageOtherToolsRead(t *testing.T) {
	if testing.Short() || runtime.GOOS == "windows" {
		t.Skip("builds and runs the command, on a system that builds Debian packages")
	}
	dir := t.TempDir()
	deb := filepath.Join(dir, "aria-fm_0.9.0_amd64.deb")
	ref := filepath.Join(dir, "aria-fm.desktop")
	postinst := filepath.Join(dir, "postinst")
	for p, body := range map[string][]byte{deb: fixtureDeb(t), ref: []byte(tarballEntry), postinst: []byte(testPostinst)} {
		if err := os.WriteFile(p, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(dir, "finish-deb")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	if out, err := exec.Command(bin, "-deb", deb, "-script", postinst, "-keys-from", ref).CombinedOutput(); err != nil {
		t.Fatalf("finish-deb: %v\n%s", err, out)
	}
	if _, err := os.Stat(deb + ".part"); err == nil {
		t.Error("the .part file was left beside the package")
	}
	out, err := os.ReadFile(deb)
	if err != nil {
		t.Fatal(err)
	}
	got := open(t, out)
	if _, ok := got.control["./postinst"]; !ok {
		t.Error("the command added no postinst")
	}
	entry := got.data["./"+entryPath].data
	if !bytes.Contains(entry, []byte("\nStartupWMClass=aria-fm\n")) {
		t.Errorf("the command added no keys:\n%s", entry)
	}

	run := func(name string, args ...string) (string, bool) {
		if _, err := exec.LookPath(name); err != nil {
			t.Logf("%s is not installed; skipped", name)
			return "", false
		}
		out, err := exec.Command(name, args...).CombinedOutput()
		if err != nil {
			t.Errorf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
		}
		return string(out), true
	}
	if out, ok := run("ar", "t", deb); ok && out != "debian-binary\ncontrol.tar.gz\ndata.tar.gz\n" {
		t.Errorf("ar t lists %q", out)
	}
	for _, member := range []string{"control.tar.gz", "data.tar.gz"} {
		if _, err := exec.LookPath("ar"); err != nil {
			break
		}
		raw, err := exec.Command("ar", "p", deb, member).Output()
		if err != nil {
			t.Errorf("ar p %s: %v", member, err)
			continue
		}
		file := filepath.Join(dir, member)
		if err := os.WriteFile(file, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		if out, ok := run("tar", "-tzvf", file); ok && member == "control.tar.gz" && !strings.Contains(out, "-rwxr-xr-x") {
			t.Errorf("tar shows no executable postinst:\n%s", out)
		}
	}
	if out, ok := run("dpkg-deb", "--info", deb); ok && !strings.Contains(out, "postinst") {
		t.Errorf("dpkg-deb --info shows no postinst:\n%s", out)
	}
	run("dpkg-deb", "--contents", deb)
	entryFile := filepath.Join(dir, "aria-fm.desktop")
	if err := os.WriteFile(entryFile, entry, 0o644); err != nil {
		t.Fatal(err)
	}
	if out, ok := run("desktop-file-validate", entryFile); ok && strings.TrimSpace(out) != "" {
		t.Errorf("desktop-file-validate: %s", out)
	}
}

func keysOf(m map[string]tarFile) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// The package installs one desktop entry (aria.fm-i24e.25: the Electron
// packages' ids are not kept as extra entries). A package with two is not
// one this tool would know which to finish, and it says so.
func TestFinishRefusesAPackageWithTwoDesktopEntries(t *testing.T) {
	two := append(slices.Clone(fixtureData), fixtureFile{name: "usr/share/applications/aria-shell.desktop", data: mygoEntry, mode: 0o644})
	members, err := readAr(fixtureDeb(t))
	if err != nil {
		t.Fatal(err)
	}
	members[2].data = fixtureTarGz(t, two)
	if _, err := finish(writeAr(members), options{keys: entryKeys(tarballEntry)}); err == nil || !strings.Contains(err.Error(), "more than one desktop entry") {
		t.Errorf("a package with two desktop entries: err = %v", err)
	}
	// And the one it finishes still has one.
	_, after, _ := finished(t)
	n := 0
	for _, name := range after.names {
		if strings.HasPrefix(name, "./usr/share/applications/") && strings.HasSuffix(name, ".desktop") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the finished package installs %d desktop entries: %q", n, after.names)
	}
}
