// Package cache resolves the on-disk cache root and its layout, and reports
// usage stats for the sidebar readout. The audio cache itself is owned and
// LRU-evicted by librespot at the cap in settings.CacheSettings.
package cache

import (
	"aria.fm/internal/profile"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// dirName is the subdir under os.UserCacheDir() that holds the app's caches,
// one per profile (aria.fm-lvd1).
func dirName() string { return profile.ID() }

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
	root := filepath.Join(base, dirName())
	for _, sub := range []string{"audio", "volume"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0o755); err != nil {
			return "", err
		}
	}
	return root, nil
}

// AudioDir returns the audio subdir under root. Must match the path
// librespot-ffi builds inside run_playback.
func AudioDir(root string) string {
	if root == "" {
		return ""
	}
	return filepath.Join(root, "audio")
}

// ImagesDir returns the cover-art cache subdir under root, the one
// internal/imgproxy writes (aria.fm-5eld).
// EngineDBFiles are the engine's database in root and the files SQLite
// keeps beside it: song metadata, all of it fetchable again (aria.fm-9abh).
// Nil for an empty root.
func EngineDBFiles(root string) []string {
	if root == "" {
		return nil
	}
	db := filepath.Join(root, "engine.db")
	return []string{db, db + "-wal", db + "-shm"}
}

func ImagesDir(root string) string {
	if root == "" {
		return ""
	}
	return filepath.Join(root, "images")
}

// MetadataFiles returns the SQLite metadata cache and its -wal/-shm
// sidecars, which count toward what is on disk (aria.fm-5eld).
func MetadataFiles(root string) []string {
	if root == "" {
		return nil
	}
	db := filepath.Join(root, "metadata.db")
	return []string{db, db + "-wal", db + "-shm"}
}

// FileUsage sums the sizes of the named files, skipping any that do not
// exist.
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

// Usage walks a cache directory, summing file sizes and counting entries.
// Cheap enough to call on demand (~2300 entries at the 8 GiB audio cap).
// Returns (0, 0, nil) when the dir doesn't exist yet.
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
