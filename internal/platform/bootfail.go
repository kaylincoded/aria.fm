package platform

import (
	"net/url"

	"aria.fm/app"
	"aria.fm/internal/report"
)

// BootFailed is what happens when the backend can't be built (boot.Open):
// the error goes to the log, the user is told, and the process ends with
// status 1. It was log.Fatalf alone, which from a desktop entry shows
// nothing at all; the Electron shell put up an error box in the same place
// (electron/main.js: "…could not be started safely, so the app will not
// open. Details: …") (aria.fm-i24e.19.51). logPath is aria.log, "" when
// there is none to point at.
func BootFailed(err error, logPath string, show func(title, detail string), exit func(int)) {
	appLog.Error("boot failed", "err", err)
	detail := "The player could not be started, so the app will not open.\n\nDetails: " + err.Error()
	sys := report.ThisSystem(app.Version())
	link := BootReportURL(sys.Version, sys.OS, sys.OSVersion, sys.Arch)
	if logPath != "" {
		detail += "\n\nThe log is at " + logPath
		detail += "\n\nTo report this, open " + link + " and attach the log."
	} else {
		detail += "\n\nTo report this, open " + link
	}
	show("aria.fm could not start", detail)
	exit(1)
}

// BootReportURL is the web report form with what the app knows about itself
// in the fragment, which the browser never sends to the server; the form
// fills its fields from it (aria.fm-gxdu.10), the OS version among them,
// which a web page cannot read for itself (aria.fm-gxdu.5).
func BootReportURL(version, goos, osVersion, goarch string) string {
	return "https://report.aria.fm/#v=" + url.QueryEscape(version) + "&os=" + url.QueryEscape(goos) +
		"&osv=" + url.QueryEscape(osVersion) + "&arch=" + url.QueryEscape(goarch)
}
