package main

import "log"

// bootFailed is what happens when the backend can't be built (boot.Open):
// the error goes to the log, the user is told, and the process ends with
// status 1. It was log.Fatalf alone, which from a desktop entry shows
// nothing at all; the Electron shell put up an error box in the same place
// (electron/main.js: "…could not be started safely, so the app will not
// open. Details: …") (aria.fm-i24e.19.51). logPath is aria.log, "" when
// there is none to point at.
func bootFailed(err error, logPath string, show func(title, detail string), exit func(int)) {
	log.Printf("aria.fm: %v", err)
	detail := "The player could not be started, so the app will not open.\n\nDetails: " + err.Error()
	if logPath != "" {
		detail += "\n\nThe log is at " + logPath
	}
	show("aria.fm could not start", detail)
	exit(1)
}
