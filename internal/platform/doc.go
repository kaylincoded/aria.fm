// Package platform is what aria.fm needs from the operating system before
// and around the window (aria.fm-supe.8.1): the command line, the log file
// and where crashes go, the program name the desktop matches windows by,
// quitting on a closed terminal, relaunching after an update, the app menu,
// and the dialog for a backend that could not start. main calls it before
// MyGo is ready; none of it knows about the window's contents.
package platform
