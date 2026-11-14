package main

import (
	"flag"
	"fmt"
	"os"

	"aria.fm/internal/liveproof"
)

// runLyrics decides the lyrics rig (aria.fm-ota and aria.fm-b1h).
func runLyrics(args []string) error {
	fs := flag.NewFlagSet("lyrics", flag.ContinueOnError)
	dir, err := dirArg(fs, args)
	if err != nil {
		return err
	}
	run, lg, err := liveproof.ReadRun(dir)
	if err != nil {
		return err
	}
	if run.ExpectTitle == "" || run.ExpectOpening == "" {
		return fmt.Errorf("run.json names no expect_title and expect_opening: there is nothing to check the view against")
	}
	v := liveproof.DecideLyrics(lg, run.ExpectTitle, run.ExpectOpening)
	fmt.Printf("lyrics %s\n\n", dir)
	if run.Error != "" {
		fmt.Printf("RUN ERROR: %s\n\n", run.Error)
	}
	fmt.Printf("  track ........ %q (%s), expected %q\n", v.Track, v.URI, run.ExpectTitle)
	switch {
	case v.Result != nil && !v.Result.Null:
		fmt.Printf("  backend ...... %d line(s), %s, opening %q\n", v.Result.Lines, v.Result.SyncType, v.Result.First)
	case v.Result != nil:
		fmt.Println("  backend ...... null (the service has none for this track)")
	case v.Err != "":
		fmt.Printf("  backend ...... ERROR %s\n", v.Err)
	}
	fmt.Printf("  view ......... %s, opening %q, expected %q (from outside the app)\n", v.State, v.Opening, run.ExpectOpening)
	fmt.Printf("  ota %s, b1h %s — %s\n\n", v.Backend, v.View, v.Note)
	if v.Pass {
		fmt.Println("VERDICT: PASS")
	} else {
		fmt.Println("VERDICT: FAIL")
	}
	if err := writeVerdict(dir, map[string]any{"rig": "lyrics", "pass": v.Pass, "verdict": v}); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if !v.Pass {
		return errFailed
	}
	return nil
}
