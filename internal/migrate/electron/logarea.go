package electron

import "aria.fm/internal/logx"

// migrateLog is the hand-over's log area: ARIA_LOG=migrate=debug
// (aria.fm-supe.2).
var migrateLog = logx.Area("migrate")
