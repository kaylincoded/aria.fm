// Package cache resolves the on-disk root for librespot's encrypted audio
// + soft-mixer volume caches and reports usage stats for the sidebar
// readout. The cache itself is owned by librespot (LRU-evicted by its
// FsSizeLimiter against the hardcoded M3.2 cap); this package only
// computes the path and walks the audio dir for the UI.
package cache

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// AudioLimitBytes is Aria's hardcoded cache cap for M3.2 — kept in sync
// with the AUDIO_CACHE_LIMIT_BYTES constant in librespot-ffi/src/playback.rs.
// M6 turns this into a user preference.
const AudioLimitBytes uint64 = 8 * 1024 * 1024 * 1024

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
