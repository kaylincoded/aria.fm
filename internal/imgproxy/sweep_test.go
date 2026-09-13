package imgproxy

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// aria.fm-92k. The image cache grew to 634 MB in two months with nothing to
// trim it. These tests are about the trimming being correct — deleting the
// right files, stopping at the right point, and doing nothing when there is
// nothing to do.

func at(mins int) time.Time {
	return time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC).Add(time.Duration(mins) * time.Minute)
}

func TestPlanSweepDoesNothingUnderTheCap(t *testing.T) {
	entries := []entry{
		{path: "a", size: 100, mod: at(0)},
		{path: "b", size: 100, mod: at(1)},
	}
	doomed, before, after := planSweep(entries, 1000)
	if doomed != nil {
		t.Fatalf("planned %d deletion(s) under the cap", len(doomed))
	}
	if before != 200 || after != 200 {
		t.Fatalf("before/after = %d/%d, want 200/200", before, after)
	}
}

// Exactly at the cap is under it: a cache sitting perfectly still must not
// shed a file on every sweep. Pins the behaviour, not the early-return line —
// planSweep's loop guard reaches the same answer on its own, so the early out
// can be mutated without failing anything. See the note on it.
func TestPlanSweepLeavesACacheExactlyAtTheCap(t *testing.T) {
	entries := []entry{{path: "a", size: 500, mod: at(0)}, {path: "b", size: 500, mod: at(1)}}
	if doomed, _, _ := planSweep(entries, 1000); doomed != nil {
		t.Fatalf("planned %d deletion(s) at exactly the cap", len(doomed))
	}
}

// Oldest first, and it stops as soon as the total fits — deleting more than
// needed throws away hits for nothing.
func TestPlanSweepEvictsOldestFirstAndStops(t *testing.T) {
	entries := []entry{
		{path: "newest", size: 400, mod: at(30)},
		{path: "oldest", size: 400, mod: at(0)},
		{path: "middle", size: 400, mod: at(10)},
	}
	doomed, before, after := planSweep(entries, 800)
	if before != 1200 {
		t.Fatalf("before = %d, want 1200", before)
	}
	if len(doomed) != 1 {
		t.Fatalf("deleted %d file(s), want exactly 1", len(doomed))
	}
	if doomed[0].path != "oldest" {
		t.Fatalf("deleted %q, want the oldest", doomed[0].path)
	}
	if after != 800 {
		t.Fatalf("after = %d, want 800", after)
	}
}

func TestPlanSweepEvictsAsManyAsNeeded(t *testing.T) {
	entries := []entry{
		{path: "a", size: 400, mod: at(0)},
		{path: "b", size: 400, mod: at(1)},
		{path: "c", size: 400, mod: at(2)},
		{path: "d", size: 400, mod: at(3)},
	}
	doomed, _, after := planSweep(entries, 500)
	if len(doomed) != 3 {
		t.Fatalf("deleted %d, want 3", len(doomed))
	}
	if after != 400 {
		t.Fatalf("after = %d, want 400", after)
	}
	for i, want := range []string{"a", "b", "c"} {
		if doomed[i].path != want {
			t.Errorf("deletion %d is %q, want %q", i, doomed[i].path, want)
		}
	}
}

// A cap of zero means empty it, not "do nothing" — the degenerate case a
// `<=` in the wrong place turns into a no-op.
func TestPlanSweepWithAZeroCapEmptiesTheCache(t *testing.T) {
	entries := []entry{{path: "a", size: 1, mod: at(0)}}
	doomed, _, after := planSweep(entries, 0)
	if len(doomed) != 1 || after != 0 {
		t.Fatalf("deleted %d leaving %d, want 1 leaving 0", len(doomed), after)
	}
}

// End to end against a real directory: the files named by the plan are the
// files that actually disappear, and the survivors are intact.
func TestSweepRemovesFromDisk(t *testing.T) {
	dir := t.TempDir()
	s := &Service{dir: dir}

	write := func(name string, size int, mod time.Time) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
		return p
	}
	old1 := write("old1", 600, at(0))
	old2 := write("old2", 600, at(1))
	fresh := write("fresh", 600, at(100))

	removed, before, after := s.Sweep(700)
	if removed != 2 {
		t.Fatalf("removed %d, want 2", removed)
	}
	if before != 1800 || after != 600 {
		t.Fatalf("before/after = %d/%d, want 1800/600", before, after)
	}
	for _, p := range []string{old1, old2} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s still exists", filepath.Base(p))
		}
	}
	if b, err := os.ReadFile(fresh); err != nil || len(b) != 600 {
		t.Errorf("the surviving file is damaged: %d bytes, err %v", len(b), err)
	}
}

// A sweep with no disk cache configured must be a no-op rather than a panic
// or a walk of the working directory.
func TestSweepWithoutADiskCacheDoesNothing(t *testing.T) {
	s := &Service{dir: ""}
	if removed, before, after := s.Sweep(0); removed != 0 || before != 0 || after != 0 {
		t.Fatalf("got %d/%d/%d, want zeroes", removed, before, after)
	}
}

// Subdirectories are not cache entries and must not be counted or removed.
func TestSweepIgnoresDirectories(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := &Service{dir: dir}
	if removed, before, _ := s.Sweep(0); removed != 0 || before != 0 {
		t.Fatalf("removed %d counting %d bytes; a directory is not a cache entry", removed, before)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub")); err != nil {
		t.Errorf("the subdirectory was removed: %v", err)
	}
}

// StartSweeper's first sweep is immediate, and that is the half that matters:
// the interesting install is one that has been accumulating since before the
// sweep existed, and it must not wait six hours to act.
func TestStartSweeperSweepsImmediatelyAndStops(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a", "b", "c"} {
		if err := os.WriteFile(filepath.Join(dir, name), make([]byte, 600), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := &Service{dir: dir}
	done := make(chan struct{})
	s.StartSweeper(done, 700)

	deadline := time.Now().Add(5 * time.Second)
	for {
		entries, err := scanDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("still %d file(s) after 5s; the first sweep never ran", len(entries))
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(done)
}

// With no disk cache there is no goroutine and nothing to stop. Closing a
// channel nobody selects on is harmless; starting a ticker that sweeps a
// directory named "" would not be.
func TestStartSweeperWithoutADiskCacheDoesNothing(t *testing.T) {
	s := &Service{dir: ""}
	done := make(chan struct{})
	s.StartSweeper(done, 0)
	close(done)
}

// A file that cannot be removed must not be counted as removed, and the
// reported "after" must not claim space that is still occupied — the plan
// assumed the file would go.
func TestSweepReportsHonestlyWhenARemovalFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can unlink from a read-only directory")
	}
	dir := t.TempDir()
	sub := filepath.Join(dir, "locked")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	stuck := filepath.Join(sub, "big")
	if err := os.WriteFile(stuck, make([]byte, 1000), 0o644); err != nil {
		t.Fatal(err)
	}
	// Make the file undeletable by removing write permission on its parent,
	// then point the service at that parent.
	if err := os.Chmod(sub, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(sub, 0o755) })

	s := &Service{dir: sub}
	removed, before, after := s.Sweep(0)
	if removed != 0 {
		t.Errorf("claimed to remove %d file(s) it could not remove", removed)
	}
	if before != 1000 || after != 1000 {
		t.Errorf("before/after = %d/%d, want 1000/1000 — the bytes are still there", before, after)
	}
}

// A directory that does not exist is not a failure: the cache may simply not
// have been created yet.
func TestSweepOnAMissingDirectory(t *testing.T) {
	s := &Service{dir: filepath.Join(t.TempDir(), "nope")}
	if removed, before, after := s.Sweep(0); removed != 0 || before != 0 || after != 0 {
		t.Fatalf("got %d/%d/%d, want zeroes", removed, before, after)
	}
}
