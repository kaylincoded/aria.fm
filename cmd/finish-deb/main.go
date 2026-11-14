// finish-deb finishes the Debian package `mygo build` writes
// (scripts/package-native.sh runs it on the way to dist/).
//
// MyGo builds the .deb itself, from mygo.json, and has no setting for four
// things this package needs (aria.fm-i24e.25, aria.fm-i24e.33):
//
//   - maintainer scripts: packaging/deb/postinst clears what the Electron
//     releases' package left registered;
//   - keys in the desktop entry beyond the ones MyGo writes: the entry the
//     tarball ships has Keywords and StartupWMClass, and the deb's, written
//     separately inside MyGo, had neither;
//   - control fields: MyGo writes "Section: utils" for every app and no
//     Homepage;
//   - a copyright file, /usr/share/doc/<package>/copyright, which Debian
//     policy asks of every package: made here, in the machine-readable
//     format, from the repository's LICENSE and the third-party notices.
//
// It rewrites the package in place and changes nothing else in it: every
// other member, header and byte of the two archives is carried over, and
// md5sums and Installed-Size are kept true for what changed.
//
//	finish-deb -deb aria-fm_0.9.0_amd64.deb \
//	    -script packaging/deb/postinst \
//	    -keys-from dist/native/linux-amd64/aria-fm.desktop \
//	    -field 'Section: sound' -field 'Homepage: https://aria.fm' \
//	    -license LICENSE -notices THIRD-PARTY-NOTICES.txt \
//	    -upstream-name aria.fm -source https://gitlab.com/cmdly/aria.fm
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/md5"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func main() {
	var o options
	var scripts, fields list
	var up upstream
	deb := flag.String("deb", "", "the package to finish, rewritten in place")
	keysFrom := flag.String("keys-from", "", "a desktop entry: every key of it the package's entry lacks is added")
	flag.Var(&scripts, "script", "a maintainer script to add, named preinst, postinst, prerm or postrm (repeatable)")
	flag.Var(&fields, "field", "a control field to set, \"Name: value\" (repeatable)")
	license := flag.String("license", "", "the program's LICENSE (MIT): with -notices, the package gets a copyright file made from the two")
	notices := flag.String("notices", "", "the third-party notices file, carried whole in the copyright file")
	flag.StringVar(&up.name, "upstream-name", "", "the copyright file's Upstream-Name")
	flag.StringVar(&up.contact, "upstream-contact", "", "the copyright file's Upstream-Contact (optional)")
	flag.StringVar(&up.source, "source", "", "the copyright file's Source: where the program's source is")
	flag.Parse()
	if *deb == "" || flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	o.fields = fields
	if (*license == "") != (*notices == "") {
		fatal(errors.New("a copyright file is made from -license and -notices together; only one was given"))
	}
	if *license != "" {
		lic, err := os.ReadFile(*license)
		if err != nil {
			fatal(err)
		}
		not, err := os.ReadFile(*notices)
		if err != nil {
			fatal(err)
		}
		if o.copyright, err = copyrightFile(up, lic, not); err != nil {
			fatal(fmt.Errorf("%s: %w", *license, err))
		}
	}
	for _, p := range scripts {
		body, err := os.ReadFile(p)
		if err != nil {
			fatal(err)
		}
		o.scripts = append(o.scripts, script{name: filepath.Base(p), body: body})
	}
	if *keysFrom != "" {
		ref, err := os.ReadFile(*keysFrom)
		if err != nil {
			fatal(err)
		}
		o.keys = entryKeys(string(ref))
	}
	in, err := os.ReadFile(*deb)
	if err != nil {
		fatal(err)
	}
	out, err := finish(in, o)
	if err != nil {
		fatal(fmt.Errorf("%s: %w", *deb, err))
	}
	// Beside the package and renamed over it, so a failure leaves the
	// package MyGo wrote, never half of this one.
	tmp := *deb + ".part"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		fatal(err)
	}
	if err := os.Rename(tmp, *deb); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "finish-deb:", err)
	os.Exit(1)
}

// list is a flag that may be given more than once.
type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(v string) error { *l = append(*l, v); return nil }

type script struct {
	name string
	body []byte
}

// options is what finish adds to a package.
type options struct {
	scripts []script
	// keys are desktop-entry lines, "Key=value", added to the package's
	// entry where it has no such key.
	keys []string
	// fields are control fields, "Name: value", set in the control file:
	// replaced where the package has the field, added where it doesn't.
	fields []string
	// copyright, when not empty, is installed as the package's copyright
	// file, /usr/share/doc/<package>/copyright.
	copyright []byte
}

// maintainerScripts are the names dpkg runs.
var maintainerScripts = []string{"preinst", "postinst", "prerm", "postrm"}

const (
	controlMember = "control.tar.gz"
	dataMember    = "data.tar.gz"
	// applications is where the package installs desktop entries, as the
	// archive names it.
	applications = "./usr/share/applications/"
)

// finish returns deb with o applied. It refuses a package that is not in
// the shape MyGo writes (gzip members, one desktop entry) rather than guess
// at another.
func finish(deb []byte, o options) ([]byte, error) {
	members, err := readAr(deb)
	if err != nil {
		return nil, err
	}
	ctl, data := -1, -1
	for i, m := range members {
		switch m.name {
		case controlMember:
			ctl = i
		case dataMember:
			data = i
		}
	}
	if ctl < 0 || data < 0 {
		return nil, fmt.Errorf("no %s and %s in it; did the package MyGo writes change shape?", controlMember, dataMember)
	}
	control, err := readTarGz(members[ctl].data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", controlMember, err)
	}
	files, err := readTarGz(members[data].data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dataMember, err)
	}

	// The one desktop entry the package installs.
	entry := -1
	for i, f := range files {
		if rest, ok := strings.CutPrefix(f.hdr.Name, applications); ok && f.hdr.Typeflag == tar.TypeReg && !strings.Contains(rest, "/") && strings.HasSuffix(rest, ".desktop") {
			if entry >= 0 {
				return nil, fmt.Errorf("more than one desktop entry (%s, %s)", files[entry].hdr.Name, f.hdr.Name)
			}
			entry = i
		}
	}
	if entry < 0 {
		return nil, fmt.Errorf("no desktop entry under %s", applications)
	}
	sums := map[string][]byte{}
	if len(o.keys) > 0 {
		files[entry].setData(addEntryKeys(files[entry].data, o.keys))
		sums[files[entry].hdr.Name] = files[entry].data
	}

	for _, s := range o.scripts {
		if !slices.Contains(maintainerScripts, s.name) {
			return nil, fmt.Errorf("%s is not a maintainer script (%s)", s.name, strings.Join(maintainerScripts, ", "))
		}
		if !bytes.HasPrefix(s.body, []byte("#!")) {
			return nil, fmt.Errorf("%s does not start with #!, so dpkg could not run it", s.name)
		}
		// dpkg wants them executable; root-owned like the rest.
		f := tarFile{hdr: &tar.Header{Typeflag: tar.TypeReg, Name: "./" + s.name, Mode: 0o755, Uname: "root", Gname: "root"}}
		if i := slices.IndexFunc(control, func(c tarFile) bool { return c.hdr.Name == f.hdr.Name }); i >= 0 {
			f.hdr.ModTime = control[i].hdr.ModTime
			f.setData(s.body)
			control[i] = f
			continue
		}
		if len(control) > 0 {
			f.hdr.ModTime = control[0].hdr.ModTime
		}
		f.setData(s.body)
		control = append(control, f)
	}
	if len(o.fields) > 0 || len(o.copyright) > 0 {
		i := slices.IndexFunc(control, func(c tarFile) bool { return c.hdr.Name == "./control" })
		if i < 0 {
			return nil, errors.New("no control file in the control archive")
		}
		text, err := setFields(control[i].data, o.fields)
		if err != nil {
			return nil, err
		}
		if len(o.copyright) > 0 {
			var name string
			if files, text, name, err = installCopyright(files, text, o.copyright); err != nil {
				return nil, err
			}
			sums[name] = o.copyright
		}
		control[i].setData(text)
	}
	if len(sums) > 0 {
		i := slices.IndexFunc(control, func(c tarFile) bool { return c.hdr.Name == "./md5sums" })
		if i < 0 {
			return nil, errors.New("no md5sums in the control archive")
		}
		control[i].setData(updateSums(control[i].data, sums))
	}

	if members[ctl].data, err = writeTarGz(control); err != nil {
		return nil, err
	}
	if members[data].data, err = writeTarGz(files); err != nil {
		return nil, err
	}
	return writeAr(members), nil
}

// installCopyright puts text in files as the copyright file of the package
// control describes, /usr/share/doc/<package>/copyright, with the
// directories above it where the package has none, and adds its size to
// the control file's Installed-Size. A copyright file already there (this
// tool's, from an earlier run) is replaced. It returns both, and the file's
// name in the archive.
func installCopyright(files []tarFile, control, text []byte) ([]tarFile, []byte, string, error) {
	pkg := fieldValue(control, "Package")
	if pkg == "" || strings.ContainsAny(pkg, "/ \t") {
		return nil, nil, "", fmt.Errorf("the control file names no package to file the copyright under (Package: %q)", pkg)
	}
	if len(files) == 0 {
		return nil, nil, "", errors.New("the package installs nothing")
	}
	// Dated and owned as the rest of the package.
	when := files[0].hdr.ModTime
	name := "./usr/share/doc/" + pkg + "/copyright"
	kib := func(n int) int { return (n + 1023) / 1024 }
	grew := kib(len(text))
	if i := slices.IndexFunc(files, func(f tarFile) bool { return f.hdr.Name == name }); i >= 0 {
		if files[i].hdr.Typeflag != tar.TypeReg {
			return nil, nil, "", fmt.Errorf("%s is in the package and is not a file", name)
		}
		grew -= kib(len(files[i].data))
		files[i].setData(text)
	} else {
		dir := "./"
		for _, part := range []string{"usr", "share", "doc", pkg} {
			dir += part + "/"
			if !slices.ContainsFunc(files, func(f tarFile) bool { return f.hdr.Name == dir }) {
				files = append(files, tarFile{hdr: &tar.Header{Typeflag: tar.TypeDir, Name: dir, Mode: 0o755, Uname: "root", Gname: "root", ModTime: when}})
			}
		}
		f := tarFile{hdr: &tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: 0o644, Uname: "root", Gname: "root", ModTime: when}}
		f.setData(text)
		files = append(files, f)
	}
	// Installed-Size is an estimate in KiB; it follows what was added.
	if was := fieldValue(control, "Installed-Size"); was != "" && grew != 0 {
		n, err := strconv.Atoi(was)
		if err != nil {
			return nil, nil, "", fmt.Errorf("Installed-Size: %q is not a number", was)
		}
		lines := strings.Split(strings.TrimRight(string(control), "\n"), "\n")
		control = []byte(strings.Join(setField(lines, "Installed-Size", "Installed-Size: "+strconv.Itoa(n+grew)), "\n") + "\n")
	}
	return files, control, name, nil
}

// entryKeys returns the "Key=value" lines of a desktop entry's main group.
func entryKeys(entry string) []string {
	var keys []string
	in := false
	for _, line := range strings.Split(entry, "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case strings.HasPrefix(line, "["):
			in = line == "[Desktop Entry]"
		case in && !strings.HasPrefix(line, "#") && strings.Contains(line, "="):
			keys = append(keys, line)
		}
	}
	return keys
}

// addEntryKeys appends to the main group of entry each of keys whose key
// the group does not have. A key it has keeps its value: the package's
// Exec is its own path, whatever the reference entry runs.
func addEntryKeys(entry []byte, keys []string) []byte {
	have := map[string]bool{}
	for _, line := range entryKeys(string(entry)) {
		k, _, _ := strings.Cut(line, "=")
		have[strings.TrimSpace(k)] = true
	}
	lines := strings.Split(strings.TrimRight(string(entry), "\n"), "\n")
	// The main group ends at the next group, or the end of the file.
	end := len(lines)
	seen := false
	for i, line := range lines {
		if strings.HasPrefix(line, "[") {
			if seen {
				end = i
				break
			}
			seen = line == "[Desktop Entry]"
		}
	}
	var add []string
	for _, line := range keys {
		k, _, _ := strings.Cut(line, "=")
		if k = strings.TrimSpace(k); !have[k] {
			have[k] = true
			add = append(add, line)
		}
	}
	lines = slices.Insert(lines, end, add...)
	return []byte(strings.Join(lines, "\n") + "\n")
}

// updateSums returns md5sums with the line of each changed file replaced,
// or added: "<md5>  <path>", the path as installed, without "./".
func updateSums(md5sums []byte, changed map[string][]byte) []byte {
	var out []string
	done := map[string]bool{}
	for _, line := range strings.Split(strings.TrimRight(string(md5sums), "\n"), "\n") {
		_, p, ok := strings.Cut(line, "  ")
		if b, hit := changed["./"+p]; ok && hit {
			line = fmt.Sprintf("%x  %s", md5.Sum(b), p)
			done["./"+p] = true
		}
		out = append(out, line)
	}
	names := make([]string, 0, len(changed))
	for name := range changed {
		if !done[name] {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		out = append(out, fmt.Sprintf("%x  %s", md5.Sum(changed[name]), strings.TrimPrefix(name, "./")))
	}
	return []byte(strings.Join(out, "\n") + "\n")
}

// arMember is one file of an ar archive, which a .deb is: its 60-byte
// header as read, and its data.
type arMember struct {
	name string
	hdr  [60]byte
	data []byte
}

const arMagic = "!<arch>\n"

func readAr(b []byte) ([]arMember, error) {
	if !bytes.HasPrefix(b, []byte(arMagic)) {
		return nil, errors.New("not an ar archive, so not a .deb")
	}
	b = b[len(arMagic):]
	var out []arMember
	for len(b) > 0 {
		if len(b) < 60 || string(b[58:60]) != "`\n" {
			return nil, errors.New("a damaged ar member header")
		}
		var m arMember
		copy(m.hdr[:], b[:60])
		m.name = strings.TrimSuffix(strings.TrimRight(string(b[:16]), " "), "/")
		size, err := strconv.Atoi(strings.TrimSpace(string(b[48:58])))
		if err != nil || size < 0 || 60+size > len(b) {
			return nil, fmt.Errorf("ar member %s: a size that does not fit the file", m.name)
		}
		m.data = b[60 : 60+size]
		out = append(out, m)
		b = b[60+size:]
		// Members are padded to an even length.
		if size%2 == 1 && len(b) > 0 {
			b = b[1:]
		}
	}
	return out, nil
}

func writeAr(members []arMember) []byte {
	var out bytes.Buffer
	out.WriteString(arMagic)
	for _, m := range members {
		hdr := m.hdr
		copy(hdr[48:58], fmt.Sprintf("%-10d", len(m.data)))
		out.Write(hdr[:])
		out.Write(m.data)
		if len(m.data)%2 == 1 {
			out.WriteByte('\n')
		}
	}
	return out.Bytes()
}

// tarFile is one entry of a tar archive with its data.
type tarFile struct {
	hdr  *tar.Header
	data []byte
}

func (f *tarFile) setData(b []byte) {
	f.data = b
	f.hdr.Size = int64(len(b))
}

func readTarGz(b []byte) ([]tarFile, error) {
	gz, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	var out []tarFile
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return nil, err
		}
		out = append(out, tarFile{hdr: hdr, data: data})
	}
}

func writeTarGz(files []tarFile) ([]byte, error) {
	var buf bytes.Buffer
	gz, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	tw := tar.NewWriter(gz)
	for _, f := range files {
		if err := tw.WriteHeader(f.hdr); err != nil {
			return nil, fmt.Errorf("%s: %w", f.hdr.Name, err)
		}
		if _, err := tw.Write(f.data); err != nil {
			return nil, fmt.Errorf("%s: %w", f.hdr.Name, err)
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
