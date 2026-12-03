package electron

// processAlive is unused on Windows, where Chromium's singleton is not a
// symlink naming a pid (electronRunning): a running Electron app is found
// by the files it holds open.
func processAlive(int) bool { return false }
