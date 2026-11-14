package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"aria.fm/internal/liveproof"
)

// runOutage decides the outage rig: the backend says unreachable within
// the budget from the cut, an actionable strip is on screen, it clears
// once the network is back, and the readout withholds the time meanwhile.
func runOutage(args []string) error {
	fs := flag.NewFlagSet("outage", flag.ContinueOnError)
	budget := fs.Duration("budget", 15*time.Second, "how soon after the cut the backend must say unreachable (aria.fm-a8t's ~15s)")
	dir, err := dirArg(fs, args)
	if err != nil {
		return err
	}
	run, lg, err := liveproof.ReadRun(dir)
	if err != nil {
		return err
	}
	if run.Error != "" {
		fmt.Printf("RUN ERROR: %s\n\n", run.Error)
	}
	tl := liveproof.ReduceOutage(liveproof.OutageRun{
		CutAt: liveproof.Optional(run.CutAt), Secs: run.Secs, RestoredAt: liveproof.Optional(run.RestoredAt),
		Frames: lg.Frames, Samples: lg.Samples,
	})
	fmt.Printf("outage %s (mode %s, %ds%s)\n", dir, run.Mode, run.Secs, restoredNote(run))
	fmt.Printf("events %d  ui samples %d  unreadable lines %d\n\n", len(lg.Frames), len(lg.Samples), lg.Bad)
	fmt.Println(tl.Render())
	if run.CutAt != nil && liveproof.ToldNothing(lg, *run.CutAt, tl.OutageEndedAt.V) {
		fmt.Println("\nthe backend emitted NOTHING for the whole outage while the window kept sampling")
	}
	pass, why := tl.Pass(budget.Milliseconds())
	if run.CutAt == nil {
		pass, why = false, append([]string{"run.json has no cut_at: the cut was never applied"}, why...)
	}
	fmt.Println()
	if pass {
		fmt.Printf("VERDICT: PASS — unreachable %s after the cut, strip up and cleared, readout withheld\n", fmtMs(tl.UnreachableAfterCutMs))
	} else {
		fmt.Printf("VERDICT: FAIL — %s\n", strings.Join(why, "; "))
	}
	if err := writeVerdict(dir, map[string]any{"rig": "outage", "pass": pass, "why": why, "timeline": tl}); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if !pass {
		return errFailed
	}
	return nil
}

func restoredNote(r liveproof.RunFile) string {
	if r.RestoredAt == nil {
		return ""
	}
	return ", restored early"
}

func fmtMs(o liveproof.Opt) string {
	if !o.OK {
		return "n/a"
	}
	return fmt.Sprintf("%.1fs", float64(o.V)/1000)
}

// runAwait waits for a line of the rig log, printing its time. The run
// script uses it to wait for the app, for playback, and for the person.
func runAwait(args []string) error {
	fs := flag.NewFlagSet("await", flag.ContinueOnError)
	in := fs.String("in", "", "the rig log (required)")
	cond := fs.String("for", "", "the condition (see ParseCond: connected, playing, lost, ok, down, event:NAME, cmd:NAME, lyrics, volume:N)")
	since := fs.Int64("since", 0, "ignore lines before this Unix ms")
	timeout := fs.Duration("timeout", 60*time.Second, "give up after")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" || *cond == "" {
		return fmt.Errorf("await: -in and -for are required")
	}
	c, err := liveproof.ParseCond(*cond)
	if err != nil {
		return err
	}
	l, err := liveproof.Await(*in, c, *since, *timeout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "live-proof await %s: %v\n", *cond, err)
		return errFailed
	}
	fmt.Println(l.T)
	return nil
}
