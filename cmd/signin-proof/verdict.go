package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"aria.fm/internal/signinproof"
)

// runVerdict decides contract C-2 from the observation record the run script
// wrote, exiting 1 when any clause fails. It supplements, not replaces, the
// human review of the recording: it catches a clause that quietly did not
// happen.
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
