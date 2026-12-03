package window

import "github.com/egoist/mygo"

// systemNowPlaying is macOS's Now Playing: MyGo's module, which sets
// MPNowPlayingInfoCenter and handles MPRemoteCommandCenter on the main
// thread.
func systemNowPlaying() mediaModule { return mygo.NowPlaying }
