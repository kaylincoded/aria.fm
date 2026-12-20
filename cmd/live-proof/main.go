// Command live-proof decides the native app's live proof rigs from a
// recorded run (aria.fm-i24e.12). scripts/live-proof-run.sh records one:
// it launches a signed-in aria.fm with $ARIA_RIG_LOG set, asks the person
// at the keyboard to do what the rig needs, and leaves a directory holding
// run.json, rig.jsonl and, for the audio rigs, the PCM capture.
//
// Each rig subcommand reads such a directory, prints its report, writes
// verdict.json beside it, and exits 1 when the rig fails. Given a
// directory that was recorded earlier it is the replay: nothing here
// starts the app or touches the network.
//
//	live-proof outage    DIR [-budget 15s]
//	live-proof soak      DIR
//	live-proof transport DIR
//	live-proof cachecap  DIR
//	live-proof lyrics    DIR
//	live-proof playshape DIR
//	live-proof rms       [-t0 MS] < raw-s16le > rms.jsonl
//	live-proof await     -in rig.jsonl -for COND [-since MS] [-timeout 60s]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

const usage = `live-proof — decide a recorded live proof run (aria.fm-i24e.12)

  live-proof outage    DIR [-budget 15s]
  live-proof soak      DIR
  live-proof transport DIR
  live-proof cachecap  DIR
  live-proof lyrics    DIR
  live-proof playshape DIR
  live-proof rms       [-t0 MS] [-rate 48000] [-channels 2] < raw.s16le
  live-proof await     -in rig.jsonl -for COND [-since MS] [-timeout 60s]

DIR is what scripts/live-proof-run.sh recorded. Exit 1 means the rig
failed; 2, that it could not be decided at all.
`

// errFailed is a rig that ran and failed: exit 1, with the report already
// printed.
var errFailed = fmt.Errorf("the rig failed")

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	args := os.Args[2:]
	switch os.Args[1] {
	case "outage":
		err = runOutage(args)
	case "await":
		err = runAwait(args)
	case "soak":
		err = runSoak(args)
	case "rms":
		err = runRMS(args)
	case "transport":
		err = runTransport(args)
	case "cachecap":
		err = runCacheCap(args)
	case "lyrics":
		err = runLyrics(args)
	case "playshape":
		err = runPlayShape(args)
	case "-h", "--help", "help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprintf(os.Stderr, "live-proof: unknown subcommand %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	switch {
	case err == errFailed:
		os.Exit(1)
	case err != nil:
		fmt.Fprintf(os.Stderr, "live-proof: %v\n", err)
		os.Exit(2)
	}
}

// dirArg parses DIR followed by flags.
func dirArg(fs *flag.FlagSet, args []string) (string, error) {
	if len(args) == 0 || args[0] == "" || args[0][0] == '-' {
		return "", fmt.Errorf("%s: the run directory comes first", fs.Name())
	}
	if err := fs.Parse(args[1:]); err != nil {
		return "", err
	}
	return args[0], nil
}

// writeVerdict writes v as dir/verdict.json.
func writeVerdict(dir string, v any) error {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	p := filepath.Join(dir, "verdict.json")
	if err := os.WriteFile(p, append(b, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("\nwrote %s\n", p)
	return nil
}
