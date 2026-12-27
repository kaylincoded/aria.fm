// Package soloist gets and runs Soloist, the service's own headless player,
// for an account that is refused audio everywhere else (aria.fm-hlxw).
//
// It is never bundled or passed on: each computer downloads it from its
// maker, as its terms ask, and each listener brings a key of their own. It
// is a Connect device like any other once it runs, so playing on it is not
// this package's business.
//
// How to go about it (the safe unpacking, a build kept under its digest, the
// 90 days, a child that can't outlive its parent) was learned from
// Spotifast's src/soloist (MIT, Copyright (c) 2026 Carmine Paolino).
package soloist

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// downloads is where the builds are published, one unversioned name each.
const downloads = "https://soloist-builds.spotifycdn.com/"

const (
	maxArchive = 80 << 20
	maxFile    = 160 << 20

	// lifetime is how long a build runs after its build date.
	lifetime = 90 * 24 * time.Hour
	// From renewFrom on, a build is replaced daily rather than weekly.
	renewFrom = 60 * 24 * time.Hour
)

// ErrUnsupported is a computer there is no build for: an Intel Mac, or
// Windows on ARM.
var ErrUnsupported = errors.New("soloist: no build for this kind of computer")

// ErrExpired is a build past its 90 days. A download replaces it.
var ErrExpired = errors.New("soloist: this build has expired")

func archiveName(goos, goarch string) string {
	switch goos + "/" + goarch {
	case "linux/amd64":
		return "soloist_release_x86_64.tar.gz"
	case "linux/arm64":
		return "soloist_release_arm64.tar.gz"
	case "linux/arm":
		return "soloist_release_arm32.tar.gz"
	case "darwin/arm64":
		return "soloist_release_osx_arm64.tar.gz"
	case "windows/amd64":
		return "soloist_release_windows_x86_64.zip"
	}
	return ""
}

// Supported is whether there is a build for this computer.
func Supported() bool { return archiveName(runtime.GOOS, runtime.GOARCH) != "" }

// Home is where Soloist is kept: its builds, and its data (its key, its
// sign-in and its device id).
type Home struct {
	Root string
	// Client does the downloads; nil is one of our own.
	Client *http.Client

	from string // downloads, except in tests
	now  func() time.Time
}

func (h Home) clock() time.Time {
	if h.now != nil {
		return h.now()
	}
	return time.Now()
}

func (h Home) data() string { return filepath.Join(h.Root, "data") }

// Build is a downloaded build.
type Build struct {
	Version string    `json:"version"`
	Built   time.Time `json:"built"`
	Checked time.Time `json:"checked"`
	Digest  string    `json:"digest"` // of the program, and its folder's name
}

func program() string {
	if runtime.GOOS == "windows" {
		return "soloist.exe"
	}
	return "soloist"
}

func (h Home) path(b Build) string { return filepath.Join(h.Root, b.Digest, program()) }

func usable(b Build, now time.Time) bool {
	return !b.Built.After(now.Add(24*time.Hour)) && now.Before(b.Built.Add(lifetime))
}

// Current is the build in use, and whether there is one that still runs.
func (h Home) Current() (Build, bool) {
	raw, err := os.ReadFile(filepath.Join(h.Root, "current.json"))
	if err != nil {
		return Build{}, false
	}
	var b Build
	if json.Unmarshal(raw, &b) != nil || len(b.Digest) != sha256.Size*2 || !usable(b, h.clock()) {
		return Build{}, false
	}
	if got, err := digest(h.path(b)); err != nil || got != b.Digest {
		return Build{}, false
	}
	return b, true
}

// Due is whether to look for a newer build than b.
func (h Home) Due(b Build) bool {
	now, every := h.clock(), 7*24*time.Hour
	if now.Sub(b.Built) >= renewFrom {
		every = 24 * time.Hour
	}
	return now.Sub(b.Checked) >= every
}

// Download gets the newest build, checks that it runs here and makes it the
// current one. progress, if not nil, hears how far it is; total is 0 when
// unknown.
func (h Home) Download(ctx context.Context, progress func(done, total int64)) (Build, error) {
	name := archiveName(runtime.GOOS, runtime.GOARCH)
	if name == "" {
		return Build{}, ErrUnsupported
	}
	if err := os.MkdirAll(h.Root, 0o700); err != nil {
		return Build{}, fmt.Errorf("soloist: %w", err)
	}
	archive, err := h.fetch(ctx, name, progress)
	if err != nil {
		return Build{}, err
	}
	stage, err := os.MkdirTemp(h.Root, "staging-")
	if err != nil {
		return Build{}, fmt.Errorf("soloist: %w", err)
	}
	defer func() { _ = os.RemoveAll(stage) }()
	if err := unpack(archive, strings.HasSuffix(name, ".zip"), stage, program()); err != nil {
		return Build{}, err
	}

	exe := filepath.Join(stage, program())
	b, err := h.identify(ctx, exe)
	if err != nil {
		return Build{}, err
	}
	if b.Digest, err = digest(exe); err != nil {
		return Build{}, fmt.Errorf("soloist: %w", err)
	}
	if got, err := digest(h.path(b)); err != nil || got != b.Digest {
		// Not here yet, or damaged since.
		if err := os.RemoveAll(filepath.Join(h.Root, b.Digest)); err != nil {
			return Build{}, fmt.Errorf("soloist: %w", err)
		}
		if err := os.Rename(stage, filepath.Join(h.Root, b.Digest)); err != nil {
			return Build{}, fmt.Errorf("soloist: %w", err)
		}
	}
	return b, h.use(b)
}

// use makes b the current build. The file is swapped in whole.
func (h Home) use(b Build) error {
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	tmp := filepath.Join(h.Root, "current.json.new")
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("soloist: %w", err)
	}
	if err := os.Rename(tmp, filepath.Join(h.Root, "current.json")); err != nil {
		return fmt.Errorf("soloist: %w", err)
	}
	return nil
}

func (h Home) fetch(ctx context.Context, name string, progress func(done, total int64)) ([]byte, error) {
	from := h.from
	if from == "" {
		from = downloads
	}
	base, err := url.Parse(from)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 5 * time.Minute}
	if h.Client != nil {
		client = *h.Client
	}
	// The publisher signs nothing, so who sent it is all there is to go by.
	client.CheckRedirect = func(r *http.Request, _ []*http.Request) error {
		if r.URL.Scheme != base.Scheme || r.URL.Host != base.Host {
			return errors.New("the download was sent to another server")
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, from+name, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("soloist: download: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("soloist: download: %s", res.Status)
	}
	total := max(res.ContentLength, 0)
	var buf bytes.Buffer
	for {
		n, err := io.CopyN(&buf, res.Body, 256<<10)
		if n > 0 && progress != nil {
			progress(int64(buf.Len()), total)
		}
		if buf.Len() > maxArchive {
			return nil, errors.New("soloist: the download is too large")
		}
		if errors.Is(err, io.EOF) {
			return buf.Bytes(), nil
		}
		if err != nil {
			return nil, fmt.Errorf("soloist: download: %w", err)
		}
	}
}

// unpack writes the program and the papers that come with it to dir, and
// refuses an archive with anything but plain files at plain paths.
func unpack(archive []byte, zipped bool, dir, exe string) error {
	found := false
	save := func(name string, mode os.FileMode, r io.Reader) error {
		clean := path.Clean(name)
		if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") || strings.ContainsAny(name, `\:`) {
			return fmt.Errorf("soloist: unsafe path in the archive: %q", name)
		}
		if mode.IsDir() {
			return nil
		}
		if !mode.IsRegular() {
			return fmt.Errorf("soloist: %q in the archive is not a plain file", name)
		}
		base, perm := path.Base(clean), os.FileMode(0o600)
		switch base {
		case exe:
			found, perm = true, 0o700
		case "THIRD_PARTY_LICENSES.txt", "CHANGELOG.md":
		default:
			return nil
		}
		f, err := os.OpenFile(filepath.Join(dir, base), os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
		if err != nil {
			return fmt.Errorf("soloist: %w", err)
		}
		n, err := io.Copy(f, io.LimitReader(r, maxFile+1))
		if err = errors.Join(err, f.Close()); err != nil {
			return fmt.Errorf("soloist: %w", err)
		}
		if n > maxFile {
			return fmt.Errorf("soloist: %q in the archive is too large", name)
		}
		return nil
	}

	if zipped {
		z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return fmt.Errorf("soloist: archive: %w", err)
		}
		for _, f := range z.File {
			r, err := f.Open()
			if err != nil {
				return fmt.Errorf("soloist: archive: %w", err)
			}
			err = save(f.Name, f.Mode(), r)
			_ = r.Close()
			if err != nil {
				return err
			}
		}
	} else {
		gz, err := gzip.NewReader(bytes.NewReader(archive))
		if err != nil {
			return fmt.Errorf("soloist: archive: %w", err)
		}
		for t := tar.NewReader(gz); ; {
			hdr, err := t.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return fmt.Errorf("soloist: archive: %w", err)
			}
			mode := hdr.FileInfo().Mode()
			if hdr.Typeflag == tar.TypeLink {
				mode |= os.ModeIrregular // a hard link reads as a plain file
			}
			if err := save(hdr.Name, mode, t); err != nil {
				return err
			}
		}
	}
	if !found {
		return errors.New("soloist: the program is missing from the archive")
	}
	return nil
}

// identify runs exe for its version and build date.
func (h Home) identify(ctx context.Context, exe string) (Build, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--version")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return Build{}, fmt.Errorf("soloist: the downloaded program does not run here: %w", err)
	}
	b, err := parseVersion(string(out))
	if err != nil {
		return Build{}, err
	}
	b.Checked = h.clock()
	if !usable(b, b.Checked) {
		return Build{}, ErrExpired
	}
	return b, nil
}

// parseVersion reads "soloist 2.1.1.16 build 1798221707 (20261225) …".
func parseVersion(s string) (Build, error) {
	w := strings.Fields(s)
	if len(w) < 4 || w[0] != "soloist" || w[2] != "build" {
		return Build{}, fmt.Errorf("soloist: unexpected version %.80q", s)
	}
	built, err := strconv.ParseInt(w[3], 10, 64)
	if err != nil {
		return Build{}, fmt.Errorf("soloist: unexpected version %.80q", s)
	}
	return Build{Version: w[1], Built: time.Unix(built, 0)}, nil
}

func digest(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
