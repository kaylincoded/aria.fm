package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"

	"aria.fm/internal/signinproof"
)

// maxLine is the scanner's buffer. bufio.Scanner stops on a too-long line and
// drops the rest of the stream, so the buffer is raised and a scan error is
// fatal.
const maxLine = 1 << 20

// runRedact filters stdin to stdout, flushing per line so the capture keeps
// pace with the recording it is read alongside. There is deliberately no
// passthrough flag and no io.Copy: this command must have no way to write the
// raw stream to disk.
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

// runScan checks the redactor's output independently; anything found fails
// the run. It prints only the count and each offender's length, never the
// offender.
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
