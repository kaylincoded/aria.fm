// Package electron is the one-time hand-over from the 0.8.x Electron
// releases to the native app (aria.fm-supe.8.1), in the spirit of a
// migration: it runs at startup, does its work once, and goes when no
// 0.8.x install is left to upgrade from.
//
// RetireApp asks an Electron aria.fm still running on the same profile to
// close, and never ends a process. StartProfileSweep removes, by exact
// name, what the Electron releases' Chromium profile left in the user-data
// directory, and records it so it happens once.
package electron
