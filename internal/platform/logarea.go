package platform

import "aria.fm/internal/logx"

// The areas platform logs under (aria.fm-supe.2): startup and quit under
// app, the menu's own actions under ui.
var (
	appLog = logx.Area("app")
	uiLog  = logx.Area("ui")
)
