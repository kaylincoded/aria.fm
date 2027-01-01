# Connections: scrobbling and Discord presence

Beads: aria.fm-becq.1 (Last.fm), aria.fm-becq.2 (ListenBrainz),
aria.fm-o7x6 (Discord Rich Presence). Epic aria.fm-ku3x, branch
`epic/connections`.

Everything below has unit and harness tests (httptest servers for Last.fm
and ListenBrainz, a fake IPC socket for Discord, the `internal/window`
harness for Preferences ▸ Connections). None of it has met a real service.
Each section here is the gate on its bead. Run it, and record what you
saw in the close reason as `Proof:`.

## Before any of them

```bash
cd ~/Projects/aria.fm.epic-connections
bash scripts/fetch-librespot-ffi.sh          # if the cdylib is not staged
go build -o build/bin/aria.fm ./cmd/aria.fm
```

- Quit any aria.fm that is already open. The single-instance lock would
  hand the launch to it.
- Leave `ARIA_HISTORY` unset. When it points somewhere, scrobbling is off
  unless `ARIA_SCROBBLE=on` is set too. This keeps the rig runs from sending
  plays.
- Preferences ▸ History must be on. The Connections tab says so when it is
  off.
- Log lines: `~/.config/aria.fm/logs/aria.log`. The areas are `scrobble`
  and `discord`.

## ListenBrainz (aria.fm-becq.2)

1. Launch: `build/bin/aria.fm`.
2. Open Preferences ▸ Connections. Paste a wrong token and press Connect.
   Expect: "ListenBrainz didn't accept that token…".
3. Paste the real token from https://listenbrainz.org/settings/ and press
   Connect. Expect: "Connected as <your user>."
4. Play a track. Within a few seconds, your ListenBrainz profile should show
   it as "Playing now".
5. Let it play past half its length, or past 4 minutes, then let it end or
   skip. The listen should appear on the profile with the right timestamp.
   Submission client: aria.fm.
6. Skip a different track before half of it has played. It must not appear.
7. Offline queue: turn the network off, finish one track past half, and
   look at Connections. Expect "1 play waiting to send. Can't reach it right
   now…". Quit aria.fm, relaunch, turn the network on. The play should
   arrive, in order, and the line should clear.
8. Turn the ListenBrainz switch off and play a track past half. Nothing is
   sent. Turn it back on.

## Last.fm (aria.fm-becq.1)

This needs an API account: https://www.last.fm/api/account/create. The key
and secret go in by environment variable, or are linked in at build time
(see the end of this file).

1. Launch: `ARIA_LASTFM_API_KEY=<key> ARIA_LASTFM_SECRET=<secret> build/bin/aria.fm`.
2. Connections ▸ Last.fm ▸ Connect. The browser opens last.fm's approval
   page, and the row says it is waiting. Approve it. Within about 3 seconds
   it should read "Connected as <your user>."
3. Same as ListenBrainz steps 4–7. Check the profile for "Scrobbling now",
   and then for the scrobble.
4. Backfill. If you played anything with history on before connecting, the
   row offers "Send N earlier plays…". N is the count from the last 14 days.
   Press Send. They appear on the profile with their original times.
5. Revoke aria.fm's access at https://www.last.fm/settings/applications, then
   finish a track. The row should ask you to connect again and keep the play
   ("1 play will be sent once you connect again"). Reconnect; the play
   arrives.
6. Launch without the variables. The Last.fm row should say this build has
   no Last.fm key, and offer no Connect button.

## Discord Rich Presence (aria.fm-o7x6)

This needs an application id: https://discord.com/developers/applications
(the "Application ID" on General Information). Name the application
aria.fm, because Discord shows that name as "Listening to aria.fm".

1. Open the Discord desktop app and sign in.
2. Launch: `ARIA_DISCORD_CLIENT_ID=<id> build/bin/aria.fm`.
3. Connections ▸ Show on Discord: turn it on. Expect "Showing on Discord as
   <your user>."
4. Play a track. Your profile, seen from a second account or device, shows
   Listening to aria.fm: title, artists, the cover, the album on hover, and
   a progress bar.
5. Seek. The bar moves to the new position within a few seconds.
6. Pause. The activity clears. Resume, and it comes back.
7. Quit Discord while aria.fm plays. The row reads "Waiting for Discord to
   open." Reopen Discord. Within about 15 seconds the activity is back, with
   no prompt.
8. Quit aria.fm while it plays. The activity clears.
9. Turn the switch off. The activity clears.
10. Launch without the variable. The row says this build can't show on
    Discord, and has no switch.
11. Windows only: repeat steps 3–6 on real Windows hardware. The named-pipe
    path (`\\.\pipe\discord-ipc-N`) has only been compiled, never run.
12. Flatpak or Snap Discord: repeat step 3. The socket is looked for under
    `app/com.discordapp.Discord` and `snap.discord` in `$XDG_RUNTIME_DIR`.

## Linking the ids into a release

`scripts/package-native.sh` links the ids in when the build environment
has them:

```bash
ARIA_LASTFM_API_KEY=… ARIA_LASTFM_SECRET=… ARIA_DISCORD_CLIENT_ID=… \
  scripts/package-native.sh <tag> linux
```

When one is missing, the script says so on stderr. The build still
completes and says plainly in Preferences that the service is unavailable.
The release CI job does not pass these variables yet. Adding them as masked
CI variables is a job for the owner.
