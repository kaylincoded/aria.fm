// Command update-probe performs a C-4 update run and reports what happened
// (aria.fm-8l18).
//
//	update-probe -from 0.7.3            # check only
//	update-probe -from 0.7.3 -apply     # check, verify and apply
//
// It drives the same internal/updater code the app uses: manifest fetch and
// signature check, artifact selection, minisign verification, and the
// platform's apply strategy. Output is one JSON object on stdout:
//
//	{"os":"windows","arch":"amd64","from":"0.7.3","available":true,
//	 "version":"v0.7.4","status":"available","method":"installer",
//	 "applied":true,"result":"C:\\Users\\...\\aria-fm-setup-123.exe"}
//
// On Windows "applied" means the installer was launched, not that the upgrade
// finished; check the installed version afterwards.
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
	channel := flag.String("channel", "", `"stable" or "beta" (default: the channel -from's build follows)`)
	timeout := flag.Duration("timeout", 20*time.Minute, "overall timeout")
	flag.Parse()

	if *from == "" {
		fmt.Fprintln(os.Stderr, "update-probe: -from is required")
		os.Exit(2)
	}

	r := report{OS: runtime.GOOS, Arch: runtime.GOARCH, From: *from}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	info, err := updater.CheckForUpdate(ctx, *from, updater.EffectiveChannel(*channel, *from))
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
