# Features

Everything aria.fm does, in detail. The short version is the [README](../README.md).

- **FFI-first transport.** Play, pause, seek, next, previous and volume go straight to librespot's Spirc command channel through a Rust FFI shim. The Web API is the fallback for when aria.fm isn't the active Connect device.
- **Soloist, if you need it.** Spotify blocks some Premium accounts from playing music in apps like aria.fm. Those accounts can use Soloist, Spotify's own player, and control it from aria.fm. Volume normalization works with it everywhere, and the equalizer and mono audio on Linux and macOS. It's a separate download from Spotify.
- **A remote for your other devices.** The devices panel lists every Spotify Connect device on the account and moves the sound between them. While another device is playing, aria.fm is its remote, as Spotify's own apps are: a play, the transport, the queue and the volume slider act on that device, and the bar shows what it is playing.
- **Your own listening stats.** aria.fm keeps a record of what you play, on your computer only, and Stats reads it: an Overview of totals and your top artists, tracks, albums and genres for any period, a Recents feed, a Recap, a calendar of your days, and a page for each artist and genre. Preferences ▸ History pauses the recording, exports it as JSON Lines or CSV, and deletes a range of dates or all of it.
- **A Now playing panel.** Lyrics, the artist and their biography, the credits and what plays next for the current song, and what autoplay is basing its picks on. Side panels sit beside the page when the window has room and over it when it doesn't.
- **Instant volume.** Local gain is applied *post-buffer*, so a slider drag is audible inside one frame. Left to librespot's SoftMixer, ~500ms of pre-buffered PCM would keep playing at the old level.
- **Twelve themes.** aria.fm's own, dark and light, and ten you may already know: Catppuccin, Dracula, Everforest, Gruvbox, Nord, Rosé Pine, Solarized, Tokyo Night and more. Each supplies its ground, text and accent; the ramp between them is derived, so a theme keeps aria.fm's proportions rather than an editor's. None ships until every piece of text clears WCAG AA against it.
- **Color from the cover.** In aria.fm's own two themes the window takes its colors from the artwork of the song playing, fading from one song to the next. Text is held to WCAG AA under every cover, and one switch turns it off.
- **Synced lyrics.** Pulled from Spotify's `color-lyrics` endpoint, the same source the official client uses, and auto-scrolled in time with playback.
- **Radio stations.** Start radio on any track, album, artist or playlist for an endless mix that refills as it drains, reached through librespot's autoplay engine rather than assembled as a playlist.
- **Credits.** Performers, writers and producers for a track, from any right-click menu.
- **Volume normalization.** Optional loudness matching between tracks. It also buys back the headroom a locally attenuated stream would otherwise lack.
- **10-band equalizer.** An RBJ peaking-biquad cascade on the local output path, nine presets plus curves of your own saved by name, trimmed for headroom so a boosted curve can't clip. It only affects local output and never touches the stream Spotify sees. Playback also has a volume level, mono output, and a switch that skips explicit songs.
- **Offline cache.** librespot's encrypted-chunk cache with a configurable LRU cap, plus a capped cover-art cache that trims oldest-first.
- **Linux system integration.** An MPRIS service, so media keys, the lockscreen and the desktop volume sliders route into the same FFI path the in-app controls use. On macOS the app has a Now Playing entry in Control Center and answers the media keys, through MyGo's `MPNowPlayingInfoCenter` and `MPRemoteCommandCenter` support.
- **Fits any window.** A labeled sidebar you can drag between 224 and 360px wide, a 56px icon rail, and a drawer below 520px; a single-row player bar; and narrow widths that move controls into a `⋯` sheet rather than dropping them.
- **Works from the keyboard.** A command palette (Ctrl/⌘+K), Back and Forward (Alt+←/→), the volume on Ctrl/⌘+↑/↓, and a track list that is one Tab stop: the arrows choose a song, Enter plays it, and Shift+F10 or the Menu key opens its menu. Dialogs keep the keyboard until they close.
- **Report a problem from inside the app.** A form sends a bug report with only what you choose to include; see [Privacy](../README.md#privacy).
- **Native, one process.** The whole interface is drawn natively with [MyGo](https://github.com/egoist/mygo) and calls the player core directly: no webview, no local HTTP server, no Node runtime. One executable per platform, and it builds cgo-free everywhere.
- **Session resilience.** Auto-reconnect with backoff, retry on transient Spotify 5xx, and a strip that says so when aria.fm can't reach Spotify at all.
- **License-clean.** aria.fm is MIT. What it links and embeds is MIT, Apache-2.0, BSD or ISC almost throughout; the audio decoders inside the playback library are MPL-2.0, used unmodified. Every license is in `THIRD-PARTY-NOTICES.txt`, in every package and in Preferences ▸ About; the deb also carries it as its copyright file (`cmd/finish-deb`). No GPL-adjacent Spotify client was used as an influence source.

## Checklist

- Library with Songs / Albums / Artists / Playlists tabs, and Podcasts once one is followed, any of which Preferences ▸ Library can hide, plus Search, Album, Artist, Playlist, Podcast, Episode and Station pages with stack-style navigation
- Podcasts: search, follow, save episodes, and resume each where it was left, with how far that is shown wherever an episode is listed; 15-second skips in the bar; an episode for a podcast's subscribers is marked and not played
- A Spotify link pasted into Search or the palette opens its page
- Command palette (Ctrl/⌘+K) to play a track in place, jump to an album or artist, or run app commands without leaving the screen
- Pause / Resume / Seek / Next / Previous / Shuffle / Repeat / Volume, all FFI-first
- Right-click context menus across every surface: Save and Follow toggles, Add to queue, Add to playlist, Start radio, View credits, Go to artist · album, Copy link
- Playlist edit details / delete / add-to-playlist for owned playlists
- Radio on any track, album, artist or playlist, with a browsable station page and a now-playing RADIO badge that links to the live queue
- Like toggle on the now-playing bar and every track row, reading one reactive cache so a toggle anywhere updates everywhere
- Synced lyrics overlay with auto-scroll; artist pages with monthly listeners and followers, and an About tab: the biography, where people listen, and the artist's links
- Twelve themes under Preferences ▸ Appearance; 10-band equalizer and volume normalization under Playback
- Offline audio cache and cover-art cache, both capped, both reported and clearable from Preferences
- Linux MPRIS (media keys, lockscreen, desktop volume); macOS Now Playing widget and media keys
- Queue panel, where the songs you queued can be reordered, removed or cleared; a What's New summary after each update, and every release's in Preferences ▸ What's new
- Self-update on AppImage, Windows and macOS; package-manager installs update through their package manager
- Stats, from a play log kept on your computer: Overview, Recents, Recap, a calendar of days, artist and genre pages, full rankings; the log can be paused, exported and pruned from Preferences ▸ History
- A devices panel, and remote control of whichever device is playing: plays, the transport, the queue and the volume go to it
- A Now playing panel: lyrics, the artist and their biography, credits, what plays next and what autoplay is based on
- Side panels that dock beside the page; Back and Forward; a sidebar whose edge drags
- A queue in three parts, with whole albums and playlists queueable; removing from the library offers Undo
- Playback: a volume level, mono output, an explicit-song switch, saved equalizer curves; mute on the speaker icon; time left on the duration
- In-app bug reports
- Keyboard and screen-reader support: track lists as one Tab stop with arrows, Enter and Shift+F10; dialogs that keep the keyboard

## Not there yet

Deferred to post-v0: Windows code signing, Windows SMTC now-playing,
show and episode detail pages.
