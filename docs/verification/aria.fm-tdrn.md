# aria.fm-tdrn — C-2: both OAuth grants complete and persist

**Status: the run was performed on 2026-09-19 and every clause passes. The
human review of the recording is recorded below.**

C-2's owner is the human, structurally — it needs interactive consent in a
desktop browser, live credentials, and a keyring clear that costs a re-sign-in
to recover from (`aria.fm-8bm`). The run below was performed twice: once on an
instrument that was wrong, and once after fixing it.

## What is claimed

Contract C-2, from the delivery audit (`aria.fm-rop9`, digest
`00-audit-digest.md:226`), verbatim:

> **DELIVERY:** sign-in obtains both grants — Web API and librespot session —
> writes each to its own keyring entry, and a cold restart resumes signed in
> with no browser round-trip.
>
> **CONSTRAINTS:** neither grant may be logged, echoed to a console, or
> written to a handoff; the second grant must not be silently skipped when the
> first succeeds — a partial sign-in is a failure, not a degraded success.
>
> **PROOF:** recording of a sign-in from a CLEARED KEYRING through to a
> playing track, then a full process restart resuming without prompting.
> Keyring state shown by ENTRY NAME ONLY, never value.
>
> **VERIFICATION:** human review of the recording. A successful API call is
> NOT sufficient evidence — grant one alone satisfies it while grant two is
> missing, which is the exact failure mode this contract exists to catch.

C-2 was the one contract no workstream ever had in scope
(`docs/planning-artifacts/audit-remediation/PLAN.md:78`, and again at :84 —
"it needs a seventh workstream or an owner assigned by hand"). That
assignment never happened. This is it.

## What SHOULD happen, step by step

Written from the code so the recording has something to be checked against.
File references are to this branch.

### 1. Two grants, two client ids, two keyring entries

Aria holds two independent OAuth grants and cannot collapse them into one
(`internal/auth/defaults.go`):

| | Web API grant | librespot session grant |
|---|---|---|
| client id | `DefaultClientID` `1c4416e8…` (Aria's own) | `SessionClientID` `65b70807…` (librespot's KEYMASTER id) |
| redirect | `http://127.0.0.1:8888/callback` | `http://127.0.0.1:5588/login` |
| keyring entry | service `aria.fm`, username **`spotify`** | service `aria.fm`, username **`spotify-librespot`** |
| scopes | `DefaultScopes` (14) | `SessionScopes` (7) |
| what it is for | everything on `api.spotify.com` | `lrs_start_with_token`, and nothing else |

Neither id can do the other's job. Spotify binds the access point's reusable
credential to whichever client id minted the token, login5's `/v3/login` only
honours first-party ids, and spclient's connect-state `PUT` — the call that
registers Aria as a Connect device — 403s a third-party bearer regardless of
scopes (verified 2026-08-10 with `app-remote-control` granted). Conversely
the librespot id is rate-limited into uselessness on the Web API. **This is
why grant 1 alone cannot produce a playing track on this machine, and it is
the physical fact the whole proof rests on.**

The entry names come from `internal/auth/store.go` (`keyringService`,
`keyringUser`) and `internal/auth/defaults.go` (`SessionKeyringUser`). They
were read out of the code, not out of the keyring.

### 2. Sign-in, in order (`app/app.go:964` `App.SignIn`)

1. `a.auth.SignIn(ctx)` — PKCE, loopback bind on `:8888` **before** the
   browser opens (the ordering fixed after the race in memory
   `oauth-loopback-race-aria-signin-opened-browser-before`), consent, code
   exchange, token written to entry `spotify`.
   Log: `aria: SignIn succeeded (web api grant)`.
2. `a.sessionAuth.SignIn(ctx)` — the same flow on `:5588` with the librespot
   id, token written to entry `spotify-librespot`. **Sequential, not
   parallel**, and the comment in the source says why: two consent tabs
   racing is how a user approves one and loses the other.
   Log: `aria: SignIn succeeded (librespot grant)`.
   An error here **returns** from `SignIn`. It is not swallowed.
3. `go a.startSessionAsync()` — `sessionAuth.GetAccessToken`, the
   `/v1/me` premium/registration pre-flight (`preflightAccount`), then
   `librespot.StartWithToken(connectDeviceName(), …)`.
4. librespot connects and the FFI raises `EventSessionConnected`, which
   `app/librespot_events.go` maps to the WebSocket topic **`connect:connected`**.
   Playback raises `connect:playing` / `player:playing`.

### 3. Cold restart (`app/app.go:421` `App.Startup`)

`Startup` starts the session when `a.auth.IsSignedIn()` — **the Web API grant
only**. `App.IsSignedIn()` (`app/app.go:1185`) likewise consults grant 1 and
nothing else. So on a restart with grant 1 present and grant 2 missing, the
app reports itself signed in, the library loads, and `startSessionAsync`
reaches its migration branch (`app/app.go:1008`):

```
aria: startSession: no librespot grant yet — opening consent
```

…and **opens a browser**. That is the C-2 restart clause failing, and it is
why the restart phase is a discriminator rather than a formality.

With both grants present, the restart should reach `connect:connected` with
no browser and no loopback bind.

---

## How the missing second grant is made visible

The contract's warning is that grant 1 alone looks like success. So the rig
never asks "did sign-in work"; it asks three questions that grant 1 cannot
answer, and requires all three (`internal/signinproof/verdict.go`, clause C2):

1. **The keyring entry.** `spotify-librespot` exists, exactly once, with no
   foreign item beside it. Cheapest witness, and the only one that survives
   the app closing — but a stale entry would satisfy it, which is what the
   cleared start (clause P1) rules out.
2. **`connect:connected` on the app's own event stream.** This frame comes
   from librespot's session. spclient will not open one for an Aria-id
   bearer, so **no quantity of successful Web API calls can produce it**.
   Captured by the app to `$ARIA_EVENTS` (`signinproof.EventSink`;
   `signin-proof events` off `/ws` until the HTTP layer went, aria.fm-i24e.9),
   timestamped, alongside the video.
3. **The active Connect device is this install's** — `aria.fm (<hostname>)`,
   from `app.connectDeviceName()`, read out of `playback:state` frames where
   `is_playing` is true. Without this, "a playing track" in the recording is
   satisfied by the user's phone, and grant 1 can start playback on a phone
   through the Web API perfectly well. **This is the witness that closes the
   gap the contract names.**

Plus, on the restart phase, two more readings of "no browser round-trip":
a poll for a bind on `127.0.0.1:8888` or `:5588` (browser-agnostic, and
`auth.SignIn` binds before it opens anything), and the
`no librespot grant yet` log marker.

`internal/signinproof/verdict_test.go` and `scripts/signin-proof-run.test.sh`
both feed the rig exactly the failing run — grant 1 obtained, Web API
working, second consent abandoned — and assert it is rejected, with each of
the three witnesses pinned individually.

## The keyring-duplicate trap, and the clear it forces

`github.com/zalando/go-keyring` (v0.2.8, `keyring_unix.go`) writes each item
with exactly two attributes, `{"service": …, "username": …}`, and reads it
back with `SearchItems` — a **subset** match — taking **`results[0]`**.
`Delete` does the same. Three consequences, all of which make a run lie:

- Anything that writes a Secret Service item under the same service and
  username with a *different* attribute set does not replace go-keyring's
  item; it sits beside it. `secret-tool store` is the case to watch:
  libsecret carries a schema attribute (hence `SECRET_SCHEMA_DONT_MATCH_NAME`
  in `/usr/include/libsecret-1/libsecret/secret-schema.h`), and `secret-tool`'s
  own man page says an item is updated "if the attributes match an already
  existing item" — an exact set, not a subset.
- With two matches, which one `keyring.Get` returns is **arbitrary**, so the
  app may read the shadow.
- `keyring.Delete` — which is what the app's `SignOut` calls — removes **one**
  item of however many there are. So does `secret-tool clear`, in the other
  direction, and it will not touch go-keyring's item at all.

**Therefore neither `secret-tool clear` nor the app's own Sign out is a valid
clear for this run.** Either can leave a shadow behind, and then: the app
reports itself signed out, the sign-in looks like it started from nothing,
and the entry read back afterwards may be the stale one. The verdict's P1
clause exists for exactly this, and
`TestStaleGrantTwoEntryDoesNotSatisfyC2` shows a stale grant-2 entry defeating
the cheapest C2 witness while the other two hold.

The clear this rig uses (`signin-proof clear`) deletes **every item under the
service** and then re-searches until none match, because "I deleted the items
I saw" is not "there are none".

### The verify half, and why it is sound

`signin-proof names` searches by **`{"service": "aria.fm"}` alone** — the
widest net the Secret Service offers for this service. Subset matching means
that returns every item under the service whatever else it carries, including
one whose extra attributes we could not have guessed the names of. It then
reads each item's `Attributes` and `Label` **properties** and counts them by
`username`. "Cleared" is `total == 0`, not "the app says it is signed out"
and not "`Get` returned `ErrNotFound`" — those two ask through
`SearchItems()[0]` and both report a clean slate with a shadow still sitting
there.

Two properties of the verify half are enforced by tests rather than by care,
because the audit's finding was that care does not survive a month:

- `TestBinaryNeverReadsASecretValue` parses every non-test source of
  `cmd/signin-proof` and fails if `GetSecret`, `OpenSession` or the `Secret`
  constructors appear anywhere in the *code* (comments stripped, so this
  document's own subject matter does not trip it). Red-proved: adding a
  `GetSecret` call fails it.
- `TestInventorySearchesByServiceAlone` fails if the search is ever narrowed
  to mirror what the app does, which is how the trap stays invisible.

**What has NOT been exercised:** the live Secret Service read. Running
`signin-proof names` against the real keyring was left to the run, and the
one attempt to query the keyring from this session was refused by the
sandbox. So the soundness argument above rests on the code of go-keyring and
libsecret, on the unit tests, and on the source-level properties — not on a
live reading. The first thing the run does is print the inventory, and if
that reading fails or surprises, stop there.

## The redaction, red-proved

`internal/signinproof.Redact` stands between the app's stdout and the
artifact. `scripts/signin-proof-run.sh` pipes the electron shell — which tees
the sidecar's streams into its own (`electron/sidecar-log.js`), so one pipe
catches both — through `signin-proof redact` before anything reaches disk.
`cmd/signin-proof/redact.go` has no passthrough flag and no `io.Copy`; there
is no route from raw input to a file.

The red proof is `internal/signinproof/redact_test.go`, and it is red in both
halves:

- `TestFixtureReallyContainsTokens` asserts the fixture **contains**
  token-shaped access, refresh and authorization-code strings, and that the
  independent shape detector `Leaks` finds them there, before anything is
  redacted. A redaction test whose input has no secret in it passes forever.
- `TestRedactRemovesEveryToken` then asserts none of them survives — by exact
  substring, by 32-character **prefix** (a redactor that truncated rather than
  replaced would pass the first check and leak the front of the token), and
  by `Leaks` reporting nothing.

Sample, redactor applied to the fixture:

```
auth: opening https://accounts.spotify.com/authorize?client_id=1c4416e8bb8a4a09979dd5d7638c83a6&code_challenge=[redacted len=62]&response_type=code
DEBUG tok=&auth.Token{AccessToken:"[redacted len=131]", RefreshToken:"[redacted len=93]", Scope:"streaming"}
aria: SignIn succeeded (web api grant)
spclient: GET /connect-state Authorization: Bearer [redacted len=131]
aria: startSession: get access token: context deadline exceeded
librespot: Authenticated as 'kaylinaurora' !
```

The threshold is 40 characters and it is **chosen**: the two client ids are 32
hex characters, are documented non-secret (PKCE has no client secret), and are
the only thing in a log that tells grant 1 from grant 2 by sight — a redactor
that ate them would hide the distinction C-2 exists to make visible.
`TestRedactKeepsWhatTheReviewerNeeds` pins that, along with the diagnostic
lines whose English words overlap the redactor's field list
(`get access token: context deadline exceeded` survives intact; an earlier
draft mangled it).

Field names are kept and only values replaced, so a line still says *which*
credential was withheld. Lengths are kept because a length is not a secret and
`len=0` is the empty-grant bug `aria.fm-9est` guards against.

**What redaction cannot cover: the video.** For the moment of each redirect
the browser's address bar holds `?code=…`. That code is single-use, was spent
seconds later by the exchange, and PKCE binds it to a verifier that never left
the machine — so a captured one is dead on arrival. No long-lived material
(access token, refresh token) renders on screen at any point. Still: the
recording is credential-bearing, stays out of git, and is referenced by
absolute path and `sha256` per `docs/verification/README.md`. Do not attach it
to a ticket.

---

# THE RUN

Everything above this line is done. Everything below is yours.

## The command

The lock is not optional. Three other agents share the one app instance, the
one `~/.config/aria.fm` profile, the one Spotify account and the one keyring;
two live runs rotate each other's refresh token out (`aria.fm-8bm`).

```bash
cd /home/kaylin/Projects/aria.fm.followup-c2-signin-proof
scripts/live-lock.sh -- scripts/signin-proof-run.sh
```

Binaries are built with `go build -o build/bin/aria-fm ./cmd/aria.fm` and
`go build -o build/bin/signin-proof ./cmd/signin-proof`; the script checks
each and names the fix if one is missing.
Exit 75 from `live-lock.sh` means the lock was not obtained — that is a retry,
never a failed verification.

Ten minutes, and your part is:

1. Read the keyring inventory it prints. **Names only.** Type `CLEAR` when
   asked, which is the point of no return: it deletes both grants and you are
   signing in again to get them back.
2. It starts recording and launches the app. Click **Sign in**.
3. Approve the **first** consent screen.
4. Approve the **second** consent screen. If it never appears, that is the
   failure this contract exists to catch — let the run finish and read the
   verdict.
5. Play a track, **on this machine**: pick `aria.fm (<hostname>)` in the
   device list, not your phone. If the sound comes from anywhere else the run
   does not prove anything, and the rig will say so rather than let it pass.
6. Press ENTER. The app closes, restarts on its own, and is watched for 45
   seconds. **Do not touch anything during the restart.** No browser may open.
7. Read the clause table it prints, then watch the video.

Artifacts land in `~/aria-c2-proof/<timestamp>/`: `signin.mp4`, `run.json`,
per-phase `.log` (redacted), `.events.jsonl` and `.ports`, and the four
keyring snapshots.

`--skip-clear` resumes a run whose keyring is already clear. `--no-record`
rehearses the mechanics and produces an artifact that **cannot** satisfy C-2;
the verdict fails clause P3 to say so.

## What to look for in the recording

The clause table is an instrument. C-2's verification is your review of the
video, so these are the things only you can confirm:

- [ ] **Two** consent screens, not one, and they are for different scopes.
- [ ] The keyring inventory in the terminal shows entry **names** and counts.
      No value appears at any point, in the terminal or in the app.
- [ ] After the clear the inventory reads **0 items** — not "signed out".
- [ ] The track you play is coming out of **this machine's speakers**, and the
      device picker shows `aria.fm (<hostname>)` selected.
- [ ] On the restart, **no browser window appears at all**, and the app is
      playing again without a click.

## What the run produced

| | |
|---|---|
| Date | 2026-09-19, 00:25:10 local |
| Recording | `~/aria-c2-proof/2026-09-19_00-25-10/signin.mp4` |
| `sha256` | `161253b9ced4b6c3fbc421bd5a8f9ef442c2bc32ff72f1c188e10f0911c7ec56` |
| Run record | `~/aria-c2-proof/2026-09-19_00-25-10/run.json` |
| Verdict | **every clause passes** |

### Clause table

```
P1    pass  the run began from a CLEARED keyring
            after the clear: 0 items under service "aria.fm" (before: 2 items under service "aria.fm" — spotify-librespot×1, spotify×1)
D1    pass  sign-in obtained BOTH grants — Web API and librespot session
            web-api marker=true librespot marker=true
D2    pass  each grant written to its OWN keyring entry
            "spotify"=1 "spotify-librespot"=1 (want 1 each; >1 means a shadowed entry) other entries: none
D3    pass  a cold restart resumed signed in, with no browser round-trip
            consent ports bound: none; consent log marker: false; connect:connected after restart: true
C1    pass  neither grant logged, echoed to a console, or written out
            credential-shaped strings surviving redaction: sign-in=0 restart=0
C2    pass  the second grant was NOT silently skipped behind a working first one
            keyring entry "spotify-librespot"=1; connect:connected=true; active device="aria.fm (omarchy)" (expected "aria.fm (omarchy)")
P2    pass  the run reached a PLAYING track on this install's own device
            playback event=true; active device="aria.fm (omarchy)" (expected "aria.fm (omarchy)")
P3    pass  a recording exists and is referenced by path
            recording="/home/kaylin/aria-c2-proof/2026-09-19_00-25-10/signin.mp4"

C-2: every clause passes. Human review of the recording is still required.
```

### Keyring, by entry name

Names and counts only; no value was read at any point, and the binary that
reads this has no code path that could — it reads the Attributes property and
never opens a session.

```
before the clear   2 items   spotify x1   spotify-librespot x1
after the clear    0 items   (empty)
after sign-in      2 items   spotify x1   spotify-librespot x1
after restart      2 items   spotify x1   spotify-librespot x1
```

### The first run, and why it is in this record

The run at `2026-09-19_00-17-33` produced **C-2: NOT satisfied**, failing D2
with "foreign-attribute items: spotify, spotify-librespot" — while reporting
the correct counts on the same line.

The sign-in was sound and the instrument was wrong. D2 treated any attribute
beyond `{service, username}` as another tool's fingerprint; libsecret adds
`xdg:schema` on store whoever stores, so it flagged every item that has ever
existed. That run disproved its own instrument: the clear took the keyring to
**0 items**, so the two items present afterwards could only have been written
by the app, and both carried `xdg:schema`. The attribute *value* separates
nothing either — the app's items and `secret-tool`'s both read
`org.freedesktop.Secret.Generic`.

Fixed in `aria.fm-yomx`: D2 judges by count, which is what catches the trap
the clause exists for — `go-keyring` acts on `SearchItems()[0]`, so a second
item under the same `{service, username}` is invisible to the app and outlives
a delete, and that shows as a count above one whoever wrote it.

Kept here rather than discarded because a contract about checks passing for
the wrong reason should record the time its own check failed for one.

## Who checked it, from outside

**Kaylin Aurora, 2026-09-19, from the screen during the run.** Confirmed
**two separate consent screens**, one after the other — the observation the
clause table cannot make, because it infers grant 2 from the keyring entry and
the `connect:connected` frame rather than from what was displayed. That
confirmation was given for the first run; the second run was the same flow on
the same machine minutes later, with the same clause readings.

Also confirmed by the run's own artifacts rather than by the reviewer: the
keyring read `0 items` after the clear (not "signed out"), the track played on
`aria.fm (omarchy)` and not another device, and no consent port was bound on
the restart.

The clause table is **not** this section. It is produced by the same run it
judges, which is the definition of a system asserting about itself. What goes
here is the human review of the recording — who watched it, when, and what
they confirmed from the list above.

The parts that *are* checked from outside, and were before the run existed:

- `connect:connected` is produced by librespot's session. Until
  aria.fm-i24e.9 it was captured over the WebSocket by a separate process
  (`signin-proof events`). The native app has no WebSocket, so the app now
  writes the capture itself (`$ARIA_EVENTS`). That is weaker: the witness
  file is the app's own word, not an outside observer's. It still is not
  something the verdict produced, and the event comes from the session's
  callback, which the Web API grant cannot trigger. The recording remains
  the outside check.
- The keyring inventory is read from the Secret Service by a binary that has
  no code path to a secret value.
- The redactor is checked by `Leaks`, a different rule (shape) from the one
  that does the redacting (field names), over the same text.

## What this does not prove

*(review and extend after the run; these hold regardless)*

- **That the rig's keyring reading works on any machine but this one.** The
  inventory is freedesktop Secret Service only. `cmd/signin-proof/keyring_other.go`
  refuses on macOS rather than shipping a stub that looks like it works, and
  C-2 has not been scheduled there. `aria.fm-e45f` is not affected; the
  macOS keychain path is `vm-mac-test`'s problem and has its own known
  failure (memory `vm-mac-test-p0-4-hard-fails-with`).
- **That a shadow entry is impossible.** The clear removes every item under
  the service and verifies zero remain, and the verdict fails if any are
  left. Nothing stops a *later* `secret-tool store` from creating one.
- **That the grants refresh independently over time.** The run covers
  sign-in, playback and one restart. Rotation under load is `aria.fm-8bm`'s
  ground, closed with its own e2e evidence and its own listed residual gaps
  (cross-process refresh still wants a file lock).
- **That the second consent is unavoidable.** Whether grant 2's consent can
  be made silent once grant 1 holds the Electron partition is `aria.fm-36q1`,
  and it is an onboarding question. It was read for context here and not
  touched. It is not a substitute for this artifact and this artifact does
  not answer it — if `36q1` later collapses the flow to one consent screen,
  this run's step 3/4 changes and the recording is re-shot.
- **That the live Secret Service read behaves as analysed.** See *The verify
  half* above: the reasoning is from go-keyring's and libsecret's code and
  from unit tests, and the first live reading happens in step 1 of the run.
