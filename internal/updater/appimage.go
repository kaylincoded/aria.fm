package updater

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// executable is os.Executable. A var ONLY so a test can stand in the path of
// the running program; nothing in the shipping binary reassigns it.
var executable = os.Executable

// RunningAppImage is the .AppImage file this process was started from, or ""
// when it wasn't started from one. It is the one answer to "is this an
// AppImage install" (aria.fm-i24e.21): which release asset applies
// (installKind, pickAsset), which file an update replaces (updateTarget),
// and, in package app, where the managed-install probe looks and what
// "Restart now" starts. With "" the install is not an AppImage for any of
// them.
func RunningAppImage() string {
	if runtime.GOOS != "linux" {
		return ""
	}
	exe, err := executable()
	if err != nil {
		// Without the executable there is nothing to hold APPDIR against.
		return ""
	}
	return AppImageOf(exe, os.Getenv)
}

// AppImageOf is RunningAppImage for a given executable and environment.
//
// The AppImage runtime sets three variables before it starts the program
// inside the image: APPIMAGE, the image file, as the resolved absolute path
// of the runtime's own executable; APPDIR, the directory it mounted the
// image on (TMPDIR/.mount_*) or extracted it to (appimage_extracted_*, with
// APPIMAGE_EXTRACT_AND_RUN); and ARGV0, the name it was called by. They are
// ordinary environment, so every descendant inherits them: aria.fm installed
// from a tarball or a package and started from a terminal, editor or
// launcher that is itself an AppImage sees that program's values, and the
// file APPIMAGE names is that program. An update renamed over it would
// destroy it.
//
// So APPIMAGE names this program's image only when the running executable is
// inside APPDIR. Inherited from another AppImage, APPDIR is that program's
// mount, which this executable is not in. Both are compared with symlinks
// resolved: the runtime builds APPDIR from TMPDIR as given, which may be
// behind a symlink, and a link inside someone else's mount that points at
// this executable does not put it there. Either one failing to resolve, an
// APPIMAGE with no APPDIR and an APPIMAGE that is not absolute (the runtime
// never sets one) all answer "". ARGV0 says how the image was called, not
// what it is, and is not consulted.
//
// The image itself is returned with symlinks resolved, so that the rename
// lands on the file and not on a link to it. One that is gone (moved while
// the app runs) is returned as named.
func AppImageOf(exe string, getenv func(string) string) string {
	image, appDir := getenv("APPIMAGE"), getenv("APPDIR")
	if exe == "" || image == "" || appDir == "" || !filepath.IsAbs(image) {
		return ""
	}
	appDir, err := filepath.EvalSymlinks(appDir)
	if err != nil {
		return ""
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return ""
	}
	rel, err := filepath.Rel(appDir, exe)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(image); err == nil {
		return resolved
	}
	return filepath.Clean(image)
}
