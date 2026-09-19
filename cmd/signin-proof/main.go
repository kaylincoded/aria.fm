// Command signin-proof is the instrument half of contract C-2's proof
// artifact (aria.fm-tdrn). It does the parts of the run that have a right
// answer, so the human's part is a recording and a few clicks rather than a
// design session.
//
// Subcommands:
//
//	redact            stdin -> stdout, credential-shaped material removed
//	scan   -in FILE   count credential-shaped strings still in FILE
//	names  [-json]    keyring inventory by ENTRY NAME and item count (linux)
//	clear             remove every item under the service (linux, double-gated)
//	events -out FILE  record the app event stream (the grant-2 witness)
//	verdict -in FILE  decide contract C-2 from an observation record
//
// WHAT IT WILL NOT DO. No path in this binary reads a secret VALUE. `names`
// asks the Secret Service for item paths and their attributes and never calls
// GetSecret; `redact` has no way to emit its input unchanged. That is a
// property of the code rather than of a careful operator, which is the only
// kind of guarantee the audit found still standing a month later.
package main

import (
	"fmt"
	"os"
)

const usage = `signin-proof — the instrument half of contract C-2 (aria.fm-tdrn)

  signin-proof redact             < raw.log > redacted.log
  signin-proof scan   -in FILE
  signin-proof names  [-json] [-service NAME]
  signin-proof clear  -service NAME -i-will-re-sign-in
  signin-proof events  -out events.jsonl
  signin-proof verdict -in run.json

See docs/verification/aria.fm-tdrn.md. The whole run is
scripts/live-lock.sh -- scripts/signin-proof-run.sh.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "redact":
		err = runRedact(os.Args[2:])
	case "scan":
		err = runScan(os.Args[2:])
	case "names":
		err = runNames(os.Args[2:])
	case "clear":
		err = runClear(os.Args[2:])
	case "events":
		err = runEvents(os.Args[2:])
	case "verdict":
		err = runVerdict(os.Args[2:])
	case "-h", "--help", "help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprintf(os.Stderr, "signin-proof: unknown subcommand %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "signin-proof: %v\n", err)
		os.Exit(1)
	}
}
