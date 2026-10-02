# aria.fm-lf48.2 — M1: host scaffolding and sign-in through the provider

## What was claimed

The scope was settled with the user on 2026-10-02: scaffolding plus the
Auth role. The plan's version couldn't be built as written. The registry
refuses a declared role with no code behind it, and none of Spotify's role
code had moved. Scaffolding alone also couldn't lower the boundary count.

**Core (aria.fm, `170ee05`)**

- `cmd/aria-server/providers.go` registers official providers from one
  explicit list (D7) into an `aria.fm/sdk/host` registry.
  - Linked providers are bound to `linkedSigner`, the SHA-256 of
    `aria-fm-release.pub`. The build that contains them is what vouches
    for them.
- `internal/secretstore` is the OS keyring as the host's `SecretBackend`.
  - Entries are named `providers/<id>/<key>` under service `aria.fm`.
  - The pre-provider entries are reachable by their own names
    (`LegacySecretBackend`).
  - The keyring-unavailable classifier moved here from `internal/auth`,
    with its tests.
- The App signs in and out through the provider's Auth role, as the host
  hands it out (guarded, D3).
  - `app.ConnectSignIn` is a function, not a method. Every exported `*App`
    method is an endpoint, and the golden caught a first version that
    added `SetSignIn` to `/api`.
  - `SignIn` opens the first consent page from `BeginSignIn`, opens the
    second when a poll hands it out, and returns at the account.
  - The Web API client and the librespot session still read their tokens
    from the provider's grant managers directly, until their phases.
- `internal/auth` is gone. The 9 Spotify probe commands use the provider's
  `auth` package over `secretstore.ForProvider`.
- `settings.json` gains a `providers.<id>` namespace (D9).
  - It is kept beside `Settings`, not in it, so it never reaches the
    frontend and the frontend contract is unchanged.
  - **No key moves yet.** `cache` is librespot's and moves with it in M6.
    Moving it now would mean core code naming Spotify's settings.

**Provider (aria.fm-provider-spotify, `5f6c372` and `c743571`)**

- `auth/` is the former `internal/auth`, storing through `host.Secrets`.
  The package can no longer reach the OS keyring at all.
- `Provider` implements AuthService. It runs two consents in order, each on
  the loopback address Spotify pins for its client id, so the provider
  listens itself and the host polls.
- The manifest declares only the roles implemented, Auth for now. The full
  target manifest stays in code.

**SDK (aria.fm-sdk, `a9eec1a` and `b11e910`)**

- `CompleteSignInResponse.open_url` carries a further consent, and `poll`
  covers browser flows the provider receives itself.
- `Registration.LegacySecrets` claims pre-provider secret names, which must
  be the id or start with `id-`. They are **aliased, not moved.**
- `ErrSecretsUnavailable`; `ScopedSecrets` for tools.

## A design error caught before it shipped

The first version of legacy secrets *moved* the old keyring entries into the
provider's space and deleted the originals. Before running any gate against
the real keyring, I traced what happens when an older build runs after a
newer one: the installed app, or the base side of the perf gate. The older
build finds no token and is signed out.

Copying without deleting would have been worse. Spotify rotates the refresh
token on every refresh, and two builds refreshing two copies of one token
trip its reuse detection, which revokes the grant everywhere.

`b11e910` replaced the move with aliasing: claimed keys keep reading and
writing the old entries, so every build shares one copy. After every gate
run below, the keyring still holds exactly the three original entries
(`spotify`, `spotify-librespot`, `spotify-librespot-credentials`), once
each, and no `providers/…` copies (checked by entry name with
`secret-tool search --all`; no values printed).

## Phase gate

**(1) Endpoint golden: passes, no change to `api-surface.txt`.**

```
$ go test ./cmd/aria-server -run 'TestAPISurfaceMatchesGolden|TestFrontendRPCNamesAreRegistered'
ok  	aria.fm/cmd/aria-server
```

Red first, by accident and usefully: the first wiring added
`+ SetSignIn  (endpoint ADDED)`, which is why it became a function.

**(2) Probe parity: matches M0d row for row.** All 33 rows are equal by the
filter in `aria.fm-lf48.14.md`, at `170ee05` with `-tags production`.

**(3) Test suites: all pass.**

- `go test ./...` passes.
- `bun run typecheck` is clean, and `bun run test:unit` passes 237/237.
- `check-frontend-contract.sh` passes.
- `check-coverage.sh` passes (16 floored packages). The `internal/auth`
  floor line was removed in the same commit, with the reason in the commit
  message.

**(4) Boundary count: 1693 → 1689, −4.** Strictly below the previous phase,
so the gate is met.

- 57 lines left with `internal/auth`, and 53 came back.
- Most of the 53 are `providers.go` naming the Spotify provider, and the 9
  probe commands each importing it, about 3 lines apiece.
- The probes are Spotify-only tools that can't move to the provider repo
  until the internals they use do.

I first reported 1693 → 1679 and lowered the floor to 1679. That was a
measuring error. `check-provider-boundary.sh` ignores untracked files, and
`providers.go`, `internal/secretstore` and the new tests weren't committed
when I counted. CI counted 1689 and failed the push. The floor was corrected
to 1689 in `7be3cb5`, with the reason in its message. From now on, count on
a committed tree.

**(5) Perf gate: passes.** `scripts/perf-harness.sh --base origin/develop`
ran 7 interleaved samples per side, with no retries.

| metric | develop | M1 | change | p | |
|---|---:|---:|---:|---:|---|
| first_audio.cold | 2386.6 | 2164.3 | −9.3% | 0.649 | ok |
| first_audio.warm | 1154.2 | 1179.9 | +2.2% | 0.028 | ok (inside 10%) |
| library.cold | 1517.5 | 1640.1 | +8.1% | 0.261 | ok |
| library.warm | 1737.7 | 1690.6 | −2.7% | 0.739 | ok |
| search.cold | 711.8 | 617.3 | −13.3% | 0.875 | ok |
| search.warm | 633.2 | 631.4 | −0.3% | 0.649 | ok |

Warm first audio is +25 ms with p 0.028, likely real but well inside the
budget. Nothing in M1 sits on the playback path. The startup now registers
the provider before the managers exist, which adds a keyring read. Noted for
M6, where that path changes anyway.

**(6) Human verification: passed.** The user ran the epic build on their
real account on 2026-10-02 and confirmed each step:

- still signed in at launch, with the library loading and a track playing;
- sign-out lands on the sign-in screen;
- sign-in opened the first consent, then the second;
- after sign-in, library and playback worked, with aria.fm listed as a
  Connect device;
- a relaunch stayed signed in with no consent screens.

**Phase-specific: the namespace on a copy of a real profile.**
`TestRealProfileCopySurvives` ran with `ARIA_SETTINGS_COPY` set to a copy of
`~/.config/aria.fm/settings.json`. All five sections were kept and the
values were identical. The real file's sha256 (`0d190a7d…`) was the same
before and after.

## Failing first, by assertion

- **SDK:**
  - an alias-ignoring `Set` (old entry not rotated, a second copy written);
  - the prefix rule removed (`claim of "beta": <nil>`).
- **Provider:**
  - the second consent page handed out on every poll ("handed out
    twice");
  - sign-out keeping the credential ("librespot-credentials survived
    sign-out").
- **Core:** a settings save that drops the namespace ("an update dropped
  provider settings: null").

## What this does not prove

- **Sign-in end to end with Spotify is proven only by gate (6).** No
  automated test opens a consent page; automated tests use scripted roles.
- **macOS and Windows keyrings.** The classifier and its tests moved
  unchanged, and the backend is go-keyring as before, but no sign-in ran on
  either platform.
- **The probe commands** were built and not run.
