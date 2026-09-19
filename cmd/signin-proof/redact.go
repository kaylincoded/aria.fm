package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"

	"aria.fm/internal/signinproof"
)

// maxLine is the scanner's buffer. A token-endpoint body echoed onto one
// line runs to a few kilobytes; the default 64 KiB is plenty, but the
// failure mode if it were not is the one that matters — bufio.Scanner stops
// on a too-long line and the REST OF THE STREAM would be silently dropped,
// which in this rig means an artifact that looks complete and is not. So the
// buffer is raised and a scan error is fatal rather than ignored.
const maxLine = 1 << 20

// runRedact filters stdin to stdout a line at a time. Line at a time and
// flushed per line on purpose: this sits in a live pipe between the app and
// the capture file, and a block-buffered copy would put the artifact minutes
// behind the recording it is supposed to be read alongside.
//
// There is deliberately no passthrough flag and no io.Copy anywhere in this
// file. A way to write the raw stream to disk is the one thing this command
// must not have.
func runRedact(args []string) error {
	fs := flag.NewFlagSet("redact", flag.ExitOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 0, 64<<10), maxLine)
	out := bufio.NewWriter(os.Stdout)
	for in.Scan() {
		if _, err := fmt.Fprintln(out, signinproof.Redact(in.Text())); err != nil {
			return err
		}
		if err := out.Flush(); err != nil {
			return err
		}
	}
	if err := in.Err(); err != nil {
		return fmt.Errorf("reading input: %w (the capture is INCOMPLETE — do not use it)", err)
	}
	return out.Flush()
}

// runScan is the redactor checked by something other than itself. The run
// script pipes through redact and then scans the result; anything found here
// fails the run rather than producing a tidy artifact with a token in it.
//
// It prints only the COUNT and each offender's length. Printing the offender
// would be this tool committing the exact leak it exists to detect.
func runScan(args []string) error {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	in := fs.String("in", "", "file to scan (required)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" {
		return fmt.Errorf("scan: -in is required")
	}
	b, err := os.ReadFile(*in)
	if err != nil {
		return err
	}
	leaks := signinproof.Leaks(string(b))
	fmt.Println(len(leaks))
	for _, l := range leaks {
		fmt.Fprintf(os.Stderr, "scan: credential-shaped string of %d chars survived redaction in %s\n", len(l), *in)
	}
	return nil
}
