# Parity ledger

Bead aria.fm-cb0f.1, under the parity audit aria.fm-cb0f. One row per
non-test source file in `frontend/src` and `electron/` as they were at the
cut-over (aria.fm-i24e), naming the Go file that ports it. The cut-over
deleted them once every row was **ported** or **N/A** with a reason; they
are at tag v0.8.2.

The Go files named below were in `cmd/aria.fm` when the rows were written.
Since aria.fm-supe.8 some live in packages of their own: the theme engine
in `internal/theme`, the log, arguments, relaunch, app menu and boot-failure
dialog in `internal/platform`.

Status:

- **ported**: the Go file says which TSX/TS it ports and the behavior was
  spot-checked. The scripted checks (aria.fm-cb0f.2 to .10) still run over
  it.
- **partial**: ported, with a known piece missing (named in the row).
- **gap**: not ported.
- **N/A**: has no meaning without a webview or a sidecar; the reason is in
  the row.

The file list was generated with
`find frontend/src electron -type f ! -name '*.test.*'` (fonts, licenses and
`.gitkeep` left out) on the last tree that had them.

## Gaps and partials

| # | Source | What's missing |
|---|---|---|
| 1 | `lib/playToggle.ts` | **fixed** (aria.fm-cb0f.12, `component_playtoggle.go`). Was: the in-flight guard (aria.fm-e5ok): one Resume/Pause call at a time, and clicks made while it's in flight collapse to the latest intent. `togglePlay` in `component_bar.go` sends one call per click, so rapid clicks race again. |
| 2 | `lib/imageCache.ts` | **disk cache fixed** (aria.fm-cb0f.16): `art.go` and `frost.go` go through `imgproxy.Service.Image` / `FrostImage` (same cache directory, allowlist, sweeper; an unproxied URL loads directly, as the 302). Hover warming and cover prefetch **fixed** (aria.fm-cb0f.17, `warm.go`): track rows, the bar, every artist link, the album hero, and the account profile and avatar at sign-in. |
| 3 | `lib/inView.ts` | **N/A.** Dead in the TS: nothing has imported it since commit 4abc0f2 removed TrackRow's use. Delete it with the rest. |
| 4 | `electron/main.js` single-instance lock | **fixed** (aria.fm-cb0f.13, MyGo's `RequestSingleInstanceLock` in `main.go`; the fixture skips it). Was: Two native instances both start librespot and the backend. The TS shell refuses the second launch and focuses the first. |
| 5 | `electron/sidecar-log.js` | **fixed** (aria.fm-cb0f.14, `applog.go`: `aria.log` in MyGo's logs directory, rotated at open. `debug.SetCrashOutput` is set where it adds a copy and not where it would repeat one. With a terminal the output stays on it, the log is copied to the file, and the crash output is the file. Started with stderr going somewhere else (a pipe, a file, the journal), fds 1/2 become the file, and the log and the crash output are copied to whoever was listening (aria.fm-i24e.19.51). With nobody listening fds 1/2 become the file and the crash output is left alone: the runtime's report already lands there, and setting it would write it twice). Was: Started from a desktop entry, stdout/stderr go to /dev/null, so a native panic leaves no trace. The TS shell tees the sidecar's output to a log file (aria.fm-zj0k). The native app needs a log file of its own. |
| 6 | `electron/main.js` macOS app menu | **fixed** (`appmenu.go`, same template and About panel; untested on a Mac). Was: About, the aria.fm website, Hide/Hide Others/Show All, Quit (Cmd-Q), Edit (undo, redo, cut, copy, paste, select all) and Window (minimize, close, front). Depends on what MyGo exposes. |
| 7 | `lib/shellRestart.ts` | **fixed** (`overlay_preferences_tabs.go`: "Update installed." and Restart now, through MyGo's `App.Relaunch`). |
| 8 | `lib/devlog.ts`, `lib/logRejection.ts` | **fixed** (`logquiet.go`: one log per label per minute, for `load`, `run`, `do` and transport failures). |
| 9 | Follow-ups aria.fm-epux.10 to .13 | .10, .11 and .12 **fixed** (.11: the queue panel is drawn at the window's root, over the bar; .12: `uiprefs.go` keeps the sidebar mode and zoom in ui.json, beside settings.json): `vibrant.go` ports node-vibrant 4.0.4 (MMCQ + default generator) and matches its output on the golden images in `testdata/vibrant`; the hero now has the palette floor and the shader field. .13 worked (aria.fm-cb0f.11): done in the app are the 20% crop anchor (`coverAnchored`), the radial floor (a stretched bitmap), backdrop blur (`backdropblur.go`, a shader given its backdrop blurred) and balanced wrapping (`balancedWidth`). Left to MyGo, as nothing in v0.7.3 can do them from an app: the hero text shadow (no z-order, no way to hide a copy from assistive technology), plus-lighter between detail cards (no blend modes), and inert's accessibility half (`Access` takes an internal type). |
| 10 | `pages/AlbumPage.tsx` hero | **fixed**, found while wiring .10: the album page never registered its artist hero, so album pages had no backdrop photo. |

## frontend/src

| Source | Go | Status |
|---|---|---|
| `main.tsx` | `main.go` | ported (window, fonts, startup) |
| `App.tsx` | `shell.go`, `live.go`, `component_bar.go`, `component_chrome.go`, `component_playtoggle.go` | ported; `runQuiet` is `component_playtoggle.go` (transport failures toast; they were only logged) |
| `globals.css` | `theme.go`, `motion.go`, `shell.go` + `PORTING.md` rules | ported; class-by-class check rides on the copy and screenshot checks |
| `vite-env.d.ts` | none | N/A: Vite typings |
| `assets/fonts/*` | `fonts.go` | ported (Creato Display 300/400/500/700, Louis George Café) |
| **components** | | |
| `BackBar.tsx` | `component_chrome.go` | ported |
| `CommandPalette.tsx` | `overlay_palette.go` | ported |
| `ConnectionBanner.tsx` | `component_banner.go`, `reach.go` | ported |
| `ContextMenu.tsx` | `component_menu.go` | ported |
| `CredentialStage.tsx` | none | N/A (aria.fm-i24e.34): it covered a window with no credential for the aria-server process; the backend is in-process, so nothing can lack one. Ported once and removed, with `conn.unauthorized` and the `down` and `carried` transport modes that likewise read the link to that process |
| `CreditsModal.tsx` | `overlay_credits.go` | ported |
| `EmptyState.tsx` | `component_empty.go` | ported |
| `EntityCards.tsx` | `component_cards.go` | ported |
| `FadeImg.tsx` | `motion.go`, `artretry.go` | ported: the fade-in, and the failure backoff (400ms, 1.2s, 3s, a new mount starting over) for covers, with `useImgRetry`'s for the hero photo and the frost (aria.fm-i24e.19.29) |
| `FrostPanel.tsx` | `frost.go` | ported |
| `HeroBackdrop.tsx` | `component_hero.go` | ported: palette floor (a stretched bitmap, as MyGo v0.7.3 has no radial gradient), photo, shader field screened at 0.5, scrim; the 700ms cross-fade between heroes and the photo's 500ms fade-in, as paint-only poses (aria.fm-cb0f.20). `object-position: center 20%` via `coverAnchored`, shared with the frost |
| `KeyCaps.tsx` | `shortcuts.go` | ported |
| `LibraryGrids.tsx` | `page_library_tabs.go` | ported |
| `LikeButton.tsx` | `component_trackrow.go` | ported |
| `Monogram.tsx` | `stages.go`, `component_chrome.go` | ported: the sign-in mark, and the collapsed rail's toggle (the monogram until hover or keyboard focus, then the expand glyph), which was missed at first |
| `NowPlayingBar.tsx` | `component_bar.go` | ported |
| `PageStack.tsx` | `nav.go`, `shell.go`, `motion.go` | ported. A card that has faded out under another isn't built (aria.fm-i24e.19.9), where a covered PageStack card stays mounted: what it keeps is in its `pageState`, its scroll included, so it comes back as it was left, and what its effects would do meanwhile (a late failure toast, the station centering on a new track) happens when it is in front again. A popped card's state goes with it (aria.fm-i24e.19.27) |
| `PreferencesModal.tsx` | `overlay_preferences.go`, `overlay_preferences_tabs.go` | ported |
| `QueuePanel.tsx` | `panel_queue.go` | ported; its rows are a windowed list (`component_tracklist.go`, aria.fm-i24e.19.9) |
| `ShaderBackdrop.tsx` | `shader.go` | ported |
| `Sidebar.tsx` | `component_chrome.go` | ported (the rail's monogram toggle added after review) |
| `SignInStage.tsx` | `stages.go` | ported |
| `SignOutConfirm.tsx` | `overlay_signout.go` | ported |
| `Skeleton.tsx` | `component_cards.go`, `page_library.go` | ported |
| `Toast.tsx` | `component_toast.go` | ported |
| `Toggle.tsx` | `overlay_preferences.go` | ported |
| `TrackRow.tsx` | `component_trackrow.go` | ported |
| `WhatsNew.tsx` | `overlay_whatsnew.go` | ported |
| `ZoomHud.tsx` | `zoom.go` | ported |
| **pages** | | |
| `AlbumPage.tsx` | `page_album.go` | ported (hero registration fixed, gap 10). The page is one windowed list, the hero its first row (`component_tracklist.go`, aria.fm-i24e.19.9); the rows' card is drawn a slice a row |
| `ArtistPage.tsx` | `page_artist.go` | ported |
| `LibraryPage.tsx` | `page_library.go`, `page_library_tabs.go`, `component_pager.go` | ported |
| `LyricsPage.tsx` | `page_lyrics.go` | ported |
| `PlaylistPage.tsx` | `page_playlist.go` (on `page_album.go`'s layout) | ported; a windowed list (`component_tracklist.go`) |
| `SearchPage.tsx` | `page_search.go` | ported; a windowed list (`component_tracklist.go`) |
| `StationPage.tsx` | `page_station.go` | ported; a windowed list (`component_tracklist.go`) |
| **lib** | | |
| `addToPlaylist.ts` | `overlay_playlist_ops.go`, `component_menus.go` | ported |
| `apiCredential.ts` | none | N/A: the bearer token guards the loopback HTTP API, which the in-process app doesn't have |
| `backend.ts` | `backend.go` | ported (the Backend interface); call-by-call check is aria.fm-cb0f.5 |
| `clipboard.ts` | `shell.go` (`pendingClipboard`) | ported |
| `contextMenu.tsx` | `component_menu.go` | ported |
| `creditsOps.tsx` | `overlay_credits.go`, `component_menus.go` | ported |
| `devlog.ts` | `applog.go`, `logquiet.go` | ported; the console bridge itself is N/A |
| `entity.ts` | `format.go`, `component_cards.go`, `nav.go` | ported |
| `entityCache.ts` | `load.go`, `warm.go` | ported. No 80-entry cap and no batching of hover warms into GetAlbums/GetArtists; the native cache keeps every entity for the session. A failed fetch is not kept: it is shown to the page that asked and fetched again by the next mount (visit, hover, menu, tab), as a rejection is evicted (aria.fm-i24e.19.1) |
| `events.ts` | `live.go` (`emitter`) | ported; event-by-event check is aria.fm-cb0f.5 |
| `format.ts` | `format.go` | ported |
| `hintPrefs.ts` | `shortcuts.go`, `overlay_preferences.go` | ported |
| `hints.ts` | `page_library_tabs.go` (the hint store), `page_album.go` (the focus track); read by `page_album.go`, `page_playlist.go`, `page_artist.go` | ported. The album, playlist and artist pages paint their header from the hint while the fetch is out, and the cards, the palette, track rows (`component_trackrow.go`) and the detail pages' own links leave one (aria.fm-i24e.19.24). So do the now-playing bar's album links (`component_bar.go`), a track menu's Go to artist and Go to album, and an album menu's Go to artist where its TSX caller's does, on the album page and the palette's album rows (`component_menus.go`; `NowPlayingBar.tsx:399-459`, `TrackRow.tsx:170-179`, `AlbumPage.tsx:224-228`, `CommandPalette.tsx:337-364`; aria.fm-i24e.24). The album menu of a Library card, of an artist page's card and of the bar's cover hints too, where the TSX's goes with none (Deliberate deviations, aria.fm-i24e.33) |
| `imageCache.ts` | `art.go`, `frost.go`, `warm.go`, `imgproxy/direct.go` | ported. The hero warm's palette half waits on aria.fm-epux.10. Decoded bitmaps, which the browser owns and lets go for an `<img>`, are a cache here, least recently used first out and never what the frame in front draws (aria.fm-i24e.19.8); each call site asks for the URL its TSX does, and what is kept is the picture scaled to the box that draws it in the window's pixels, as a browser rasterizes an `<img>` (aria.fm-i24e.32, `artsize.go`): one cover per URL, the larger size serving both, decoded again a step larger when its box grows (a zoom step, another display). The room is twice the most a frame has drawn, between 16 and 64 MiB (32, then 64 while covers were kept whole, aria.fm-i24e.24). The covers' palettes are kept to 256 the same way |
| `inView.ts` | none | N/A: unused since 4abc0f2 (gap 3) |
| `legacy.ts` | `format.go`, `page_search_results.go` | ported where used; re-check once aria.fm-lf48.3.5 deletes it on the TS side |
| `libraryFilter.tsx` | `page_library.go`, `page_library_tabs.go` | ported |
| `librarySet.ts` | `libset.go` | ported |
| `logRejection.ts` | `logquiet.go` | ported |
| `menus/album.ts` | `component_menus.go` | ported; item-by-item check is aria.fm-cb0f.7 |
| `menus/artist.ts` | `component_menus.go` | ported; aria.fm-cb0f.7 |
| `menus/playlist.ts` | `component_menus.go` | ported; aria.fm-cb0f.7 |
| `menus/radio.ts` | `component_menus.go` | ported; aria.fm-cb0f.7 |
| `menus/track.ts` | `component_menus.go` | ported; aria.fm-cb0f.7 |
| `motion.ts` | `motion.go` | ported |
| `nav.tsx` | `nav.go` | ported; route check is aria.fm-cb0f.4 |
| `palette.ts` | `vibrant.go`, `albumpalette.go` | ported; scaling is bilinear where the browser canvas's is its own, so a cover can differ by a pixel's worth of color |
| `platform.ts` | `shortcuts.go`, `overlay_preferences.go` | ported (`runtime.GOOS`) |
| `playlistOps.tsx` | `overlay_playlist_ops.go` | ported |
| `playToggle.ts` | `component_playtoggle.go` | ported, vitest cases included |
| `plural.ts` | `format.go` | ported |
| `progressGlide.ts` | `component_bar.go`, `motion.go` | ported |
| `queueCount.ts` | `component_bar.go`, `panel_queue.go` | ported (aria.fm-bq4w) |
| `radioState.ts` | `shell.go`, `live.go` | ported (`radio:started` / `radio:stopped`) |
| `reachability.ts` | `reach.go` | ported |
| `releaseDate.ts` | `releasedate.go` | ported |
| `rpc.ts` | none | N/A: JSON-over-HTTP transport; the native app calls `app.App` directly |
| `savedTracksPager.ts` | `component_pager.go` | ported |
| `scroll.ts` | `page_library.go`, `page_album.go` | ported |
| `searchResults.ts` | `page_search_results.go` | ported |
| `shellRestart.ts` | `overlay_preferences_tabs.go`, `main.go` | ported |
| `shortcuts.ts` | `shortcuts.go`, `shell.go` | ported; binding check is aria.fm-cb0f.6 |
| `spotifyURL.ts` | `format.go` | ported |
| `theme/apply.ts` | `themepref.go`, `theme.go` | ported |
| `theme/catalog.ts` | `themecatalog.go` | ported |
| `theme/color.ts` | `themecolor.go` | ported |
| `theme/derive.ts` | `themederive.go` | ported |
| `theme/preference.ts` | `themepref.go` | ported |
| `theme/schema.ts` | `themedoc.go` | ported |
| `theme/tokens.ts` | `theme.go`, `themedoc.go` | ported |
| `theme/validate.ts` | `themevalidate.go` | ported |
| `useGlobalShortcuts.ts` | `shortcuts.go`, `shell.go` | ported |
| `userContext.ts` | `libset.go`, `page_library_tabs.go`, `component_menus.go` (`user:id`) | ported; a list that failed is asked for again by the next ensure (aria.fm-i24e.19.1), and the palette reads the same caches as the Library (aria.fm-i24e.19.28) |
| `useSavedTracksPager.ts` | `component_pager.go` | ported |
| `wsEvents.ts` | none | N/A: the WebSocket transport; events arrive through `emitter`. The `unauthorized` link status goes with apiCredential |
| `zoom.ts` | `zoom.go`, `uiprefs.go` | ported, persisted in ui.json (aria.fm-epux.12) |
| **types** | | |
| `types/spotify.ts` | `aria.fm/pkg/types` | N/A: the Go types are the source these mirrored |
| `types/ui.ts` | `shell.go`, `nav.go` | ported |

## electron/

| Source | Go | Status |
|---|---|---|
| `main.js`: window (1280×800, black background, macOS `titleBarStyle: 'hiddenInset'`) | `main.go`, `darwin.go` | ported. The hidden inset title bar was missed at first and found on the Mac: `TitleBarHiddenInset`, the brand bands' darwin `pt-10 pb-2`, and the bands as drag handles for the preload's 50px strip. Native adds a 360×480 minimum size the TS doesn't have |
| `main.js`: single-instance lock | `main.go` | ported (gap 4) |
| `main.js`: `window-all-closed` (quit, except on macOS, where the sidecar stays up and goes on playing) | `window.go` (`keepRunningWithoutWindows`) | ported (aria.fm-i24e.19.44): on macOS a listener for the last window closing keeps MyGo from quitting; elsewhere none is registered and closing the window quits. Not run on a Mac |
| `main.js`: `activate` (make a window when the Dock icon is clicked and none is open) | `window.go` (`frontWindow.raise`) | ported (aria.fm-i24e.19.44): a new window on the same shell; a minimized one is restored instead. Not run on a Mac |
| `main.js`: macOS app menu | `appmenu.go` | ported (gap 6) |
| `main.js`: `win:minimize` / `maximize` / `close` / `fullscreen` IPC | none | N/A: window controls for a custom title bar the renderer never grew; the native window has system decorations |
| `main.js`: `win:zoom` | `zoom.go` | ported (same steps, 0.8 to 1.5; the IPC's 0.5 to 3 clamp guarded a renderer call that no longer exists) |
| `main.js`: `app:restart` | `main.go`, `relaunch.go` (`mygo.App.Relaunch`; under an AppImage the quit sequence ends by starting `$APPIMAGE`, as Relaunch would start the old executable in the old mount, aria.fm-i24e.19.11) | ported |
| `main.js`: `openExternal` and `setWindowOpenHandler` | `ui.Link` in `overlay_preferences_tabs.go`, `overlay_whatsnew.go` | ported (the releases page, the repo and privacy links, the changelog) |
| `main.js`: Electron's `userData` (the Chromium profile: `Cache`, `Code Cache`, `GPUCache`, `Cookies`, `Partitions`, `Session Storage` and the rest; `sidecar.pid`; `aria-sidecar.log` and `crash.log` in the logs directory) | `electronprofile.go` | N/A to port: nothing reads it. It shares the directory with `settings.json` and `ui.json`, so the first native launch removes it once, by exact name and kind, and records that in `cutover.json` (aria.fm-i24e.19.45). `Local Storage` (the sidebar mode and zoom) goes too, with list version 2: not carried over, both start at their defaults (aria.fm-i24e.6) |
| The sidecar's own log on Windows (`cmd/aria-server/logging_windows.go`: `%LOCALAPPDATA%\aria.fm\logs\aria-server.log`, rotated to `.1`) | `electronprofile.go` (`electronElsewhere`) | N/A to port: the native app logs to `aria.log` in MyGo's logs directory on every system. The file sits in the cache directory, which the native app still uses, so the same one-time sweep removes the two names and the folder once it is empty, on Windows only (aria.fm-i24e.25) |
| `main.js`: `before-quit` → stop the server | `main.go` (`mygo.App.OnQuit(a.Shutdown)`) | ported |
| `api-credential.js` | none | N/A: no HTTP API |
| `navigation.js` | none | N/A: keeping the webview on origin; native has no webview |
| `preload.js` | `darwin.go` | the bridge itself is N/A; its darwin half (the `data-aria-shell` stamp and the drag strip) is ported |
| `server-bin.js` | none | N/A: no sidecar binary to find |
| `server-identity.js` | none | N/A: the HMAC proof that the loopback server is ours; there's no loopback server |
| `shell-guard.js` | none | N/A: same as above (aria.fm-9d8) |
| `sidecar-log.js` | `applog.go` | ported (gap 5); the 80-line tail for exit reports has no use without a supervisor. The tee: with stderr a pipe, a file or the journal, that still gets the log and any crash while `aria.log` gets everything (aria.fm-i24e.19.51); the cdylib's own lines reach only the file |
| `sidecar-reclaim.js` | none | N/A: no port to reclaim. The single-instance lock (gap 4) replaces it |
| The sidecar's macOS Now Playing and media keys (`cmd/aria-server`'s last line, `RunNowPlaying`, pumping its own run loop as a UI-element process) | `nowplaying.go`, `internal/nowplaying` | ported (aria.fm-i24e.19.12), on MyGo's `NowPlaying`: the same controls (play, pause, next, previous, the scrubber), title, artist, album, cover and position. Was missing: nothing called it. Not run on a Mac |
| `sidecar-supervisor.js` | none | N/A: no sidecar to respawn. A backend panic takes the whole process down instead; decide whether that needs anything beyond the log file |
| `build/icon.png`, `build/icon.icns` | `packaging/icon/icon.png`, `packaging/icon/icon.icns` (`icon` and `macos.icon` in `mygo.json`) | ported: the same two files, byte for byte |
| `build/icon.ico` | none | N/A as a file: mygo builds the Windows icon resource from `icon.png` |
| `build/aria-monogram.svg`, `build/aria-monogram-plate.svg` | none | N/A: the artwork the icons were exported from; nothing in a build read them. The in-app monogram is drawn by `stages.go` |
| `build/installer.nsh` (bring the installer and uninstaller to the front) | none | N/A: electron-builder's NSIS hooks. mygo writes its own installer script and has no hook for one; whether its windows open in front is not checked (needs Windows) |
| `package.json`: `appId`, `productName`, `copyright` | `mygo.json` (`identifier` `fm.aria.desktop`, `name`, `copyright`, `publisher`) | ported: the same identifier, on purpose (`packaging/README.md`, "Identifiers") |
| `package.json`: `files`, `asar`, `extraResources`, `x64ArchFiles`, `binaries` | none | N/A: packing the shell's scripts and shipping the sidecar beside it. One executable; the cdylib is embedded, or on Windows staged into `resources/windows-amd64` by `scripts/package-native.sh` |
| `package.json`: `linux` (targets, category, synopsis), `deb` (name, depends) | `mygo.json` (`linux`), `scripts/package-native.sh` | ported: tarball, AppImage and a deb named `aria-fm`; depends are GTK 3 and ALSA, the Chromium libraries gone. The desktop entry's `Keywords=` line is carried by every package: `package-native.sh` adds it to the tarball's and the AppImage's entry (aria.fm-i24e.19.51), and `cmd/finish-deb` copies it into the deb's, which mygo writes separately (aria.fm-i24e.25). The Electron deb's `postinst`/`postrm` (the `aria-shell` alternative, `chrome-sandbox`, the AppArmor profile) are N/A but for one thing: `packaging/deb/postinst` removes the `aria-shell` alternative their upgrade leaves dangling (aria.fm-i24e.25) |
| The packages' desktop ids: `aria-shell.desktop` in the deb (electron-builder, from the executable's name), `aria.desktop` in the tarball AUR and RPM install (`scripts/package-electron.sh`) | `mygo.json` (`slug`), `scripts/package-native.sh` | **differs**, on purpose: every native package installs one entry, `aria-fm.desktop`, the id the window, the program name and MPRIS carry (aria.fm-i24e.19.51). The old ids are not installed, so a launcher pinned on 0.8.x is dropped at the upgrade and the release notes say to pin again; keeping them as hidden entries was weighed and turned down (aria.fm-i24e.25; `packaging/README.md`, "Launcher pins"). The Flatpak's `fm.aria.Client.desktop` is unchanged |
| `package.json`: `nsis` (`perMachine`, choose the directory) | mygo's installer, `oldinstall.go` | **differs**: per user, into `%LOCALAPPDATA%\Programs\aria.fm`, no directory page (`packaging/README.md`, "Identifiers"). It does not replace or remove the per-machine install; the app finds that install's uninstall entry and says so once (aria.fm-i24e.11; `packaging/README.md`, "Windows: the per-machine Electron install") |
| `package.json`: `mac` (dmg and zip, arm64 and universal, hardened runtime, the music category) | `mygo.json` (`macos`), `scripts/package-native.sh` | ported: the same four artifacts under the same names |
| `package.json`: `scripts`, `devDependencies` | `Taskfile.yml` | N/A: Electron and electron-builder; the build is `go` and mygo |

## Scripted checks

The TSX these read was deleted in the cut-over (aria.fm-i24e.3). To rerun one, extract it from the last commit that had it: `git archive 0519d06 frontend/src | tar -x -C /tmp/aria-tsx`, then pass `/tmp/aria-tsx/frontend/src` in place of `../../frontend/src`.

| Check | Script | Result |
|---|---|---|
| Icons (aria.fm-cb0f.3) | `python3 tools/parity_icons.py ../../frontend/src` | 49 icons, all with a glyph and named in Go. Found: the five `Loader2` spinners were MyGo's spoked `ui.Spinner`, and the toast's spinner didn't turn; now `loaderSpin` everywhere |
| Routes (aria.fm-cb0f.4) | `python3 tools/parity_routes.py ../../frontend/src` | 8 kinds: six pages, and show/episode on DetailPlaceholder as in the TSX (nothing navigates to them). Found: the placeholder's copy and tracking differed; now word for word |
| Shortcuts (aria.fm-cb0f.6) | by hand, clause by clause against `useGlobalShortcuts.ts` (behavior, not a table) | Found and fixed: What's New didn't hold the keymap (palette chord, Alt+←, Escape); Ctrl/⌘+S failures toasted with a prefix instead of through runQuiet. Space ignoring key repeat (`e.repeat`) is `spaceLatch` (aria.fm-i24e.19.17): MyGo v0.7.3 gives a shortcut neither the repeat flag nor the key going up, so a repeat is told by when it comes. A press within 120ms of the last is dropped; one within 2s of the last is held back 120ms, dropped if a repeat follows it, and toggles otherwise. A keyboard repeating slower than 8 a second still toggles on each repeat. **Unverified on a real keyboard** |
| Menus (aria.fm-cb0f.7) | by hand, `lib/menus/*.ts` and every `build*Menu` call site against `component_menus.go` | Items, labels, checks, submenus, separators and failure prefixes match. Found and fixed: the album page's own menu showed "Go to radio" (its call site passes no `navRadio`); a row's and the palette's add-to-queue toasted "Added to queue", where App's `handleAddToQueue` is `runQuiet` and only the menu item confirms. Not portable: "Could not copy link" (the native clipboard write can't fail) |
| Backend calls and events (aria.fm-cb0f.5) | `python3 tools/parity_backend.py ../../frontend/src` | 60 calls, 13 event topics. Found and fixed: `connect:connected` wasn't handled, and the sidebar's cache readout was read once at boot; it now refreshes on session up, every 30s and when Preferences closes, as App.tsx does. Known: no `GetAlbums` batching |
| Copy (aria.fm-cb0f.2) | `python3 tools/parity_copy.py ../../frontend/src` (reviewed exceptions in `tools/parity_copy_ok.txt`) | 153 strings from JSX text, label attributes and toast calls, all in the Go. Found and fixed: the back bar's menu button had "Navigation" as its accessible name where BackBar says "Open navigation"; the palette lacked its dialog Description. Limit: strings built inside JS expressions aren't extracted |
| Vitest suites (aria.fm-cb0f.8) | `*_parity_test.go`, one per suite | 20 suites, about 230 cases ported, all passing, none skipped. N/A: apiCredential, wsEvents, devlog, shellRestart (transport and Electron bridges); a handful of React/DOM-only cases, each named in its file. Found and fixed: a zero-length track painted a full seek line (`seekFrac`); `artURL` picked images by order, not width; mod chords answered only the host's modifier where the TSX takes Ctrl or ⌘ everywhere; `plural` lacked its plural-form argument |
| Playwright specs (aria.fm-cb0f.9) | `*_e2e_test.go`, `coldload_test.go`, `wheelseek_test.go`, `whatsnew_authoring_test.go`, and the existing tests named below | See the map below. Found and fixed: the boot seed was a fresh Web API call that could overwrite a fresher event (now `CurrentPlaybackSnapshot`, never over an event); no wheel seek; the Preferences dialog had no accessible name |

### Playwright spec map

| Spec | Native |
|---|---|
| cold-load (3) | `TestColdLoadSeedsTheBar` |
| transport (6) | `TestTransportReachesTheBackend`, `TestTheBarFollowsTheBackend` |
| degraded (3) | `TestSessionDropsKeepTheLibrary` (terminal, blip), `TestAccountBlocked` |
| seek-focus (6) | `TestSeekClickSeeksOnce`, `TestSpacePausesWhateverWasClicked`, `TestSpacePausesAfterASeekDrag`, `TestSpacePausesWithTheSeekLineFocused`, `TestArrowOnTheFocusedSeekLineStepsOnce`. The focused line's 3px thickening isn't asserted (it's `FocusRing(false)` and the hover treatment) |
| progress-glide (14) | Behavior: `TestClockAbsorbsDriftAndSnapsOnASeek` and `glide_parity_test.go` (poll wins, track change, pause/resume), `TestWheelSeek`, `TestSeekDragOwnsTheBar` (vertical drag, held drag), `TestReducedMotionSeekLineSteps`, `TestSeekLineGlidesWithoutBuildingTheView` (moves every painted frame). N/A: sub-pixel transform strings, the dot not intercepting the grab (DOM layering), a lost `pointerup` (the tester can't lose one) |
| palette (4) | `TestPaletteOpensFromSidebarAndChord`, `TestPaletteSeeAllResults`, `TestPaletteEnterNavigatesCtrlEnterPlays`, Escape in `palette_test.go` |
| preferences (6) | `TestPreferencesScreenshots` (every tab), `TestPreferencesChordToggles`, `TestCacheTabAppliesAndClears`, `TestAutoplayAndNormalisation`, `TestClosingPreferencesRefreshesTheCacheReadout` (Escape), `TestSettingsPathStaysInsideTheDialog` |
| queue (3) | `TestQueuePanelOpens`, `TestQueuePanelCloses`, `TestQueueRowPlaysFromThere` |
| signout (4) | `TestSignOutConfirm`, `TestSignOutConfirmed` |
| whatsnew-modal (5) | `whatsnew_e2e_test.go` |
| whatsnew-authoring (2) | `TestEveryAuthoredReleaseRenders` |
| csp-nonce, csp-redirect, csp-sweep, harness, e2e-shell (17) | N/A: CSP, the fixture HTTP harness and the Electron shell have no native counterpart |

## Deliberate deviations

Behavior the native port does differently from the TSX on purpose, each decided by the user. Three more were found and ported as the TSX has them instead: Shift with a chord fires it (`pressed`), a theme picked in Preferences cross-fades (`themefade.go`), and the playlist menu's copy link turned out to match already (both build it from the id).

| Where | TSX | Native |
|---|---|---|
| Navigating while lyrics are open (**decided: native**) | Nothing closes lyrics: Ctrl/⌘+L, a palette pick or a link changes the page underneath and lyrics stay on top | `navigate` and `seedSearch` close lyrics, so the page you asked for shows |
| ←/→ seek (**decided: native**) | Steps 5s from the last polled `progress_ms` (up to 2s stale) | Steps from the interpolated position the seek line shows |
| macOS title band (**decided: native**) | `pt-10 pb-2` on the sidebar's band only: it grows to ~76px while the back bar stays 40, so their rules miss; collapsed, the lights overhang the 56px rail | One 52px title band whenever the lights show: expanded, the wordmark sits beside the lights and the back bar matches its height; collapsed, the band runs across the window with Back right of the lights and the rail below. Full screen is the usual h-10 (`darwin.go`) |
| Navigating to the page already in front (**decided: native**) | `navigate` pushes unconditionally: ten clicks on the playing artist while on that artist stack ten copies, each needing a Back | A no-op: no push, no slide (`nav.go`) |
| The window reopened from the Dock on macOS (**decided: native**, aria.fm-i24e.19.44) | `activate` calls `createWindow`, which loads the app afresh: Library, no page stack, panels closed | The new window draws the shell that was already running, so the page, the stack behind it and the queue panel are as they were when the window closed. Starting a fresh shell would mean re-seeding everything the first launch seeds |
| Preferences ▸ About (**decided: native**, aria.fm-i24e.19.52) | The list is Repository, License, Privacy. Third-party licenses reached a user as Electron's and Chromium's notice files in the package | A fourth row, "Third-party notices", opens the notices the executable carries (`notices.go`): no package had any, and a file beside the executable isn't somewhere every package's layout has |
| A detail page whose fetch fails while it holds a hint (**decided: native**, aria.fm-i24e.19.24) | The hinted header stays up over an empty list with no word of the failure: the error state sits behind `if (!album)` (`AlbumPage.tsx:192-216`, and the same in PlaylistPage and ArtistPage). A hint carrying a track total (every playlist hint does, `legacy.ts:221`) also starts the second fetch from row 0 before the first lands; the first landing then cancels it or overwrites it, and `restLoadedRef` keeps it from running again, so a playlist over 100 tracks opened from a card stops at 100 | The hint paints the header only while the fetch is out. A failed fetch shows "Couldn't load album" (playlist, artist) as it does with no hint, and the rows and the second fetch are the fetched entity's alone |
| Playback stopping out from under the app (**decided: native**) | No `player:stopped` handler; the backend's frozen-as-paused state (aria.fm-2ve) lands inside the 5s window `player:playing` opened and is ignored, so the bar keeps playing over silence | `player:stopped` is the player's own word, as paused: the bar freezes at once (`live.go`) |
| → or ← that opens or closes a context menu's submenu (**decided: native**, aria.fm-i24e.19.16) | The menu's keydown listener acts and lets the key go on to the global keymap, so the same press also seeks 5s | The menu takes the key and nothing seeks. An arrow the menu has no use for (no submenu on the active row, none open) still seeks, as in the TSX (`component_menu.go`) |
| "Add to playlist" with more playlists than the window is tall (**decided: native**, aria.fm-i24e.19.48) | The submenu hangs from its row and is as tall as its rows, so the playlists past the window's bottom edge can't be seen or chosen | The submenu is no taller than the window and scrolls (`component_menu.go`) |
| Liked Songs asking for its next page (**decided: native**, aria.fm-i24e.19.2) | Virtuoso's `endReached` is distinct on the row count and the data array (react-virtuoso 4.18.7, by reading): after a page fails nothing asks again until the list changes, scrolling away and back included, and a page that comes back empty under a larger total is a new array each time, so it is fetched in a loop | Asks once per arrival at the end: a failed page is asked for again when the end comes back into view, and an empty page is not asked for again while the end stays in view (`page_library.go`) |
| Signing out (**decided: native**, aria.fm-i24e.19.5) | The signed-in tree unmounts (the Library and its pager, Search, the page stack, the panels and dialogs) and `clearAccountProfile()` runs; what lives in modules survives a sign-out: the user id, the saved set, the whole-library lists, the entity cache, the nav stack, the queue count and the radio flag, so a second account inherits them | One reset on the frame the account is found signed out drops all of it with the rest (`session.go`) |
| An EQ change, then Preferences closed or another tab chosen inside the 250ms debounce (**decided: native**, aria.fm-i24e.19.42) | PlaybackTab cancels its pending save when it unmounts (`persistTimer`'s cleanup effect), and it unmounts on a tab change and on close: the change shows, never reaches `SetEQ`, and is gone at the next open | The save goes out: at once on a close, when the 250ms are up after a tab change (`overlay_preferences.go`, `overlay_preferences_tabs.go`) |
| The account-blocked prompt's hint (the product is aria.fm in anything a listener reads; aria.fm-i24e.19.50) | "…which is Premium-only — so aria can't stream on a Free account." (App.tsx:1180) | "…so aria.fm can't stream on a Free account." (`stages.go`) |
| The toast for a play sent while the device is briefly gone, `device_not_found` (the product's name, as above; aria.fm-i24e.22) | "…lost sight of aria for a moment — try again in a sec." (`lib/format.ts:25`) | "…lost sight of aria.fm for a moment — try again in a sec." (`format.go`) |
| The toast for a play sent before the device has registered, `no_active_device` (the product's name, as above; aria.fm-i24e.22) | "aria isn't showing up as a … device yet — give it a sec." (`lib/format.ts:28`) | "aria.fm isn't showing up as a … device yet — give it a sec." (`format.go`) |
| A second press of Space soon after the first (**decided: native**, aria.fm-i24e.19.17) | `e.repeat` tells a held key from a new press, so every press toggles at once | MyGo v0.7.3 gives a shortcut neither the repeat flag nor the key going up, so `spaceLatch` tells a repeat by timing: a press within 2s of the last one is held back 120ms (it may be a held key's first repeat) and toggles then; two presses under 120ms apart are one. A keyboard repeating slower than about 8 a second still toggles on each repeat, no worse than before (`shortcuts.go`) |
| The spinner of a play that failed (**decided: native**, aria.fm-i24e.19.47) | `pendingPlayUri` is cleared only by a playback transition or its 3s timer, so the row or Play button spins on for up to 3s beside the failure's toast | The failure clears it at once: the play is known not to be coming (`playURI`, `component_bar.go`) |
| The reconnect strip's countdown (**decided: native**, aria.fm-i24e.19.47) | `Countdown` starts from the payload's full `next_retry_in_ms` when it mounts, which is when the strip is revealed, 4s after the payload came: it reads 4s high | Counts down from when the payload arrived, so it reaches 0 as the retry happens (`retryCountdown`, `component_banner.go`; `TestBannerReconnecting` in `states_test.go`) |
| Ctrl/⌘+, while typing (**decided: native**, aria.fm-i24e.19.47) | The typing guard sits above this chord, alone of the five, so with a text field focused it does nothing | Opens Preferences wherever the focus is, as the other four chords do on both sides (`keymap`; `TestPreferencesChordWhileTyping`) |
| Space under the sign-out confirm and the credits modal (**decided: native**, aria.fm-i24e.19.47) | The window's keydown handler runs under the dialog: Space toggles playback while the dialog is up | The dialog is modal and Space is its focused button's; playback is left alone (`TestSpaceUnderTheSignOutConfirm`) |
| Escape on the credits modal (**decided: native**, aria.fm-i24e.19.47) | The modal's handler doesn't stop the event, so one press closes the modal and pops the page under it | Closes the modal only, as every other overlay's Escape does on both sides (aria.fm-df1h; `TestEscapeOnCreditsKeepsThePage`) |
| The covers a Library grid asks for (**decided: native**, aria.fm-i24e.24) | `Grid` (`EntityCards.tsx`) is a plain CSS grid, not a virtualized one: every card in the library is mounted, and its `<img>` has no `loading="lazy"`, so opening Albums, Artists or Playlists requests every cover there is (the browser decodes the ones it paints) | The grid is a windowed list (aria.fm-epux.4) and asks for the covers of the rows in view and of the two rows of overscan beyond them: 25 of a 120-album library at 1280×800, and the rest as they scroll in (`cardGrid`; `TestGridAsksOnlyForTheCoversOfTheRowsItShows`) |
| An EQ change, then the session ending inside the 250ms debounce (**decided: native**, aria.fm-i24e.24) | Signing out unmounts the signed-in tree, Preferences and its PlaybackTab with it, and the tab's cleanup cancels the pending save as it does on a close (`persistTimer`): the change shows, never reaches `SetEQ`, and is gone | The save goes out as the session ends, once, from the pane that held the change, by every way of signing out; nothing stays armed for the next account's Preferences (`resetSession`, `session.go`; `TestEQChangeIsSavedWhenTheSessionEnds`) |
| A palette row the arrows bring up at the bottom of the list (**decided: native**, aria.fm-i24e.23) | The "See all results" row is `sticky` over the last 41px of the list's scroller and cmdk scrolls the selected row only as far as the scroller's edge (`scrollIntoView({block:"nearest"})`), so the row comes to rest under the exit row with most of it hidden (CommandPalette.tsx:854; by reading, not run in a browser) | The exit row is inside the list's 52vh as the TSX's is, and the rows scroll in the room above it, so the selected row is shown whole (`overlay_palette.go`; `TestPaletteExitRowIsInsideTheLists52vh`) |
| Windows: starting while a 0.8.x Electron aria.fm is still running (**decided: native**, aria.fm-i24e.25) | Nothing of the kind: Electron's `requestSingleInstanceLock` is Chromium's process singleton on the profile and knows only other Electron instances, and the native app's lock is MyGo's socket, so after the Electron app's own update the installer's last page starts the native app beside it: two windows, two players, two Connect devices | `electronapp.go`: before the backend starts, the native app finds the process holding Chromium's singleton for its own config directory, checks it is the app the 0.8.x installer laid down (`aria.fm.exe` with `resources\aria-server.exe` beside it, and not itself), posts `WM_CLOSE` to its windows, on which the Electron shell stops its sidecar and quits, and waits up to 10s for it to exit. Nothing is killed; if it stays, the native app starts beside it as before and the profile sweep leaves the profile alone until a later launch. A new behavior with no TSX or Electron counterpart; untested on Windows |
| Linux: starting while a 0.8.x Electron aria.fm is still running (**decided: native**, aria.fm-i24e.31) | Nothing of the kind, as on Windows: the Electron AppImage left open when the native one is started, or the deb, AUR or RPM package upgraded under a running Electron app and `aria-fm` then launched, gave two windows, two players and two Connect devices. Only the profile sweep kept away (`SingletonLock`) | `electronapp_linux.go`, through the Windows hand-over's seam: before the backend starts, the native app reads the process `SingletonLock` in its config directory names (this host, alive, not itself), holds it by a pidfd, checks its `/proc/<pid>/exe` is `aria-shell` with `resources/aria-server` beside it on disk, or, where the upgrade removed both files, running as its child from that path, sends it SIGTERM through the pidfd, on which Electron quits as `app.quit()` does (`before-quit` stops the sidecar, `electron/main.js`), and waits up to 10s. Nothing is killed; a pid that passed to another program fails the check; if the old app stays, the native app starts beside it as before and the sweep leaves the profile for a later launch. macOS does nothing: the same bundle is replaced in place and opening it again raises the running app (`electronapp_other.go`). Run against a stand-in process on a real kernel; untested against Electron |
| Windows: the 0.8.x install left beside the native one (**decided: native**, aria.fm-i24e.11) | Nothing of the kind: an Electron update ran the same per-machine installer over the same folder, so there was never a second install to speak of | `oldinstall.go`: at startup the app reads the 0.8.x installer's uninstall entry under `HKEY_LOCAL_MACHINE` (the key electron-builder derives from the appId) and, if it is there, shows one notice that waits for the listener: the old version, by its number, is still installed, and Settings ▸ Apps removes it. Said once (`oldInstallNoticed` in `ui.json`). The app removes nothing itself, and the installer hook that would is written up and not shipped (`packaging/README.md`). A new behavior with no TSX or Electron counterpart; untested on Windows |
| ↑ or ↓ on the focused seek line (**decided: native**, aria.fm-i24e.33) | Chromium steps the range a second, the line shows the new place, and nothing seeks: the input's `onKeyUp` commits only ArrowLeft and ArrowRight, so the line shows a place playback never went to | ↑ and ↓ step the line as → and ← do and commit on going up the same way (`component_bar.go`), so what the line shows is where playback goes |
| An album menu's Go to artist from a Library card, an artist page's card or the bar's cover (**decided: native**, aria.fm-i24e.33) | Their callers pass a navArtist that only navigates (`LibraryGrids.tsx:95`, `ArtistPage.tsx:228`, `NowPlayingBar.tsx:407`), so the artist page opens on its whole skeleton until the fetch lands | It hints the artist as the album page's and the palette's menus do, so the page paints its header on its first frame (`component_menus.go`) |
| Preferences' tab strip below sm in a narrow or zoomed window (**decided: native**, aria.fm-i24e.33) | The dialog is `overflow-hidden` and the strip doesn't scroll: at 360 wide and 150% Account, Cache and About are off the dialog's edge with no way to reach them | The tabs scroll across inside the strip (a trackpad or Shift+wheel), close stays at its end, and the chosen tab is brought into view (`overlay_preferences.go`) |

## Beyond the TSX

Pages the 0.8.x app never had. Their source is a canvas the owner approved, not a TSX file, so they are checked against that canvas and tested on their own behavior.

| Page | Source | Built | Not built yet |
|---|---|---|---|
| Stats ▸ Overview (aria.fm-wl67.4) | The Stats canvas approved 2026-12-11: its Overview frame | `page_stats.go`, a third primary beside Library and Search. Period (4 weeks, 6 months, this year, all time), rank by plays or time, Play top N, five totals each against the range before (a total that did not move says nothing; the cards are one height at every period, five across where each has 160px, their numbers set smaller before they are cut: aria.fm-wl67.20), top artists, tracks and albums, plays by hour and by weekday, and each day of the period as a calendar (the row below). The empty log reads "Nothing here yet." as the first-day frame does | The Recap tab (wl67.9); the Custom period; "Show all N" on each list; the import card of the first-day frame (wl67.5) |
| Stats ▸ header (aria.fm-wl67.21) | The Library's header, on the owner's word of 2026-12-11; the canvas drew a 48px title, underlined tabs and a "Find" field | `statsFrame` in `page_stats.go`, around all three tabs. The title at the Library's size and place with Play top N beside it where the Library has Shuffle; the tabs are the Library's pills (`tabPill`) and the Recents field the Library's filter (`filterField`: "Filter history", `/` goes to it, Escape clears it at once). The header is outside what scrolls, so the period, the order, the tabs, the Recap's stepper and the filter are in reach from anywhere down the page, and changing the period or the order leaves the page where it was read to. Every control in it is 36 high; the tabs stand in one place on all three tabs | A line under the title, where the Library has its count |
| Stats ▸ day calendar and a day's page (aria.fm-wl67.22) | The Calendar frame the owner approved on 2026-12-11, which replaced the Overview frame's unlabeled squares | `page_stats_calendar.go`: the Overview's "Each day" card. Weeks run Monday to Sunday under their weekdays; every day carries its date and is a button 44px high or more. A period of five weeks or less shows all its days, with the days of those weeks outside it outlined; a longer one shows a month at a time, stepped no further back than the period reaches and no further on than this month. Where a day is 46px wide or more its date is in its corner, the month is written on its first day and the weekdays are spelled; narrower, the date is centered under the weekday's first letter. The card is one height whatever it shows. It stands beside the two bar charts from 768, and under them below that. `page_stats_day.go`: a day opens as a detail page (`stats-day`), so the bar has Back and Back returns to the Overview as it was left. The page has the day's name over its plays and time, the plays that count newest first as Recents rows (with "Remove from history"), a step to the day before (while anything was played before it) and after (up to today), and "Play the day", which plays the list from its top. Its header stays while the list scrolls. The name is never cut: beside the controls where it fits, over them where not, smaller on the narrowest windows | The frame put the month's steps beside the card's title; they have a row of their own, as the title had no room left on a card 340px wide. The frame's 44px squares are taller where a period shows five weeks or fewer, so the card keeps its height. The frame's back bar read "Stats"; the app's own reads "Back" |
| Stats ▸ Recents (aria.fm-wl67.7) | The same canvas: its Recents frame | `page_stats_recents.go`, behind the tab strip the Overview now has too. The plays newest first under their days, each day with its count and time; a row has when it began, the track and where it was played from, plays itself and what follows, and its menu is the track's with "Remove from history". The filter narrows by song, artist or album. **Cut by the owner on 2026-12-11:** the frame's two right-hand columns, how the play ended ("Skipped at 0:12", "Outside aria.fm") and time heard over length. With them gone the feed lists only the plays that count (30 seconds or more), so a day's rows are the plays its heading counts, and the footnote keeps its last sentence only | "Jump to a date" (it and the Custom period need a date picker the canvas does not draw) |
| Stats ▸ Recap (aria.fm-wl67.9) | The same canvas: its Recap frame | `page_stats_recap.go`, the third tab. One week, month or year, stepped back as far as the oldest play and no further than the running one. A sentence made only of what was counted (the period, its listening time and tracks, its busiest weekday, its top artist, "again" when the compared range had the same one); four totals, the first two against the period before and the other two with what was played for the first time; the top artist, track and album with their plays and time; listening time day by day, or month by month for a year; the artists that were new. A period still running is set against as much of the one before as has passed of it ("vs this point in November"), not the whole of it. The play button reads "Play top N", as the Overview's does, where the frame had "Play this week", which is wrong for any week but this one. **Cut by the owner on 2026-12-11:** the frame's "Only aria.fm knows" card (songs finished, skipped fastest, longest sitting, played from), and with it "finished N times" under the top track and the frame's sentences about finishing songs; the chart has the row | Nothing of the frame is left unbuilt. The frame's lead sentences that claim more than is counted ("than usual", "your biggest month since March", "overtaking … in the last week") are not written |
| Stats ▸ your plays on artist and album pages (aria.fm-wl67.8) | The Elsewhere frame of the Stats canvas approved 2026-12-11: its artist page. The album page takes the same line and counts, which the frame does not draw | `own_plays.go`. Under an artist's or an album's name, one line of the listener's own plays of it: plays, the time they lasted in the Stats page's words ("70 h 18 min", where the frame wrote "73 hours"), "your #N this year" down to the hundredth place, and "first played Mon YYYY". A line too long for its room loses its last parts whole. Each track the page lists has its count before its length. Never played is blank, for the line and for a row, and both have their room from the first frame, so nothing moves when the plays are read; a history that cannot be read leaves the pages as they were. "See in Stats" pushes the Stats page with Recents narrowed to the name, so Back returns; the frame gave the link no destination. The plays are read again each time a page is opened or come back to, the numbers in hand standing meanwhile (`renew` in `load.go`). Not built from the bead's wider list, none of it drawn: a sparkline, the listener's own top five by an artist, counts on Library, Search and queue rows | `own_plays_test.go`; `internal/history/own_test.go` |
| Stats ▸ choosing dates (aria.fm-wl67.18) | The Dates frame of the Stats canvas approved 2026-12-11: its panels A, B and C | `component_datepicker.go`, one calendar opened under the control that asked: the day calendar's month, steps and 44px squares, Monday first, days after today and before the first play outlined and not pressable (`StatsFirstPlay`). The Overview's fifth period, "Custom", takes two days and Show, then reads as the period ("Dec 2 – Dec 9") and is compared with as many days before; Recents' "Jump to a date" takes one day, then reads "From Dec 5" with "Back to now" beside it. Departures: under 640 the fifth period stands in a group of its own beside the four, because five do not fit a 340px page and a period's name fits less; the way to a date stands right of the filter as drawn, so the filter gives it room that the Library's filter has to itself | `component_datepicker_test.go` |
| Preferences ▸ History (aria.fm-wl67.10) | The Elsewhere frame of the Stats canvas approved 2026-12-11: its "In Preferences" rows | `overlay_preferences_history.go`, a tab of its own between Playback and Account. "Keep my listening history" is the switch over recording, in the frame's words; off stops recording and keeps what is there. "Export" asks the system where the file goes, offered as `aria.fm-history-<date>.csv`, and writes every play: CSV by that name, JSON Lines (which Import reads back) under any other; the row is not drawn where there is no dialog to ask. "Delete history" removes all of aria.fm's copy after an inline question that says how many plays go, counted each time it is put, the Cache tab's Confirm and Cancel; what the pages had read of the history is dropped with it. With nothing recorded the line reads "The listening history is empty." and offers only Close. Differs from the frame: Delete is all or nothing, so its line no longer offers "a range of dates" (that waits on a date picker, not yet drawn); the music service is not named ("the record your music service keeps"); and there is no Import row until an import exists (aria.fm-wl67.5) | `overlay_preferences_history_test.go`; `app/history_manage_test.go` |
| Preferences ▸ History ▸ delete a range (aria.fm-wl67.24) | The Dates frame of the Stats canvas approved 2026-12-11: its panel D | `historyDelete` in `overlay_preferences_history.go`. The Delete row's question chooses "All of it" or "A range of dates"; a range is a button naming its days that opens the calendar that chooses dates everywhere, both days included, and the question waits for them. The red button says how many plays go ("Delete 212 plays"), counted over the bounds the delete uses (`HistoryCountBetween`, `DeleteHistoryBetween`), plays of any length. A range nothing was played in says so and offers no button. The question starts over, at all of it, each time Delete is pressed | `overlay_preferences_history_test.go` |
| Volume by keyboard (aria.fm-0hrx.3) | The desktop client's Ctrl/⌘+↑ and Ctrl/⌘+↓ (parity ledger PB-14); the 0.8.x app had neither | `shortcuts.go` keymap: either chord moves the volume one wheel notch (5), clamped to 0..100, sent at once and only when it moved. It answers over Preferences and the queue, not while the palette has the keyboard or signed out, and a focused slider or text field keeps its own arrows. Not rows of the `shortcuts` table, which stays the 0.8.x app's SHORTCUTS | `volumekeys_test.go` |
