package main

import (
	"flag"
	"fmt"
	"os"

	"aria.fm/internal/liveproof"
)

// runPlayShape decides the play-shape rig (aria.fm-9soz): each shape of
// play the app sends, judged on the track the player started.
func runPlayShape(args []string) error {
	fs := flag.NewFlagSet("playshape", flag.ContinueOnError)
	dir, err := dirArg(fs, args)
	if err != nil {
		return err
	}
	run, lines, err := liveproof.ReadShapeRun(dir)
	if err != nil {
		return err
	}
	v := liveproof.DecidePlayShapes(lines)
	if run.Error != "" {
		// A run that stopped short decides nothing it did not reach, and a
		// pass over the shapes it did reach is not a pass of the rig.
		v.Pass = false
		v.Why = append(v.Why, "the run stopped short: "+run.Error)
	}
	fmt.Printf("playshape %s\n\n", dir)
	if run.Error != "" {
		fmt.Printf("RUN ERROR: %s\n\n", run.Error)
	}
	for _, r := range v.Shapes {
		mark := "required"
		if !r.Required {
			mark = "question"
		}
		fmt.Printf("  %-8s %-18s %-9s %s\n", r.Status, r.Shape, mark, r.Note)
	}
	if len(v.Answers) > 0 {
		fmt.Println("\n  answered, deciding nothing:")
		for _, a := range v.Answers {
			fmt.Printf("    %s\n", a)
		}
	}
	fmt.Println()
	if v.Pass {
		fmt.Println("VERDICT: PASS")
	} else {
		for _, w := range v.Why {
			fmt.Printf("  why: %s\n", w)
		}
		fmt.Println("VERDICT: FAIL")
	}
	if err := writeVerdict(dir, map[string]any{"rig": "playshape", "pass": v.Pass, "why": v.Why, "verdict": v}); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if !v.Pass {
		return errFailed
	}
	return nil
}
