package main

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// What MyGo's control file and package lack beyond a script and two keys
// (aria.fm-i24e.33): the section the player belongs in, a Homepage, and the
// copyright file Debian policy asks every package for.

// identityFields say which package a file is. Changing one here would make
// the file's name, and the index a repository builds from it, a lie.
var identityFields = []string{"Package", "Version", "Architecture"}

var fieldLine = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*: \S.*$`)

// isField reports whether line is the first line of the control field name.
// Names compare without regard to case, as dpkg reads them.
func isField(line, name string) bool {
	got, _, ok := strings.Cut(line, ":")
	return ok && strings.EqualFold(got, name)
}

// setFields returns the control file with each of fields, "Name: value",
// set. A field the file has keeps its place and loses its old value, every
// line of it; a new one goes before Description, which by convention stays
// last, or at the end when there is none.
func setFields(control []byte, fields []string) ([]byte, error) {
	lines := strings.Split(strings.TrimRight(string(control), "\n"), "\n")
	for _, f := range fields {
		if !fieldLine.MatchString(f) || strings.Contains(f, "\n") {
			return nil, fmt.Errorf("control field %q: want one line, \"Name: value\"", f)
		}
		name, _, _ := strings.Cut(f, ":")
		if slices.ContainsFunc(identityFields, func(id string) bool { return strings.EqualFold(id, name) }) {
			return nil, fmt.Errorf("control field %q: %s is the package's identity, which is MyGo's to write", f, name)
		}
		lines = setField(lines, name, f)
	}
	return []byte(strings.Join(lines, "\n") + "\n"), nil
}

func setField(lines []string, name, line string) []string {
	continued := func(l string) bool { return strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t") }
	if i := slices.IndexFunc(lines, func(l string) bool { return isField(l, name) }); i >= 0 {
		end := i + 1
		for end < len(lines) && continued(lines[end]) {
			end++
		}
		return slices.Replace(lines, i, end, line)
	}
	at := slices.IndexFunc(lines, func(l string) bool { return isField(l, "Description") })
	if at < 0 {
		at = len(lines)
	}
	return slices.Insert(lines, at, line)
}

// fieldValue is the first line of a control field's value, "" without one.
func fieldValue(control []byte, name string) string {
	for _, l := range strings.Split(string(control), "\n") {
		if isField(l, name) {
			_, v, _ := strings.Cut(l, ":")
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// upstream is who and where the packaged program comes from, for the
// copyright file's header.
type upstream struct {
	name    string // Upstream-Name
	contact string // Upstream-Contact; optional
	source  string // Source: where the program's source is
}

const (
	copyrightFormat = "https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/"
	// What a LICENSE file holding the MIT license starts with, and the short
	// name Debian's format gives that license.
	mitTitle     = "MIT License"
	mitShortName = "Expat"
	holderPrefix = "Copyright (c) "
)

// copyrightFile is the package's copyright file in Debian's machine-readable
// format: one Files paragraph for the whole package, with the holder and
// the text of license (the repository's LICENSE), and notices (the
// third-party notices: what the executable links and embeds, each with its
// own terms) as that paragraph's comment, whole.
//
// One paragraph, because what the package installs is one executable built
// from all of it; the notices say which part is whose. The license must be
// the MIT text under its usual title with one "Copyright (c)" line: any
// other shape is refused rather than labeled Expat on trust.
func copyrightFile(u upstream, license, notices []byte) ([]byte, error) {
	if u.name == "" || u.source == "" {
		return nil, errors.New("a copyright file needs the upstream name and where the source is")
	}
	if strings.TrimSpace(string(notices)) == "" {
		return nil, errors.New("the third-party notices are empty")
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(license), "\r\n", "\n")), "\n")
	if strings.TrimSpace(lines[0]) != mitTitle {
		return nil, fmt.Errorf("the license begins %q, not %q: no short name is known for it", lines[0], mitTitle)
	}
	at := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, holderPrefix) })
	if at < 0 {
		return nil, fmt.Errorf("the license has no %q line to take the holder from", strings.TrimSpace(holderPrefix))
	}
	holder := strings.TrimSpace(strings.TrimPrefix(lines[at], holderPrefix))
	text := strings.TrimSpace(strings.Join(lines[at+1:], "\n"))
	if holder == "" || text == "" {
		return nil, errors.New("the license names no holder, or has no text after its copyright line")
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Format: %s\nUpstream-Name: %s\n", copyrightFormat, u.name)
	if u.contact != "" {
		fmt.Fprintf(&b, "Upstream-Contact: %s\n", u.contact)
	}
	fmt.Fprintf(&b, "Source: %s\n\nFiles: *\nCopyright: %s\nLicense: %s\n", u.source, holder, mitShortName)
	b.WriteString(continuation(text))
	b.WriteString("Comment:\n")
	b.WriteString(continuation(strings.ReplaceAll(string(notices), "\r\n", "\n")))
	return []byte(b.String()), nil
}

// continuation is text as the later lines of a field: each line after one
// space, an empty line as " ." (an empty line would end the paragraph).
func continuation(text string) string {
	var b strings.Builder
	for _, l := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if strings.TrimSpace(l) == "" {
			l = "."
		}
		b.WriteString(" " + l + "\n")
	}
	return b.String()
}
