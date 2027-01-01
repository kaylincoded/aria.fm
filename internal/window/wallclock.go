package window

import "time"

// wallNow is the time an event, or a choice made outside a frame, is stamped
// with. It is compared with the window's own clock, so the tests, whose
// windows run on a fixed day, set the two together (aria.fm-qy0l).
var wallNow = time.Now
