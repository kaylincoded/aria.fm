//go:build live

package report

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestLiveSend files one real report with report.aria.fm, from the real log
// scrubbed with this machine's identity, as the app does (aria.fm-gxdu.5).
// It runs only with -tags live and these set:
//
//	ARIA_LIVE_LOG   the aria.log to attach
//	ARIA_LIVE_USER  the account id the scrubber must remove
//
// It prints the reference; check the filed issue from outside.
func TestLiveSend(t *testing.T) {
	logPath, user := os.Getenv("ARIA_LIVE_LOG"), os.Getenv("ARIA_LIVE_USER")
	if logPath == "" || user == "" {
		t.Skip("set ARIA_LIVE_LOG and ARIA_LIVE_USER")
	}
	log, err := Tail(logPath, LimitLog)
	if err != nil {
		t.Fatal(err)
	}
	host, _ := os.Hostname()
	home, _ := os.UserHomeDir()
	sc := Scrubber{UserID: user, Hostname: host, DeviceName: "aria.fm (" + host + ")", Home: home}
	start := time.Now()
	rec, err := Client{}.Send(context.Background(), Report{
		Category: "other",
		What:     "Live check of the app's sending side (aria.fm-gxdu.5). Safe to delete.",
		Email:    "nobody@example.com",
		Log:      sc.Scrub(log),
		System:   ThisSystem("v0.0.0-live"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("reference %s, email saved %v, %v end to end", rec.Reference, rec.EmailSaved, time.Since(start).Round(time.Millisecond))
}
