package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"aria.fm/internal/liveproof"
)

// runCacheCap decides the cache-capacity rig (aria.fm-80l) from the three
// settings.json snapshots the script took, the rig log, and aria.log from
// the Apply on.
func runCacheCap(args []string) error {
	fs := flag.NewFlagSet("cachecap", flag.ContinueOnError)
	dir, err := dirArg(fs, args)
	if err != nil {
		return err
	}
	run, lg, err := liveproof.ReadRun(dir)
	if err != nil {
		return err
	}
	read := func(name string) []byte {
		b, _ := os.ReadFile(filepath.Join(dir, name))
		return b
	}
	v := liveproof.DecideCacheCap(liveproof.CacheCapRun{
		Before: read("settings-before.json"), Draft: read("settings-draft.json"), After: read("settings-after.json"),
		TargetBytes: run.TargetBytes, Log: lg, AppLogSinceApply: string(read("app-since-apply.log")),
	})
	fmt.Printf("cachecap %s (target %d bytes = %.1f GiB)\n\n", dir, run.TargetBytes, float64(run.TargetBytes)/(1<<30))
	if run.Error != "" {
		fmt.Printf("RUN ERROR: %s\n\n", run.Error)
	}
	mark := map[string]string{liveproof.Pass: "PASS", liveproof.Fail: "FAIL", liveproof.Inconclusive: "INCONCLUSIVE"}
	for _, a := range v.Assertions {
		fmt.Printf("  %-13s %-26s %s\n", mark[a.Status], a.Name, a.Detail)
	}
	if len(v.Added) > 0 {
		fmt.Printf("\nnew settings fields written at their zero value (not a change): %v\n", v.Added)
	}
	fmt.Println()
	if v.Pass {
		fmt.Println("VERDICT: PASS — the cap reached the disk and the restarted session, and nothing else moved")
	} else {
		fmt.Println("VERDICT: FAIL — every link above must PASS; an INCONCLUSIVE one is a witness that was not there")
	}
	if err := writeVerdict(dir, map[string]any{"rig": "cachecap", "pass": v.Pass, "verdict": v}); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if !v.Pass {
		return errFailed
	}
	return nil
}
