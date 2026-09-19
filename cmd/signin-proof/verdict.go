package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"aria.fm/internal/signinproof"
)

// runVerdict decides contract C-2 from the observation record the run script
// wrote. Exit 1 when any clause fails, so the run script can end on a plain
// non-zero without the operator having to read a table to find out.
//
// This is NOT the verification. C-2's verification is human review of the
// recording, and the ticket says so. What this replaces is the part a human
// reviewer is worst at: noticing that one of seven things quietly did not
// happen in a run that otherwise looked and sounded correct.
func runVerdict(args []string) error {
	fs := flag.NewFlagSet("verdict", flag.ExitOnError)
	in := fs.String("in", "", "observation record written by scripts/signin-proof-run.sh (required)")
	asJSON := fs.Bool("json", false, "emit the clause table as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" {
		return fmt.Errorf("verdict: -in is required")
	}
	b, err := os.ReadFile(*in)
	if err != nil {
		return err
	}
	var run signinproof.Run
	if err := json.Unmarshal(b, &run); err != nil {
		return fmt.Errorf("parsing %s: %w", *in, err)
	}
	v := signinproof.Decide(run)
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(v.Clauses); err != nil {
			return err
		}
	} else {
		fmt.Print(v.String())
	}
	if !v.Pass() {
		os.Exit(1)
	}
	return nil
}
