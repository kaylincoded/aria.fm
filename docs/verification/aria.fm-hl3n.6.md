# aria.fm-hl3n.6 — Core /api trusts any local process

**Date:** 2026-10-02 · **Branch:** `fix/api-credential`

## The hole

`internal/localorigin.Allowed` returns true whenever a request has no
`Origin` header. That stops cross-site browser requests but lets through any
local program that isn't a browser. Shown against a running server before the
fix:

```
$ curl -X POST -d '[]' http://127.0.0.1:34199/api/GetVersion
"0.0.0-dev"
$ curl -X POST -H 'Origin: https://evil.example' -d '[]' …/api/GetVersion
{"error":"cross-origin request rejected"}
```

The same applied to all 87 endpoints (including `SignOut`, `Play`/`Pause`,
`SaveTracks`/`RemoveSavedTracks` and the playlist edits) and to the `/ws`
event stream. The Providers SDK would make aria.fm itself launch
third-party code as local processes beside it.

## The fix

- **`internal/apicred`**: a per-launch credential, 128-512 bits of lowercase
  hex. It's read from `ARIA_API_CREDENTIAL`, or minted when absent, in which
  case the server prints a `#credential=` dev URL. It's checked in constant
  time from `Authorization: Bearer …` or, for the WebSocket, from a
  subprotocol.
- **Server**: `/api` runs `apiGuards` (origin, then credential; a missing or
  wrong credential gives 401). The hub refuses the upgrade without it, and
  selects only `aria.fm.v1`, so the credential is never echoed back. A hub
  built with no check fails closed.
- **Electron**: the shell resolves a credential (a well-formed one from its
  parent's environment, otherwise fresh), passes it to the sidecar in its
  **environment** (never argv), and gives it to the renderer over
  `api:credential` IPC **only for frames on the sidecar's own origin**. Origins
  are parsed and compared; a string prefix match would wrongly accept
  `:341150` or `:34115.evil.example`.
- **Frontend**:
  - `rpc.ts` sends the bearer, and `wsEvents.ts` offers the subprotocol.
  - A new `unauthorized` link state replaces the app with a plain "This
    window isn't connected to aria.fm." screen rather than a sign-in stage
    that couldn't work. Reconnects stop.
  - A credential fragment pasted into an open tab triggers a reload.
- **Tooling**: `surface-probe` (credential flag), `probe-surface.sh` and
  `signin-proof-run.sh` (one credential per run), and the `signin-proof`
  rig (`-credential`).

### Not derived from the shell secret, on purpose

The first design derived the credential as `HMAC(shell secret, label)`.
`/health?nonce=…` returns `HMAC(shell secret, nonce)` for **any** nonce of
16+ characters (that is how the shell verifies the server), so the
"secret" credential would have been readable by anyone who could reach the
port. The credential is independent random bytes instead.

### The threat model, stated plainly

This stops callers that can reach loopback but can't read aria.fm's process
environment or memory:
- sandboxed apps (Flatpak) and, later, sandboxed provider sidecars;
- containers on the host network;
- other users on a shared machine.

It does **not** stop unsandboxed code running as the same user, which can read
`/proc/<pid>/environ`, the renderer's memory or the keyring. That boundary is
aria.fm-hl3n.3 (sandboxing), which must also deny sidecars loopback.

## Shown failing before passing (from outside the process)

The new `cmd/surface-probe` was run against the **old** server binary and the
**fixed** one, both started with the same credential in the environment (the
old one ignores it):

| Case | Old | Fixed |
|---|---|---|
| api, no Origin, no credential (any local process) | **200 FAIL** | 401 PASS |
| api, no Origin, wrong credential | **200 FAIL** | 401 PASS |
| api, own origin, no credential | **200 FAIL** | 401 PASS |
| ws upgrade, no Origin, no credential | **101 FAIL** | 401 PASS |
| api / ws with credential (tooling, renderer) | 200 / 101 PASS | 200 / 101 PASS |
| cross-origin, wrong port, null and malformed origins (with credential) | 403 PASS | 403 PASS |

Old: probe exit 1. Fixed: probe exit 0, every section of the probe passing.

### Said out loud (AGENTS.md constraint 4)

`surface-probe` used to assert **"api, no Origin header → allowed"**. That
row encoded the hole itself, and it was inverted deliberately. It is not a test
adjusted to make a change pass. The `signin-proof` rig's test predicted this
("if that ever changes, this fails here rather than in the middle of the
user's one run"), and it did fail at build time. The rig now takes the run's
credential.

### Bugs found along the way

- **The probe hung against the old server.** The old server *accepted* the
  unauthenticated upgrade (101), and the probe read the live socket as a
  body. The probe now treats a 101 status as the whole answer.
- **No credential silently showed the sign-in stage.** A 401 on the session
  check looked like "signed out". Now it's the `unauthorized` state and the
  "isn't connected" screen.
- **A pasted credential link didn't apply in an open tab.** A hash-only
  navigation doesn't reload. It now stores the credential and reloads.

## The UI, verified in a browser against the real account

- Fixed server, no credential: "This window isn't connected to aria.fm." (no
  sign-in button).
- The printed link opened in that same tab: it reloaded, the real library
  loaded (Liked Songs, 808 tracks, footer AUTH:OK · READY), the address bar
  ended as plain `/`, and the credential sat in session storage.
- A plain reload: still loaded, via session storage.

## Tests

- Go: `internal/apicred` (load, format, bearer and subprotocol, wrong,
  truncated, empty), `internal/wshub` (401 without or with a wrong credential,
  connects with it, credential never echoed, nil check fails closed),
  `cmd/aria-server` (`TestAPIGuardsRequireCredential` over the production
  `apiGuards` chain), `cmd/signin-proof` (the rig attaches through the
  credential). `go test ./...` passes; coverage ratchet (17 floors) and
  frontend contract both green.
- Electron: `api-credential.test.js` (origin parsing edge cases, parent
  credential accepted only when well formed). 54/54.
- Frontend: `apiCredential.test.ts` (shell path, refused shell, fragment
  read-and-strip, reload via session storage, bearer attached, both 401
  messages). 237/237, typecheck clean.

## Human run of the Electron app (gate aria.fm-nk81)

The project owner ran `task dev` from this worktree at `d7abeb9` on the real
account, 2026-10-01 23:40 local, and reported it working. From the run's own
log:

- `[aria-shell] Server identity: responder proved it holds this launch's
  secret`: the shell's existing identity check still holds alongside the new
  credential.
- Every library call succeeded: `/v1/me`, liked tracks, followed artists
  (paged), playlists, saved albums (paged), devices.
- Playback was driven from the UI: `PlayFromLibrary` (Sisters), a skip (Blood
  Bank), `Play` from an artist page (Sleepwalker), a pause, `Play` from an
  album (Crestfallen), and a second pause. Every one of these is an `/api`
  call, which this build refuses without the credential.
- The event socket carried live state the whole time: `emitLoop: emit
  playback:state` followed each change, including `is_playing=false` after
  each pause.

**Not exercised:** a quit-and-relaunch. The run ended with Ctrl+C. The risk
is low: each launch mints a fresh credential, and the Electron renderer gets
it over IPC on every load, never from storage, so nothing stale carries over.
It is recorded here as not run rather than claimed.

## CI, and what it caught that I hadn't run

Pipeline 2905760959 (at `d7abeb9`) went red on `frontend-proof`. That job
runs two end-to-end suites I had not run locally before pushing:

- **Browser e2e:** 37 specs saw "This window isn't connected", because the
  fixture backend served the UI with no credential. The harness now seeds the
  credential where a browser opened from the printed link keeps it (session
  storage), deliberately not a fake `window.ariaShell`, which would switch
  zoom and restart behaviour. Its `/api` route refuses calls without the
  credential, as aria-server does, so every spec also proves the UI sends it.
  One spec made a raw fetch without the credential to test the 501 path; it
  now carries one, and a new spec covers the 401 refusal itself.
- **Electron shell e2e:** the fixture sidecar selected no WebSocket
  subprotocol, and Chromium fails a handshake that offered some and got none
  back. The fixture now requires the bearer and the credential subprotocol,
  checked against the `ARIA_API_CREDENTIAL` the real shell put in its
  environment, and selects `aria.fm.v1`. That makes the spec an end-to-end
  proof in the real shell: mint, sidecar env, IPC to the renderer, header and
  socket.

Locally: browser e2e 81/81; shell e2e 5/5 under Xvfb (X11 forced, since this
desktop's environment forces Wayland on Electron).

**Pipeline 2905838354 (at `0c61e45`): `check` ✓, `frontend-proof` ✓.**
