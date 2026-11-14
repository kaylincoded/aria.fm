# aria.fm-80l — the cache-limit slider's Apply actually changes the cap

> **The rig now.** `scripts/cachecap-run.sh` and `cachecap-observe.mjs` drove the 0.8.x app through a browser and went with it (aria.fm-i24e.4). The native rebuild records the same evidence from the app's rig log (`$ARIA_RIG_LOG`): `scripts/live-lock.sh -- scripts/live-proof-run.sh cachecap`, decided by `build/bin/live-proof cachecap DIR`, with `--dry-run` to rehearse it first (aria.fm-i24e.12). The commands below are this record's history, not instructions.

Run 2026-09-18 (local; the log timestamps below are UTC, so they read 09-19)
against a live, signed-in session. Short answer: **the chain
holds, end to end, and the banner it was originally closed on is the one part
of it that proves nothing.**

## What was claimed

Dragging the Preferences → Cache slider and pressing Apply makes the new audio
cache cap take effect: `UpdateCacheLimit` persists it, stops librespot, and
restarts the session through `fastRestart` with the new
`audio_cache_limit_bytes`.

Spelled out as the chain that has to hold:

```
slider moves -> Apply -> connect:ended (librespot PLAYBACK_ENDED)
  -> fast restart, no reconnect backoff
  -> audio_limit_bytes in $XDG_CONFIG_HOME/aria.fm/settings.json matches the slider
  -> librespot comes back up under that cap
```

`aria.fm-80l` was closed in May with the literal reason "Closed", carrying an
implementation note that said the test had not been run. `aria.fm-t0si`
reopened it and gated it on `aria.fm-lq8r`.

## How it was checked

`scripts/cachecap-observe.mjs`, driven by `scripts/cachecap-run.sh`, under the
live lock:

```
scripts/live-lock.sh --timeout 1800 -- \
  scripts/cachecap-run.sh <out.json> 23 8
```

The runner launches `task dev` (Electron shell + `build/bin/aria-server`
sidecar), waits for `/health`, settles 20s for the librespot session, then
drives a Playwright browser against `http://127.0.0.1:34115` — the same way
`scripts/outage-observe.mjs` attaches to the live app. Launch and drive are one
script because `live-lock.sh` holds an `flock` for the life of the command it
wraps, so wrapping each separately would deadlock the second on the first.

23 GiB is the target because it is a number no default invents: the shipped
default is 8 GiB, the slider's ends are 0 and 50, and `24696061952` appears
nowhere in the tree.

Three things the harness does on purpose:

- **The cap is read from disk, out of process.** `fs.readFileSync` on
  `~/.config/aria.fm/settings.json`. `GetSettings` and `GetCacheStats` are
  recorded *alongside* it under a different name, never in its place — asking
  the app what the setting is only gets the app agreeing with itself, and the
  failure named on the ticket ("a banner that blinks while the setting does not
  persist") is invisible from inside. Same trap `scripts/outage-view.mjs`
  exists for.
- **A negative control runs first.** The slider is dragged to 23 GiB and Apply
  is *not* pressed, then disk is re-read after 5s. If settings.json changed
  there, the disk assertion in the next phase would pass for any interaction at
  all.
- **The last link is librespot's own account of itself.** `librespot-ffi` logs
  the cap it was constructed with, and the Electron shell captures that into
  `~/.config/aria.fm/logs/aria-sidecar.log`. The harness records the log's byte
  offset before Apply and reads only what was appended after, so a startup line
  cannot be mistaken for a restart line.

## What happened

Green run, `cachecap-green.json`, 2026-09-19T04:52Z. Disk before: `audio_limit_bytes`
8589934592 (8 GiB). Target 23 GiB = 24696061952. **15 of 15 assertions passed.**

| assertion | result |
|---|---|
| slider-reflects-disk | slider 8 GiB, disk 8589934592 |
| slider-moved / apply-enabled-when-dirty | 23, Apply enabled |
| **no-apply-no-write** | disk byte-identical (same sha256) after 5s of a dirty slider |
| no-apply-no-backend-change | `GetSettings` still 8589934592 |
| **cap-persisted-to-disk** | 24696061952 in settings.json, inside the first 200ms poll after Apply |
| playback-ended-fired | `connect:ended` ×1 at +580ms |
| session-came-back | `connecting`@+580ms → `connected`@+2179ms |
| **no-reconnect-backoff** | no `reconnecting` state, `attempt=0` throughout |
| banner-blinked | "Cache cap applied — restarting session" |
| backend-agrees-with-disk | `GetSettings` and `GetCacheStats.limit_bytes` both 24696061952 |
| siblings-survived | no pre-existing value changed |
| **librespot-restarted-with-new-cap** | sidecar-log caps since Apply `[24696061952]` |
| restore-persisted-to-disk / restore-session-came-back | back to 8 GiB, `connected`@+2484ms |

The sidecar log, written by a third process — neither the harness nor the Go
server that was asked to make the change:

```
2026-09-19T04:52:31Z librespot-ffi: cache enabled at ".../aria.fm" (audio cap 8589934592 bytes)   # startup
2026-09-19T04:53:06Z librespot-ffi: cache enabled at ".../aria.fm" (audio cap 24696061952 bytes)  # after Apply
2026-09-19T04:53:09Z librespot-ffi: cache enabled at ".../aria.fm" (audio cap 8589934592 bytes)   # after restore
```

Round trip, twice, under 2.5s each way. The cap reaches the Rust side, not just
the JSON file.

## Show the check failing first

A gate that has only ever been green cannot be told apart from one that cannot
fail, and the specific failure this was looking for is subtle: the ticket names
it as "a banner that blinks while the setting does not persist". So that exact
defect was re-created and the harness run against it.

One line of `app/app.go`, in `UpdateCacheLimit`: the `a.settings.Update(...)`
call was removed, leaving `a.requestSessionRestart(false)` and the successful
return. Everything else on the Apply path is untouched — the RPC succeeds, the
toast fires, the session restarts.

Against the mutant (`cachecap-mutant.json`):

```
PASS banner-blinked              — "Cache cap applied — restarting session"
PASS playback-ended-fired        — connect:ended ×1, first at +596ms
PASS session-came-back           — connecting@+597ms -> connected@+2227ms
PASS no-reconnect-backoff        — no 'reconnecting' state and attempt=0 throughout
FAIL cap-persisted-to-disk       — settings.json still 8589934592 after 30s
FAIL backend-agrees-with-disk    — GetSettings=8589934592 GetCacheStats.limit_bytes=8589934592 disk=8589934592
FAIL librespot-restarted-with-new-cap — caps since Apply: [8589934592], wanted 24696061952
```

This is the whole argument in seven lines. The banner blinked. The session
tore down and came back cleanly, with no backoff, in 2.2 seconds. Every visible
sign of success was present, and the cap never changed. Anyone watching this
happen — which is what the May close amounted to — would have called it
working.

The mutation was reverted (`git checkout -- app/app.go`) and the binary rebuilt
before the green run.

## A second red, unplanned

The first run of the harness failed `siblings-survived`, which asserted that
every non-`cache` section of settings.json was byte-identical afterwards. It
was not: `playback.normalisation: ""` appeared.

That is not a defect. The store marshals the whole `Settings` struct, so a
binary newer than the file on disk writes out every field the schema has gained
since, at its zero value — the documented no-migration path described in
`internal/settings`'s `PlaybackSettings` comment. The harness was wrong, not
the product. The assertion now compares only values that were already present
and reports newly-written schema fields separately rather than failing on them.

Worth recording because the first instinct was to read a red assertion as a
finding. The fix was to check what the code actually promises.

## Who checked it, from outside

Three independent sources, deliberately not the frontend:

1. **The filesystem.** `settings.json` read with `fs.readFileSync` by a process
   that is not the app, before Apply, 5s into a dirty-but-unapplied slider, and
   polled at 5Hz afterwards.
2. **`librespot-ffi`'s own log line**, captured by the Electron shell into
   `aria-sidecar.log`. The Rust library states the cap it was constructed with;
   nothing in Go or in the harness produces that number.
3. **The websocket frame stream**, recorded by wrapping `WebSocket` before the
   app loaded — `connect:ended` and the `session:state` transitions are read
   from frames, not inferred from the DOM.

The one reading that *is* the frontend talking about itself — the toast — is
recorded and then given no weight. The mutant run is why.

## What this does not prove

- **That the new cap is enforced.** Nothing was evicted. The run proves
  librespot was constructed with `audio cap 24696061952 bytes`; it does not
  prove that filling the cache past 23 GiB triggers LRU eviction at that
  boundary, which would need tens of GiB of real audio and hours.
- **That 0 = Unlimited works.** The slider's `0` maps to "no limit"
  (`None` to `Cache::new`). Only 8 ↔ 23 GiB was exercised. The boundary value is
  the one most likely to be wrong and it is untested here.
- **That Apply works with no live session.** `requestSessionRestart` no-ops when
  the session is not `connecting`/`connected`, and the cap is supposed to be
  merely persisted for the next sign-in. The harness *aborts* rather than
  running against a non-connected session, so that branch is unverified.
- **Anything about Clear Cache.** `ClearCache` shares `requestSessionRestart`
  and `fastRestart` with this path, and the `clearAudio` half of `fastRestart`
  was never taken. That is `aria.fm-5eld`'s territory, not this record's.
- **That this holds on macOS or Windows.** Linux only, one machine, one
  account. The settings path differs per platform
  (`internal/settings/dirs_darwin_test.go` pins the macOS convention as a unit
  test; nothing has driven the real app there).
- **That the Preferences panel is otherwise correct.**
  `frontend/e2e/preferences.spec.ts` covers tab rendering, `GetCacheStats`
  readout and the autoplay switch against a fixture backend. It does not touch
  the cache slider or Apply at all — this run is the only thing that has.

## Artifacts

Out of git, by absolute path and hash (`docs/verification/README.md`:
recordings stay out of git).

| file | sha256 |
|---|---|
| `/home/kaylin/Projects/aria.fm/artifacts/aria.fm-80l/cachecap-green.json` | 3e3c05d24431f309152e88a0aedd8027390f0c41a0a6c45e8c97e9548f97cb71 |
| `/home/kaylin/Projects/aria.fm/artifacts/aria.fm-80l/cachecap-mutant.json` | 8b4a499e98ae86128100542cac8fe020fe6d87a79a98f78b32272fe374ecb381 |
| `/home/kaylin/Projects/aria.fm/artifacts/aria.fm-80l/cachecap-run1.json` | 863d18e4d18c49ab71dc39287a605b43049a9cd7c6a058a853178e7b4bb82f30 |
| `/home/kaylin/Projects/aria.fm/artifacts/aria.fm-80l/cachecap-green-sidecar.log` | a2a6840f0ff51af89c020088067eb29ab9be7ed08dfec94631f8b83158bac93a |
| `/home/kaylin/Projects/aria.fm/artifacts/aria.fm-80l/cachecap-green-taskdev.log` | b317172bc71a31dc836eca97a717cd7bada6f16d2d369198d45d0c39f11f2e9a |

`cachecap-run1.json` is the first run — the one that found the harness bug, kept
because the second red is part of the record.
