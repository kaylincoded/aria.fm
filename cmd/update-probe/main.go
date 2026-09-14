// update-probe performs a C-4 update run and reports what happened, so the
// per-platform runs (aria.fm-8l18) are a command rather than a description.
//
//	update-probe -from 0.7.3            # check only
//	update-probe -from 0.7.3 -apply     # check, verify and apply
//
// It drives the SAME internal/updater code the app uses — the manifest fetch
// and its signature check, artifact selection for this install shape, the
// artifact's own minisign verification, and the platform's apply strategy. A
// probe that reimplemented any of that would be testing itself.
//
// Output is one JSON object on stdout so a run can be recorded verbatim
// instead of retyped:
//
//	{"os":"windows","arch":"amd64","from":"0.7.3","available":true,
//	 "version":"v0.7.4","status":"available","method":"installer",
//	 "applied":true,"result":"C:\\Users\\...\\aria-fm-setup-123.exe"}
//
// ON WINDOWS "applied" MEANS THE INSTALLER WAS LAUNCHED, not that the upgrade
// finished: applyViaInstaller hands off to NSIS and returns. The installed
// version afterwards is the thing to check, and this probe deliberately does
// not claim it.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"time"

	"aria.fm/internal/updater"
)

type report struct {
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	From      string `json:"from"`
	Available bool   `json:"available"`
	Version   string `json:"version,omitempty"`
	Status    string `json:"status,omitempty"`
	Method    string `json:"method,omitempty"`
	URL       string `json:"download_url,omitempty"`
	Applied   bool   `json:"applied"`
	Result    string `json:"result,omitempty"`
	Error     string `json:"error,omitempty"`
}

func main() {
	from := flag.String("from", "", "version this install reports as (required)")
	apply := flag.Bool("apply", false, "actually apply the update")
	timeout := flag.Duration("timeout", 20*time.Minute, "overall timeout")
	flag.Parse()

	if *from == "" {
		fmt.Fprintln(os.Stderr, "update-probe: -from is required")
		os.Exit(2)
	}

	r := report{OS: runtime.GOOS, Arch: runtime.GOARCH, From: *from}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	info, err := updater.CheckForUpdate(ctx, *from)
	if err != nil {
		r.Error = err.Error()
		emit(r, 1)
	}
	r.Available, r.Version, r.Status = info.Available, info.Version, string(info.Status)
	r.Method, r.URL = info.Method, info.DownloadURL

	if !*apply || !info.Available {
		emit(r, 0)
	}

	path, err := updater.DownloadAndApply(ctx, info.DownloadURL)
	if err != nil {
		r.Error = err.Error()
		emit(r, 1)
	}
	r.Applied, r.Result = true, path
	emit(r, 0)
}

func emit(r report, code int) {
	b, _ := json.Marshal(r)
	fmt.Println(string(b))
	os.Exit(code)
}
