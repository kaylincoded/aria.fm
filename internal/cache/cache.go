// Package cache resolves the on-disk root for librespot's encrypted audio
// + soft-mixer volume caches and reports usage stats for the sidebar
// readout. The cache itself is owned by librespot (LRU-evicted by its
// FsSizeLimiter at the cap configured via settings.CacheSettings); this
// package only computes the path and walks the audio dir for the UI.
package cache

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// dirName is the subdir under os.UserCacheDir() that holds Aria's caches.
const dirName = "aria.fm"

// Resolve returns the absolute cache root (e.g. ~/.cache/aria.fm) and
// ensures the audio/ and volume/ subdirs exist. The returned path is the
// value to hand to librespot.StartWithToken.
//
// Empty string + nil error means caching is unavailable on this platform
// (UserCacheDir failed); the caller should pass "" to StartWithToken to
// run uncached.
func Resolve() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", nil
	}
	root := filepath.Join(base, dirName)
	for _, sub := range []string{"audio", "volume"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0o755); err != nil {
			return "", err
		}
	}
	return root, nil
}

// AudioDir returns the audio subdir under root. Splits the convention out
// so callers don't hardcode the layout — must match the path librespot-ffi
// builds inside run_playback.
func AudioDir(root string) string {
	if root == "" {
		return ""
	}
	return filepath.Join(root, "audio")
}

// ImagesDir returns the cover-art cache subdir under root, the one
// internal/imgproxy writes. Split out for the same reason as AudioDir: the
// layout lives here, not in every caller (aria.fm-5eld).
func ImagesDir(root string) string {
	if root == "" {
		return ""
	}
	return filepath.Join(root, "images")
}

// MetadataFiles returns the SQLite metadata cache and its sidecars. The -wal
// can be a substantial fraction of the total and the -shm is small but real;
// reporting only the .db would understate what is on disk, which is the
// failure this whole ticket is about.
func MetadataFiles(root string) []string {
	if root == "" {
		return nil
	}
	db := filepath.Join(root, "metadata.db")
	return []string{db, db + "-wal", db + "-shm"}
}

// FileUsage sums the sizes of the named files, skipping any that do not
// exist. Unlike Usage it takes paths rather than a directory, because the
// metadata cache is a handful of files inside a directory full of other
// things.
func FileUsage(paths ...string) (bytes uint64, count int) {
	for _, p := range paths {
		if p == "" {
			continue
		}
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			continue
		}
		bytes += uint64(info.Size())
		count++
	}
	return bytes, count
}

// Usage walks the audio cache directory, summing file sizes and counting
// entries. Cheap enough to call from a Wails method on demand: at the 8
// GiB cap, even ~3.5 MB tracks produce ~2300 entries, and a syscall.Stat
// per entry dominates at sub-millisecond per file.
//
// Returns (0, 0, nil) when dir doesn't exist yet — the cache hasn't been
// populated.
func Usage(audioDir string) (bytes uint64, count int, err error) {
	if audioDir == "" {
		return 0, 0, nil
	}
	err = filepath.WalkDir(audioDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, fs.ErrNotExist) {
				return fs.SkipDir
			}
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		bytes += uint64(info.Size())
		count++
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return 0, 0, nil
	}
	return bytes, count, err
}
