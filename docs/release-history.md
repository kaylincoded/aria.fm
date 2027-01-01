# Release history

Every aria.fm version, newest first. Per-tag notes with the bead ids behind each
change live in [`docs/releases/`](releases/); this file is the short form.

## 0.12.7 — the sidebar holds still

The sidebar's icons no longer move when you open or close it, and its rows sit closer together. Tooltips no longer pop up right after a click. The window moves to MyGo v1.0.0-beta.20.

## 0.12.6 — Now playing waits for the music

The Now playing panel no longer opens by itself when aria.fm starts, with nothing playing and nothing to show. It opens from its button, or when a song starts if that's turned on in Preferences.

## 0.12.5 — color from the cover, and aria.fm in light

The window takes its colors from the artwork of what's playing, in aria.fm's own themes, and fades from one song's to the next. aria.fm has a light theme of its own. The songs you've queued can be reordered, removed and cleared. Songs played before start sooner, and a fast run of skips shows each song at once without loading every one. Preferences ▸ What's new lists every release's notes, and What's New covers the versions an update skips. `-profile NAME` runs a second, separate aria.fm with its own account. On Linux, Soloist's setup gets past the ufw firewall and the player bar fits in small tiles. Also: the player bar names the song you hear and its clock waits for the sound, and lyrics that fail to load are tried again.

## 0.12.1 — names you can read, and a Linux blur fix

In the queue and Now playing panels, resting on a song's name shows all of it, and resting on an artist shows everyone on the song. On Linux with the Hyprland window manager and GTK 4.24, aria.fm's window gets the background blur your other windows have, instead of showing the desktop through it sharp.

## 0.12.0 — podcasts, and the listening you did before

Podcasts arrive: search, follow, save episodes, and pick each one up where you left it, with 15-second skips in the player, a page for every podcast and episode, and a Podcasts tab in the Library once one is followed. Stats can import the Extended streaming history Spotify sends you, years of it, and it stays on your computer. Artist pages gain an About tab with the biography, top cities and links, and show followers beside monthly listeners. Library tabs can be hidden in Preferences, and a Spotify link pasted into search opens its page. Playing right after opening aria.fm no longer fails while it's still connecting, a song just liked shows at the top of Liked Songs, times over an hour count the hours, and side panels no longer cover the seek handle. From MyGo, the toolkit aria.fm's window is built with: on Linux, no more crash on launch on some computers with both AMD and NVIDIA graphics, a window that always shows with Intel graphics where it might not have, and clicks that respond on scaled X11 screens; on macOS, full speed on a second display that's faster than the main one, and no freeze while resizing. Undoing a search updates its results as well as the text. Also: input methods on Linux keep working after switching windows, screen readers on Windows say where you are when you switch back and can set sliders to an exact value, and the focus outline hides while another window is in use

## 0.11.0 — anyone with Premium can sign in

Anyone with Spotify Premium can sign in, using a Client ID they make themselves; aria.fm shows each step. Accounts that Spotify blocks from playing music in aria.fm can set up Soloist, Spotify's own player, and control it from aria.fm. The library updates as soon as something is saved. aria.fm sends Spotify far fewer requests, and music keeps working if the limit is hit. Also: autoplay songs resume properly after a lost connection, Free accounts are told they need Premium, sign-in can be canceled, Preferences stays open if you just miss a switch, and the playing song's title is easier to read

## 0.10.0 — stats, a remote, and a lot of polish

A big release. Stats arrive, built on a play log kept on your computer: an Overview of any period, Recents, a Recap, a calendar where each day opens as a page, Stats pages for every artist and genre, and full rankings; Preferences ▸ History turns the log off, exports it as CSV or JSON lines, and deletes a range of dates. While another device on the account is playing, aria.fm is its remote: plays, the transport, seeking, the queue and the volume go there. A devices panel moves the sound, and a Now playing panel holds the lyrics, the artist, credits, what plays next and what autoplay is based on; side panels dock beside the page where it fits. Report a problem sends a bug report from inside the app, anonymous unless you add an email, with an opt-in screenshot, scrubbed log and now-playing. The queue is in three parts and takes whole albums and playlists; removing from the library offers Undo; Playback gains a volume level, mono audio, an explicit-content switch and saved equalizer curves; the speaker mutes; the duration shows time left. For keyboard and screen-reader users, track lists are one Tab stop with arrow keys and Shift+F10, dialogs keep the keyboard, and the volume answers Ctrl+Up and Ctrl+Down. Also: a song that won't load is named and two in a row pause, a song never actually played isn't counted, toasts and dialogs stack in order, durations draw in their monospace face again, and pages say why they can't be shown

## 0.9.1 — lists play again

Spotify began turning down a list of songs sent to its player as a play request, so clicking a song or the Play button under Popular on an artist page did nothing and Start radio failed. aria.fm now hands a list straight to its player (librespot-ffi 0.1.12), which builds it on this device without asking Spotify to look it up; that covers radio, autoplay, library and queue plays too, and the Popular Play button plays the artist the way Spotify's own apps do. Where a list still can't be played, the song you clicked plays in its album. The radio page now lists songs in the order they play, where before it showed a second, differently ordered fetch of the station and Next seemed to skip rows. A song that won't start no longer tells you to sign in again

## 0.9.0 — all systems Go

aria.fm is rebuilt as one native Go program: the Electron shell and the local server it talked to are gone, the interface is drawn natively, and the only code that isn't Go is the playback engine, librespot, reached through librespot-ffi. The features are the ones 0.8.2 had. The first launch deletes the old version's browser profile by exact name, around a gigabyte on a long-used install, and keeps `settings.json`; the sidebar mode and zoom start at their defaults. A connection to Spotify lost while nothing is playing is now noticed within a second and reconnected, rather than failing the next play (librespot-ffi 0.1.11). Every Linux package installs one launcher, `aria-fm.desktop`, so a dock or panel pin from the old version has to be made again. An AppImage up to 0.8.2 can't update itself to this one, so it is replaced by hand. On Windows the new version installs per user beside the old one, which stays until it's uninstalled from Settings ▸ Apps

## 0.8.2 — a beta channel

Preferences ▸ General has an Update channel, Stable or Beta. Beta gets new versions early, while they're still being tested; going back to Stable keeps the version you have until a newer release, so nothing is downgraded. A package manager's install can't follow that setting, so the row says who installed it instead and, on the AUR, shows the command that swaps in the beta package. The update check also stopped missing a stable fix published just before a beta: it read only the newest release, and now reads the last twenty and picks by version

## 0.8.1 — locked down, and Liked Songs that stop skipping

a security pass: the local server answered any program running as you, because a request without an `Origin` header passed the check, so every `/api` call and the event socket now need a credential minted for that launch and given only to the app's own window. Links can no longer open new app windows or navigate one away to a remote page; `https` goes to your browser and anything else is refused. The bundled playback library is compared with the copy built into the app before a cached file is reused, and builds pin each library artifact by `sha256` rather than trusting whatever the registry serves under a version. Unliking a song made scrolling Liked Songs skip one track per song removed, because the paging cursor stayed put while Spotify moved the rest of the list up. Also: no focus ring on the volume slider after holding Super for a workspace switch, the log stops printing "couldn't load context info" twice per play (librespot-ffi 0.1.9), and twenty-nine silent background reads now log when they fail

## 0.8.0 — ten themes, and a recolour that fades

a theme engine: Preferences ▸ Appearance offers Catppuccin Mocha, Dracula, Everforest, Gruvbox Dark, Kanagawa, Nord, One Dark, Rosé Pine, Solarized Dark and Tokyo Night alongside aria.fm's own, and the whole app takes the one you pick rather than just the accent. Each theme supplies its ground, text and accent and the relationships between them are derived, because measurement said shipping an upstream ramp wholesale would give you a differently-proportioned aria.fm rather than that theme — Catppuccin's surfaces sit 1.3–2.5 apart where aria.fm's sit 1.1–1.3 apart, since an editor wants its panels to read as separate objects and these are meant to almost disappear. Every anchor is read from the upstream palette file and carries the file and field it came from; `docs/THEME-CREDITS.md` is generated from those citations and CI refuses a theme added without one. No built-in ships unreadable: every piece of text clears WCAG AA against its ground and the surface ramp has to move away from that ground in order. The recolour crossfades in a single pass where the browser supports it. All ten are dark — the light half waits on light mode proper, which needs the scrims and shadows to change polarity and not just the colours. Also: song names are links into their album, landing on the track you clicked; changing library tab returns you to the top; album cards hover the same way in the library and on an artist page; and pressing a button stops shrinking the target out from under the cursor

## 0.7.7 — credits, and playback that keeps its place

view credits: right-click any track — in a list, in the command palette, or on the title in the player bar — and the performers, writers and producers open with the label underneath, the same credits the Spotify client shows. A track Spotify has nothing for says so plainly rather than looking like a failed load. Pressing play stopped rewinding: when playback had stopped on its own, resuming restarted from a position that could be most of a second behind where it really got to, and it now resumes from the player's own reading rather than the last thing the cloud reported. Play and pause stopped fighting each other — overlapping requests meant whichever finished last won, so a double tap could leave the button showing one thing and the music doing another. Album pages show the full release date, to the day when Spotify knows the day and no further when it doesn't. And seven places that said "1 tracks" count and label correctly

## 0.7.6 — volume normalisation, and outages you can see

volume normalisation (Preferences ▸ Playback, off by default): loud masters arrived at full scale and clipped before the volume control could touch them, because aria.fm pins the Spotify-side volume to maximum and attenuates locally, leaving no headroom for the overshoot lossy decoding routinely produces. Normalisation evens out loudness between tracks and buys that headroom back. Normalisation and Autoplay both used to be fixed into the audio session at build time, so changing either tore the session down — the music stopped and the Connect device disappeared and came back for a setting that says nothing about the current track; both now apply to the track already playing. An outage is visible: the app could sit with a healthy interface and a progress bar counting up while nothing had reached Spotify for minutes, so backend reachability is tracked separately from whether the playback session is up — five real outages showed those come apart by minutes — and the clock stops advancing from the last thing anyone knew. The progress bar glides, reading a clock every frame instead of stepping four times a second with a larger correction every two, and so does the dot you drag. Also: a pause followed by a different track no longer crackles (the Linux path held up to 23ms of pre-pause audio and wrote it in front of the new track), the second Spotify consent is asked for once rather than every launch, and a build stops embedding the previous build's interface

## 0.7.5 — macOS stops being the platform with caveats

macOS stops being the platform with caveats. Every mac build before this one was ad-hoc signed — no Developer ID, no team identifier — which is why macOS refused to open it; the dmgs and the app inside them are now signed, notarized by Apple and stapled, so the first launch works offline. macOS also had no in-place update at all: a dmg is read-only, so there was nothing to apply, and the app honestly said it couldn't update itself. Releases now publish a zip of the .app alongside the dmg, and an update swaps the whole bundle and restarts into it — verified twice, because a correctly signed archive of a wrongly signed app passes the archive check and fails the unpacked one. A release candidate compared as newer than the release it precedes with its pre-release part discarded, so tagging `0.7.5-rc1` would have offered it to every install; candidates now only reach people already running one. The Content-Security-Policy that shipped report-only in 0.7.4 reported nothing across seventeen surfaces and now blocks, and the shell requires the process answering on its local port to prove it is the sidecar aria.fm started before anything is rendered. Cover art accumulated with nothing to trim it — 634 MB after two months, 40 MB of it filesystem overhead from a sidecar file stored next to every image — so the sidecar is gone and the cache is capped and trimmed oldest-first; Preferences was counting only cached audio, so both the size it showed and the "Clear cache" it ran left most of the cache behind. Library reads issued one database write per row before the read could return, serially: a warm fifty-track read went from 431µs to 128µs. Also: Spotify's `Retry-After` is honored instead of retried through, and a keychain that can't be unlocked means signed out rather than a refusal to start

## 0.7.4 — the fixes 0.7.3 needed, and the machinery to notice next time

the fixes 0.7.3 needed, and the machinery to notice next time. Add to queue had been silently dead since 0.7.3: the queue work removed the method the button calls and left the caller in place, and routes here are generated by reflection over the app's exported methods, so deleting one deletes an HTTP endpoint with no compile error on either side of the wire. A blank access token with an unexpired-looking expiry passed the freshness check and sent a run of bearer-less requests that reads as being signed out — the fix had existed since July on a branch that never merged. The player bar was missing until something changed, because playback state is only broadcast on a difference and opening the app between two of them told the front end nothing. MPRIS volume snapped back after two seconds, which was the poll interval: the write always worked, and the publish was echoing Spotify's cloud-side volume, which the session pins to maximum. A connection wobble emptied the library and lost your scroll, because the explanation replaced the view rather than covering it. And the updater told every Mac it was up to date while newer releases sat published — it matched Go's name for the platform against names the release has never used, and no-match and nothing-newer were the same answer. Underneath: a Content-Security-Policy in report-only, which found and fixed one real violation; a front end that has tests for the first time; a pipeline that fails on a front-end call to a method that does not exist, a WebSocket message nobody sends, coverage falling, or a test committed skipped; a reconnect schedule proven end to end rather than assumed; and releases that sign every published file from a list read off the registry, carrying a signed manifest of what each artifact is

## 0.7.3 — display scaling and a queue that works before you press play

the whole app scales: Ctrl/⌘ with `+`, `−` and `0`, or a Display scale row in Preferences with a Reset that shows only off-default (Electron nulls the application menu on Linux/Windows, which is where Chromium's zoom accelerators come from, so they had been dead in the shell); real shell zoom rather than a CSS transform, so vh-sized surfaces keep meaning the window, and per machine rather than per account. Queuing a track with nothing playing used to lose it — Spotify's queue belongs to an active session, so the add is answered 200 and dropped — aria.fm parks those adds itself and hands them over in order once a session exists; queue rows are playable and start the queue from that point; the player bar stops disappearing when nothing is loaded, becoming a 40px status strip that grows into the full player as one surface rather than swapping for it, with a queue count on the button in both. Play after the queue ran out did nothing (librespot stops with nothing loaded while the cloud still names a track) and the finished queue came back in full on the way out; the sidebar's Library row stops wearing the selected fill on album and artist pages, and controls answer a press; autoplay is a setting now (Preferences ▸ Playback, backed by a new `lrs_set_autoplay` in librespot-ffi 0.1.6) so an album can end where it ends, and pressing Next off the end lands where letting the last track play out lands — with the tracks Spotify had already queued, in that order; a finished list stops coming back (skip recovery replaying the last track, resume restarting the cloud's cursor reset, the cloud reporting a finished track as playing for a poll or two, and the panel serving the list you just heard); playing a queue row keeps the album it came from, so the last visible row of a 199-track album no longer plays one song and stops; and Ctrl+A stops selecting the whole interface when the command palette is left blurred by a workspace switch

## 0.7.2 — sign-in, designed like the rest of the app

sign-in is designed like the rest of the app: a full-surface stage with the wordmark on the sidebar's own band geometry, so the sidebar unfolds beneath a mark that hasn't moved; the headline as the subject rather than an icon over a centered column; the app monogram as cropped ground, tracked tighter than the icon because optical spacing doesn't scale. It replaces an `EmptyState` — the "no search results" component — inside a live shell whose sidebar was drawn but unusable, and names the Premium requirement before a login, a captcha and an emailed code discover it; lyrics gets a close button and answers Escape, where the only exit had been a player-bar toggle that doesn't announce it's on; Preferences rail tabs fill the rail instead of centering at their own widths, which left every tab icon on a different axis

## 0.7.1 — artist and album pages settle in

artist and album pages settle in rather than snap: sections rise top-down, cover art fades in, and the hero dissolves from one artist to the next instead of cutting; the frosted track panel no longer costs a full-window Gaussian on every frame (the blur is a cached 320px rendition served by the image proxy); jumping to a track no longer leaves every page — artist and Library included — wedged scrolled at the top until a restart; monthly listeners are served stale-while-revalidate so genres show with the artist's name and the count joins when it lands; the card cross-fade stops flashing dark at its midpoint, and the backdrop stops stepping brighter after a dissolve; "Fans also like" no longer renders first and gets shoved down as the network sections land; the command palette stops logging an accessibility error on every open; `cmd/frost-probe` writes the proxy's frost rendition for a local file

## 0.7.0 — an interface that fits any window

the interface fits any window size: a three-state sidebar (labeled / 56px icon rail / off-canvas below a new `xs` 520px breakpoint, with collapse as a persisted preference), a single-row player bar with the seek hairline on its top edge, top-bar search on phone widths, a `⋯` sheet that relocates rather than removes controls in the narrow player, tighter rows and detail pages that stop assuming a desktop; right-click context menus on command-palette rows; toasts about things that happened while you were away wait until you're back; sign-out confirms first; a sidecar restart keeps scroll position / tab / filter instead of reloading; equalizer presets are headroom-trimmed so they can't clip; player 404s during a dealer reconnect retry instead of reporting "doesn't seem to exist on Spotify"; backend errors carry a structured status; hero text stays legible over light cover art; `scripts/netcut.sh` simulates a Spotify outage for testing

## 0.6.7 — the 10-band equalizer

10-band parametric equalizer (RBJ peaking-biquad cascade on the local s16le write path, nine presets, Settings ▸ Playback); the Electron shell restarts a dead `aria-server` in about a second instead of leaving a window where every call fails with "Failed to fetch", and captures the sidecar's stdout/stderr so crashes are diagnosable; the sidecar's stdin watchdog no longer exits on a transient pipe error; AppImage self-update works (`pickAsset` never matched the GOARCH-named AppImage assets); `scripts/publish-copr.sh` makes COPR publishing one command; the darwin cdylib fetch no longer dies on a SIGPIPE'd `head`

## 0.6.6 — stable radio pages, and What's New

radio pages are cached and stable (`GetStation` resolves a 100-track snapshot once per seed and serves it from memory, so revisiting is a map hit and the playing track stays highlighted where it sits); a What's New modal on first launch after an update, fed by YAML front-matter in `docs/releases/<tag>.md` embedded at build time; librespot session reconnects after Spotify stopped accepting third-party OAuth tokens on login5 (the AP-bound credential is re-exchanged); AUR builds for aarch64 and a Fedora COPR (`cmdly/aria-fm`) with a dual-arch SRPM

## 0.6.5 — Flatpak, RPM, and Linux aarch64

Flatpak and RPM packaging plus Linux aarch64 releases. The flatpak (`fm.aria.Client`) runs Chromium's sandbox through zypak rather than a setuid `chrome-sandbox`, and needs `--talk-name=org.freedesktop.secrets` (keyring), `--share=network` (the OAuth callback binds `127.0.0.1:8888` while the browser opens on the host) and `--socket=pulseaudio` (the sidecar speaks ALSA and resolves through the runtime's pulse plugin). The RPM repacks the release tarball for COPR, with stripping disabled — stripped Electron binaries do not start — and rpm's ELF scanner excluded from `/opt/aria.fm` so the bundled `libEGL`/`libffmpeg`/`libvulkan` are neither advertised as system libraries nor demanded as dependencies. `build:linux-arm64` cross-builds the aarch64 tarball and AppImage on the x86 runner, since the cgo-free sidecar needs only `GOOS`/`GOARCH`. Also fixes a startup failure on any session without an OS keyring (minimal WM, container, or a flatpak without the secrets permission), where a non-"not found" keyring error killed the sidecar before it bound its port

## 0.6.4 — radio stations, and macOS Now Playing

radio + macOS Now Playing: Start radio / Go to radio on any track, album, artist, or playlist. Stations resolve through Spotify's autoplay engine via a new `lrs_get_autoplay_context` in librespot-ffi 0.1.3 — a station's tracks are generated on demand rather than stored as a playlist, so the typed autoplay call is the only way to reach them — then play endlessly, topping the queue up as it drains with cross-page de-duplication. Go to radio opens the station as a browse page seeded with the entity's artwork; the Play button follows the order shown; viewing the station that's playing shows its live queue with the current track highlighted, and a now-playing RADIO badge links back to it. A track with no station of its own falls back to its primary artist's radio. macOS also gains a real Now Playing widget and media-key controls (`MPNowPlayingInfoCenter` / `MPRemoteCommandCenter`), a BackBar that stays clickable inside the titlebar drag strip, and a re-encoded app icon that renders above 128px

## 0.6.3 — artist-page album cards

wire the album-card context menu on the artist page (right-clicking those cards did nothing before)

## 0.6.2 — hotkey hints

hotkey-hint fix (ignore the Super modifier while a hint-hold is active) plus a first pass of perf quick wins

## 0.6.1 — library search

library-search fix: fold precomposed Latin letters so an accented title matches an unaccented query and vice-versa

## 0.6.0 — palette-first search, and macOS arm64 + universal dmgs

palette-first search + account gating: the command palette becomes the primary search-and-act surface, with a live "In your library" group and a fast library filter; a pre-flight account check turns a Spotify Free login into a clear block screen instead of a mid-session librespot crash; a sidecar stdin-EOF watchdog so `aria-server` exits with the shell that spawned it; macOS gains arm64 + universal dmgs, built first on hosted mac CI and then cross-compiled from Linux via osxcross

## 0.5.8 — AppImage launch and multi-device fixes

desktop launch + multi-device fixes: AppImages now ship electron-builder's modern fuse3 runtime (`toolsets.appimage`), so they launch on distros that carry only libfuse3 — Arch/CachyOS ship no libfuse2, and the old AppImageKit runtime couldn't mount itself, so nothing opened; the Electron shell reclaims an orphaned sidecar still holding port 34115 after an unclean exit (crash / OOM / SIGKILL) — it identifies the port's owner and kills it only when the executable is our own `aria-server` (safe under the single-instance lock), so a fresh sidecar binds instead of the app failing closed with "background service could not be started"; and two aria.fm installs on one Spotify account stop colliding onto a single Connect device — the device name is qualified with the machine's hostname (`aria.fm (hostname)`), since librespot derives the Connect id from the name, so each install shows and resolves as its own device (previously the second machine could latch onto the first's id and control it instead of playing locally); relatedly the now-playing bar surfaces only playback that is actually on this machine — a different active device (another aria.fm install, a phone) no longer advances a silent progress bar here

## 0.5.7 — macOS beta (Intel)

macOS beta (Intel): darwin graduates from override-only dev platform to a shipped build — the librespot dylib rides the same go:embed+extract path as linux (extraction by our own process carries no quarantine xattr, so dlopen never trips Gatekeeper library validation), audio runs on CoreAudio via oto, credentials land in the macOS Keychain, and the shell gets a real mac app menu (About panel says Cmdly/MIT/aria.fm, Cmd-Q and clipboard accelerators work), traffic-light headroom above the wordmark, and dock-reopen that reconnects to the live sidecar instead of a dead window; mpris is honestly stubbed on darwin (no session D-Bus) pending `MPNowPlayingInfoCenter`; CI now cross-compile-gates darwin amd64+arm64 (and cargo-checks both apple targets in librespot-ffi) on every push, and a scripted VM smoke gate (`scripts/vm-mac-test.sh`) covers loader/FFI/boot/audio/packaging per release; the dmg is unsigned (Settings → Privacy & Security → "Open Anyway") and x86_64 — native on Intel, Rosetta 2 on Apple Silicon, arm64-native deferred until real-hardware validation; also: right-clicking the playback-bar title tracks the context menu correctly, and the dev sidecar spawns from the repo root

## 0.5.6 — supply-chain and startup hardening

supply-chain + startup hardening, and an instant hero: the librespot loader no longer walks the filesystem for a sibling dev checkout — it loads only the pinned embedded cdylib (or an explicit `ARIA_LIBRESPOT_FFI` override), after a stale AVX-512 dev build silently shadowed the shipped lib and SIGILL'd startup on a non-AVX-512 CPU; that incident also bought three ISA gates (librespot-ffi pins a baseline rustup toolchain and refuses to publish artifacts with AVX-512 instructions, and aria's fetch script refuses to embed them) plus a packaged-asar completeness check in CI; main-process crashes now log to `logs/crash.log` and exit instead of hanging invisibly under Wayland; detail-page heroes paint an album-palette ambient gradient at +0ms (pre-warmed with the image prefetch) so the photo crossfades over a stable color floor instead of popping from dark

## 0.5.5 — verified updates and a guarded shell

security hardening + verified updates: the self-updater verifies every downloaded artifact against an offline minisign key (public key published in-repo) and only accepts https download URLs pointing at the project's own release assets; the Electron shell fails closed unless it owns the sidecar on port 34115 — a port-squatter's page can never render in the trusted window — and takes a single-instance lock so a second launch focuses the first; the Go server rejects cross-origin requests to `/api` and `/ws`; the image proxy refuses host-less redirects and GraphQL vars are JSON-encoded rather than string-built; playlist descriptions decode entities via `DOMParser` instead of `innerHTML`; an auth refresh race that could revoke the grant is fixed; liked-songs stops duplicating rows on scroll; release artifacts renamed `aria-*` → `aria-fm-*`; TypeScript 7.0 + dep bumps. The tag was re-cut in place: the first 0.5.5 build shipped without `shell-guard.js` in the asar and hung before opening a window (AUR `0.5.5-2`)

## 0.5.4 — silent-stop resilience

silent-stop resilience: playback that stops out from under the app (rather than pausing) now freezes the now-playing bar as paused — metadata and progress stay, and play restarts the track in its original album/playlist context at the same position (the `/v1/me/player` context finally rides the DTO); full librespot player-event forwarding via librespot-ffi 0.1.2 with librespot's own logs on at info, so the next silent stop names its cause in the journal; windows sidecar logs to a size-rotated `%LOCALAPPDATA%\aria.fm\logs` file (they previously went nowhere); the Connect device, MPRIS identity, and in-app copy now read "aria.fm" instead of "Aria"

## 0.5.3 — Windows self-update, and a Linux desktop icon

Windows self-update: About no longer misreads Program Files as a package-manager install; the updater matches the `aria-setup-*.exe` release asset and launches it via ShellExecute (UAC-elevated, closes the running app, reinstalls in place), with Store-managed detection reserved for a future MSIX package; Linux desktop icon: the release tarball ships `aria.png` and the AUR package installs it to hicolor, so launchers stop showing a placeholder

## 0.5.2 — Windows support

Windows support: the librespot cdylib loads via `LoadLibraryEx` behind build tags (dependent DLLs never resolve from CWD/PATH; exe-adjacent `librespot_ffi.dll`, published by librespot-ffi v0.1.1's new cross-build CI); MPRIS build-tagged to linux with a no-op stub elsewhere; windows-safe updater binary swap (rename-aside with rollback) and settings saves (retry against AV sharing violations); WASAPI startup no longer blocks the server; assisted per-machine NSIS installer with the sidecar spawned console-less and shut down via `taskkill /T`; new "a." monogram icon set (ico/png/icns from one plate SVG) shared with the aria.fm site favicon

## 0.5.1 — artist and album page legibility

artist/album page legibility + control affordances: gradient scrim under the hero (mood at the top, solid page background by the track list) with soft-halo header text shadows; track lists on frosted panels whose blur rides the page transition (in-panel hero copy, not `backdrop-filter` — that pops in late inside animating cards); now-playing rows signal with an animated equalizer glyph (static when paused, reduced-motion aware), a leading accent bar, semibold title, and an accent-tinted background; favorite hearts always visible (shape carries state); "Show all N" is a real outline button; seek/volume sliders get 24px hit targets and an always-visible volume thumb; toned-down shader mood lighting

## 0.5.0 — identity, typography, and discovery

identity + discovery: bundled "Standby" typography (Creato Display app-wide, Louis George Café wordmark with rose `.fm`); "Fans also like" related-artists on artist pages (rides the existing pathfinder overview request — zero extra network, SQLite-cached warm loads); solid transport icons with springy hover scale (transport / hearts / slider thumbs, one shared curve, reduced-motion aware); quiet volume slider; instant now-playing metadata after skip (reconcile poll burst); library Shuffle opens on a random track; lyrics auto-scroll rides the same 900ms curve as the line fades

## 0.4.0 — full de-Wails and a toolchain refresh

platform modernization + full de-Wails: removed the legacy Wails framework (aria-server no longer link-depends on Wails cgo; dropped the gtk4/webkitgtk/libsoup build deps), refreshed the toolchain (Electron 33→42, React 18→19, Vite 6→8/Rolldown, electron-builder 25→26, lucide 0→1, go-keyring/purego), clearing all known npm advisories

## 0.3.2 — the ambient album-art backdrop

ambient album-art gradient backdrop (palette-reactive OGL shader on detail / now-playing surfaces); autofocus the search input on Search-tab entry; eliminate layout shift on scroll & page transitions

## 0.3.1 — the command palette

command palette (Ctrl/⌘+K via cmdk); drop Spotify's null search entries; fix an ArtistPage hook-order crash on cold navigation

## 0.3.0 — Wails → Electron/Chromium shell, for >60fps

Wails → Electron/Chromium shell on Linux for >60fps (Go core served over a local HTTP/WS server, frontend embedded in the sidecar); electron-builder packaging (AppImage + AUR tarball)

## 0.2.4 — the local data layer

local SQLite data layer + WebKitGTK/Hyprland render fixes; AUR packaging bump

## 0.2.3 — auth refresh and library-load resilience

auth refresh resilience (retry transient token-endpoint 5xx / 429; clean re-auth instead of a reconnect loop when a refresh token is revoked) and library load recovery (a failed cold-start fetch retries on session connect instead of stranding on an empty state)

## 0.2.2 — artist pages

monthly-listener counts on artist pages

## 0.2.1 — scroll performance

UI polish + scroll performance (GPU-layer promotion, list windowing)

## 0.2.0 — backend-owned paging and an image proxy

backend-owned paging (full album / playlist / saved-album / followed-artist / playlist loaders with bounded concurrency + `singleflight` dedup), a Go image proxy with an SSRF allowlist, and a frontend render-storm pass (`React.memo`, off-screen `content-visibility`, shared IntersectionObserver)
