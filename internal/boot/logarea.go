package boot

import "aria.fm/internal/logx"

// bootLog is this package's log area, which ARIA_LOG=app=debug turns up
// (aria.fm-supe.2).
var bootLog = logx.Area("app")
