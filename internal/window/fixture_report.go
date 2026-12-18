package window

import (
	"context"
	"sync"

	"aria.fm/app"
	"aria.fm/internal/report"
)

// What the fixture's report attachments hold, already scrubbed as the app's
// would be.
const (
	fixtureReportLog     = "[10:41:07] playback: track loaded\n[10:41:09] player: <user> skipped (unavailable)"
	fixtureReportPlaying = "Last Night's Mascara by Hey Monday, from Hold On Tight\n1:23 of 3:45, playing, from a playlist, on this device"
)

// fixtureReport is the report service as the fixture plays it: it keeps
// what it was sent, and fails with err when a test sets one.
type fixtureReport struct {
	mu   sync.Mutex
	sent []report.Report
	err  error
}

func (f *fixture) GatherReport(string) app.ReportAttachments {
	return app.ReportAttachments{
		System:  report.CleanSystem(report.System{Version: f.GetVersion(), OS: "linux", OSVersion: "Arch Linux", Arch: "amd64"}),
		Log:     fixtureReportLog,
		Playing: fixtureReportPlaying,
	}
}

func (f *fixture) SendReport(_ context.Context, r report.Report) (report.Receipt, error) {
	f.rep.mu.Lock()
	defer f.rep.mu.Unlock()
	f.record("report:" + r.Category)
	if f.rep.err != nil {
		return report.Receipt{}, f.rep.err
	}
	f.rep.sent = append(f.rep.sent, r)
	return report.Receipt{Reference: "R-7KQ2M", EmailSaved: true}, nil
}

func (f *fixture) reportsSent() []report.Report {
	f.rep.mu.Lock()
	defer f.rep.mu.Unlock()
	return append([]report.Report(nil), f.rep.sent...)
}

func (f *fixture) setReportErr(err error) {
	f.rep.mu.Lock()
	defer f.rep.mu.Unlock()
	f.rep.err = err
}
