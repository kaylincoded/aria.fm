package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"aria.fm/internal/liveproof"
)

// runTransport decides contract C-1 (aria.fm-e45f): each control clicked
// reached the player and the bar within a poll, pause was silence and play
// was not, the silence control was caught by the audio and by nothing
// else, and the volume ladder followed a linear gain.
func runTransport(args []string) error {
	fs := flag.NewFlagSet("transport", flag.ContinueOnError)
	dir, err := dirArg(fs, args)
	if err != nil {
		return err
	}
	run, lg, err := liveproof.ReadRun(dir)
	if err != nil {
		return err
	}
	t0 := run.AudioStartedAt
	if t0 == 0 {
		t0 = run.StartedAt
	}
	b, _ := os.ReadFile(filepath.Join(dir, "rms.txt"))
	rms, source := liveproof.ParseFFmpegRMS(string(b), t0), "audio.wav via ffmpeg"
	if len(rms) == 0 {
		lb, _ := os.ReadFile(filepath.Join(dir, "rms-live.jsonl"))
		rms, source = liveproof.ReadRMSLines(strings.NewReader(string(lb))), "rms-live.jsonl (the wav is missing — FALLBACK)"
	}
	end := run.EndedAt
	if end == 0 && len(lg.Samples) > 0 {
		end = lg.Samples[len(lg.Samples)-1].T
	}
	v := liveproof.DecideTransport(lg, rms, run.Phases, end)
	fmt.Printf("transport %s\n", dir)
	fmt.Printf("rms windows %d (%s)  events %d  ui samples %d  window calls %d\n\n", len(rms), source, len(lg.Frames), len(lg.Samples), len(lg.Cmds))
	if run.Error != "" {
		fmt.Printf("RUN ERROR: %s\n\n", run.Error)
	}
	fmt.Print(v.Render(run.StartedAt))
	fmt.Println()
	if v.Pass {
		fmt.Println("VERDICT: PASS — every control reached the player and the bar, and the audio followed")
		fmt.Println("C-1 also asks for a screen recording reviewed beside this log; the verdict does not replace it.")
	} else {
		fmt.Printf("VERDICT: FAIL — %s\n", strings.Join(v.Why, "; "))
	}
	if err := writeVerdict(dir, map[string]any{"rig": "transport", "pass": v.Pass, "why": v.Why, "rows": v.Rows,
		"control": v.Control, "rungs": v.Rungs, "rms_source": source}); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if !v.Pass {
		return errFailed
	}
	return nil
}
