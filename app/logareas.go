package app

import "aria.fm/internal/logx"

// The areas App logs under, which ARIA_LOG turns up one at a time
// (ARIA_LOG=info,playback=debug; aria.fm-supe.2).
var (
	appLog      = logx.Area("app")
	sessionLog  = logx.Area("session")
	playbackLog = logx.Area("playback")
	queueLog    = logx.Area("queue")
	radioLog    = logx.Area("radio")
	reachLog    = logx.Area("reach")
	cacheLog    = logx.Area("cache")
	updateLog   = logx.Area("update")
	mprisLog    = logx.Area("mpris")
	settingsLog = logx.Area("settings")
	scrobbleLog = logx.Area("scrobble")
	discordLog  = logx.Area("discord")
)
