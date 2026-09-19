# aria.fm-q2w8 — the decomposition half of w2, measured

The audit named `app/app.go` at 3602 lines and 12.6% coverage. The
remediation workstream for it is titled *"decompose app.go, seams, coverage
ratchet"* and `PLAN.md`'s Phase 3 exit criterion is explicit: **`aria.fm/app`
at or above 35% with `app/app.go` under 2,600 lines.**

The seams landed. The decomposition was never scoped — none of w2's ten
children is a decomposition item — and by 2026-09-18 the file the audit named
was **larger** than when it was named. The criterion had been on the books for
nine days and had never been evaluated against anything.

This record is that evaluation.

---

## 1. What was claimed

Two things, and they are different.

1. **PLAN.md claimed a target** for Phase 3: `aria.fm/app` ≥ 35%, `app/app.go`
   < 2,600 lines.
2. **`aria.fm-q2w8` claims the target was never measured**, and asks for
   either the target met or a recorded decision that it is the wrong target.

The ticket names a waiver as a legitimate outcome. **It was not taken.** The
target was met, and section 5 says why it was worth meeting and what meeting
it does not mean.

## 2. How it was checked

Everything below was run on `followup/app-decomposition`, with no running app
and without taking the live lock.

```
git show 50be837:app/app.go | wc -l        # the audit's measurement
git show 333f899:app/app.go | wc -l        # the branch point
wc -l app/app.go                           # after
go test ./app/... -count=1 -cover          # desktop go1.27.1
scripts/check-coverage.sh                  # the ratchet, desktop
scripts/mutation-sentinel.sh go            # the new tier
go test ./cmd/aria-server/ -run TestAPISurface
scripts/check-frontend-contract.sh
```

and, because a floor this file cannot meet in CI is not a floor, the real gate
in the real image:

```
docker run --rm -v "$PWD":/src -w /src golang:1.26-trixie \
  bash -c 'apt-get update -qq && \
           apt-get install -y -qq --no-install-recommends \
             build-essential pkg-config libasound2-dev && \
           scripts/check-coverage.sh'
```

## 3. What happened

### Lines

| | `app/app.go` |
|---|---|
| `50be837` — the audit's commit, 2026-09-10 | **3602** |
| `333f899` — this branch's parent, 2026-09-18 | **3789** (+187) |
| `6bb35c5` — after | **1364** |

Against a target of 2,600. The package is now nineteen files instead of nine;
the largest, `app/app.go`, holds the `App` struct, `New`, startup/shutdown, the
playback transport, the poll loop and the librespot event handler.

### Coverage

| | desktop go1.27.1 | container go1.26.8 |
|---|---|---|
| before (`333f899`) | 27.7% | — |
| after (`6bb35c5`) | **45.3%** | **46.4%** |

Against a target of 35%. `scripts/coverage-floors.txt` moves `aria.fm/app`
from **23 → 45** in the same commit as the tests that earn it.

Per file, after: `catalog.go` 98.9%, `library.go` 98.6%, `radio.go` 94.1%,
`app.go` 27.8%.

The old floor of 23 was never a measurement. The package read 27.7% under it,
and that 4.7 points of slack is the mechanism: `app.go` grew 187 lines past the
size the audit named and no gate could notice, because no gate was looking at
anything the growth would move.

### The decomposition is a pure move, and that is checkable

Reviewing 2,400 moved lines for accidental edits is not something a reader can
do reliably, so it was made unnecessary. With comments, imports and blank lines
stripped, and every remaining line of the package sorted, before and after
differ by exactly one line:

```
-	api         *webapi.Client
+	api         spotifyAPI
```

The comment bodies were checked the same way, separately: sorted, the only
difference is the file headers added by the split. Nothing was lost and nothing
was reworded.

### The seam that made the coverage possible

`api` was a concrete `*webapi.Client`. Every catalog, library, queue and
transport call in the package went through it, so each one needed a live
Spotify session to execute. That — not the line count — is why app coverage
would not move: w2 narrowed `auth` to four methods, the player and the clock,
and left the large dependency concrete.

`app/spotify_api.go` names it as five grouped interfaces (transport, queue,
catalog, library, playlist). `New` still takes the concrete client;
`cmd/aria-server` is unchanged. A `var _ spotifyAPI = (*webapi.Client)(nil)`
fails the build if the two drift.

### The tests were red-proved

`scripts/mutation-sentinel.sh` gains a `go` tier. Every case is a one-token
change that leaves the app working — music plays, pages render, nothing errors
— so none would be found by running the app and looking at it.

```
mutation sentinel — 6bb35c5
date: 2026-09-19T07:53:03Z

caught    [go] RemoveSavedAlbums removes saved TRACKS — the copy-paste this block invites
          FAIL: TestLibraryDelegationsCallWhatTheySay/RemoveSavedAlbums
caught    [go] saving a playlist to the library makes the follow public
          FAIL: TestLibraryDelegationsCallWhatTheySay/FollowPlaylist
caught    [go] the album batch reads the artist cache — a permanent cold cache, not an error
          FAIL: TestGetAlbumsReadsTheAlbumsKindNotTheArtistsOne
caught    [go] the artist batch refetches its cache hits, burning the rate limit it exists to save
          FAIL: TestGetArtistsFetchesOnlyTheCacheMisses
caught    [go] StartRadio plays the page-sized batch over /play's undocumented uris ceiling
          FAIL: TestStartRadioTakesAtMostTheInitialBatch
caught    [go] the station page caches under the resolved seed, so a track seed never hits
          FAIL: TestGetStationCachesUnderTheSeedThatWasAsked
caught    [go] the radio top-up fires on every poll instead of at the low-water mark
          FAIL: TestMaybeExtendRadioWaitsForTheLowWaterMark
caught    [go] a failing queue write is retried for the rest of the batch
          FAIL: TestMaybeExtendRadioBacksOffOnAQueueWriteFailure

8 caught, 0 survived
```

`artifacts/mutation-sentinel-6bb35c5.txt`,
`sha256 052887ff0bf0ccba4c9a5aa380cf0301ebddea82db38b2cc44f689bba85cdc8a`.

**The first run was 7 caught, 1 survived**, and that survivor is the most
useful output here. The low-water-mark mutation lived, because
`TestMaybeExtendRadioWaitsForTheLowWaterMark` seeded a station with 40 tracks
and `StartRadio`'s first batch takes 50 — so there was nothing left to take.
With the guard mutated, the top-up falls through exactly as the mutation
intends, `station.Take` returns `ErrExhausted`, and zero writes go out: the
same observable as the guard working. The test was green, in the suite, and
worthless. Seeding 120 tracks and asserting the station is still active on both
sides fixed the test; the mutation is unchanged (`6bb35c5`).

### The surfaces that must not move

- `go test ./cmd/aria-server/ -run TestAPISurface` — **PASS**, golden file
  untouched. `aria.fm-wkw1` reflects over `*app.App`'s exported method set, and
  a same-package file move does not change it. No exported method was renamed,
  added or removed.
- `scripts/check-frontend-contract.sh` — **PASS**, 0 failures. The frontend's
  `rpc()` names (`aria.fm-fomq`) still resolve.
- `go test ./...` — **PASS**, every package.

## 4. Who checked it, from outside

The coverage number and the floor were not taken from this machine. The gate
that decides whether the branch is red is `scripts/check-coverage.sh` running
under `golang:1.26-trixie`, and that is where the 46.4% and the
`16 floored package(s) at or above their floors` come from — a different Go
toolchain, in the image `.gitlab-ci.yml` names, reading the same tree.

The floor is 45: the minimum of the two measurements (45.3) with a margin. The
container reads **higher** here, which is the opposite of the direction this
file has recorded three times before, so the margin is for the next
disagreement rather than for this one.

The mutation sentinel is the outside check on the tests themselves. It is not
the suite reporting on itself: it breaks the product and requires the suite to
notice, and it found a test of mine that could not.

## 5. What this does not prove

- **The line count is a weak proxy and would have been trivially gameable.**
  Every method moved here is still in `package app`; Go lets a package span any
  number of files, so `sed` alone could have put `app/app.go` under 2,600 lines
  with no change to coupling, behaviour or coverage. What makes this
  decomposition worth anything is the `spotifyAPI` seam and the tests, not the
  arithmetic. **If the criterion is kept, it should be read as shorthand for
  those** — on its own it measures nothing a reviewer should trust.
- **45.3% is a blended package number**, and it is not evenly earned.
  `catalog.go`, `library.go` and `radio.go` are 94–99%; `app.go` itself is
  27.8%, `queue.go` 20.1%, `mpris_bridge.go` 8.0%, `updates.go` and `eq.go`
  **0%**. The percentage rose partly because delegation code is cheap to cover.
  The expensive, dangerous parts — `pollPlayback`, `PlayQueueAt`,
  `handleLibrespotEvent`, `continueWithAutoplay` — are still the uncovered bulk.
- **Nothing here was run against Spotify.** Every test drives a fake. This
  record says the code calls what it claims to call in the shape it claims; it
  does not say Spotify answers as assumed. Contract C-1 (`aria.fm-e45f`) is
  still uncovered and this does not touch it.
- **It says nothing about C-3.** `aria.fm-a8t`'s disproof stands: a real outage
  is still invisible to the UI (`aria.fm-o8dt`). The reconnect code moved to
  `app/session.go` unchanged.
- **The `-race` suite is red, and was before this branch.**
  `TestNormalisationReachesTheStartCall` and
  `TestLifecycleActuallyRestartsTheSessionWhenATimerFires` race on
  `fakePlayer`'s fields against the goroutine `scheduleReconnect` starts.
  Reproduced on `333f899`. None of the tests added here appears in any race
  report. Not fixed, not filed here.
- **`scripts/check-coverage.sh` fails locally on `aria.fm/internal/librespot`**
  (9.7% against a 9.8% floor) on a desktop toolchain, and did so on
  `333f899`. The container reads 13.9% for that package — a 4.2-point spread,
  the largest this repo has recorded between the two — and the gate passes
  there. Untouched.
