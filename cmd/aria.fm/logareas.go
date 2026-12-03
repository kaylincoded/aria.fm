package main

import "aria.fm/internal/logx"

// The areas the window side logs under, which ARIA_LOG turns up one at a
// time (ARIA_LOG=info,migrate=debug; aria.fm-supe.2).
var (
	appLog     = logx.Area("app")
	uiLog      = logx.Area("ui")
	artworkLog = logx.Area("art")
	migrateLog = logx.Area("migrate")
	rigLog     = logx.Area("rig")
)
