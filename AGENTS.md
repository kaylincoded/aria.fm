# Agent Instructions

This project uses **bd** (beads) for issue tracking. Run `bd onboard` to get started.

## Quick Reference

```bash
bd ready              # Find available work
bd show <id>          # View issue details
bd update <id> --claim  # Claim work atomically
bd close <id>         # Complete work
bd dolt push          # Push beads data to remote
```

## Working in a worktree

A fresh `wt switch --create` worktree is a clean checkout, and one build
input is not in git: `internal/librespot/embedded/librespot_ffi.so` (the
librespot-ffi cdylib, go:embed'ed on linux and darwin, so bare
`go build`/`go test` do not COMPILE without it).

`.config/wt.toml` stages it in a blocking pre-start hook. Project hooks
require the user's approval once per machine (`wt config approvals add`); an
agent must not approve them. Without approval, stage it by hand:

```bash
bash scripts/fetch-librespot-ffi.sh
```

## Working on the app (`cmd/aria.fm`, `internal/window`)

aria.fm is one Go executable: `cmd/aria.fm` starts it (`main.go`, and
`bootstrap.go`, the ordered list of what runs), and `internal/window` draws the
whole UI with MyGo's native `ui` package and calls `app.App` in-process. There is no frontend
directory, no Electron, no HTTP API and no Node or Bun in the build.
`docs/architecture.md` describes the structure.

- **Read `internal/window/PORTING.md` before writing UI code.** The UI is a 1:1
  port of the deleted TSX; PORTING.md says how the TSX maps onto MyGo and
  where a new page, panel, overlay, backend call or toast goes.
- **`internal/window/PARITY.md` is the parity ledger** against the old TSX, one
  row per source file, deliberate deviations included. A change that departs
  from the old behavior on purpose gets a row there with its bead id.
- **Backend calls never run on the main thread.** UI state belongs to it;
  use `load`, `s.run` or `s.do`, and come back through `update` /
  `win.Update`.
- **Tests:** `go test ./...` at the root. The `internal/window` tests take about 7 minutes, and on Linux they need Pango and fontconfig, or MyGo falls
  back to a stub text engine and the layout tests measure that instead
  (CI installs `libpangocairo-1.0-0 libpangoft2-1.0-0 fonts-dejavu-core`).
  `go test ./internal/window -run <Name>` for one test.
- **`ARIA_SHOTS=<dir>`** makes the harness tests write a PNG of each frame
  they check (`shot(t, …)` in `harness_test.go`). Look at them; a passing
  layout test is not evidence the screen looks right.
- **`go run ./cmd/aria.fm -fixture`** draws canned data with no account or
  network. Without `-fixture` it is the real player: it takes the
  single-instance lock and starts a Spotify Connect device on the signed-in
  account, so it collides with an aria.fm the user already has open.
- **`-profile NAME`** (or `ARIA_PROFILE=NAME`, which the `cmd/` tools read too;
  `task dev PROFILE=NAME`) runs a separate install beside the default one: its
  own sign-in, settings, caches, history, log, lock and Connect device, under
  `aria.fm-NAME` instead of `aria.fm`. Anything new the user has one of takes
  its name from `internal/profile` (aria.fm-lvd1).
- **`task lint`, `dev` and `test` restage the pinned cdylib** over a locally
  built one. Set `LIBRESPOT_FFI_LIB=<path>` for those to keep yours.
- Logs: `aria.log` in MyGo's logs directory (`~/.config/aria.fm/logs` on
  Linux, `~/Library/Logs/aria.fm` on macOS).

## Non-Interactive Shell Commands

**ALWAYS use non-interactive flags** with file operations to avoid hanging on confirmation prompts.

Shell commands like `cp`, `mv`, and `rm` may be aliased to include `-i` (interactive) mode on some systems, causing the agent to hang indefinitely waiting for y/n input.

**Use these forms instead:**
```bash
# Force overwrite without prompting
cp -f source dest           # NOT: cp source dest
mv -f source dest           # NOT: mv source dest
rm -f file                  # NOT: rm file

# For recursive operations
rm -rf directory            # NOT: rm -r directory
cp -rf source dest          # NOT: cp -r source dest
```

**Other commands that may prompt:**
- `scp` - use `-o BatchMode=yes` for non-interactive
- `ssh` - use `-o BatchMode=yes` to fail instead of prompting
- `apt-get` - use `-y` flag
- `brew` - use `HOMEBREW_NO_AUTO_UPDATE=1` env var

## Standing constraints

These bind every piece of work in this repo. They come out of the delivery
audit (`aria.fm-rop9`), which found that where a session could prove its work
with a unit test it did so thoroughly, and where proof needed a running app, a
real account or a second machine, the work was written, reported complete, and
closed unproven. The gap was never care — it was that no proof artifact was
ever required, so the boundary of the testing got drawn by convenience.

1. **An issue does not close without a proof artifact or an explicit waiver.**
   A close reason that says only "Closed" is an unverified claim wearing a
   completed status. It was 44% of them, and 73% in the month the audit was
   written.

2. **"NOT YET VERIFIED" blocks closure.** If an implementation note names a
   test that has not been run, that note *is* the outstanding work. It may not
   be inherited by a closed ticket. Five features were closed carrying their
   own warning, each naming the exact test nobody ran.

   **The mechanism is `bd gate`, not a comment.** Work whose implementation is
   finished but whose proof is outstanding stays **open**, with a gate naming
   the test:

   ```
   bd gate create --blocks <id> --reason "<the exact test, and how to run it today>"
   bd gate resolve <gate-id>      # once it has actually been run
   ```

   A gated issue does not appear in `bd ready`, so it stops being picked up as
   available work without being mistaken for finished. Put the test in
   `--acceptance` as well, in the invocation that works *now* — several of the
   original warnings named `wails3 dev`, which has not existed since the
   Electron migration, so the instruction they preserved was unrunnable.

   Closing past a gate needs `bd close --force` **and** `WAIVED:` in the
   reason, which `scripts/proof-gate.sh` enforces and
   `scripts/close-discipline.sh` counts. A waiver is a legitimate outcome;
   a rising waiver count is the same failure as a rising bare-close count
   wearing better clothes, which is why it has a column.

3. **Verification runs outside the system that produced the proof.** An agent
   reading its own log is not verification. A different process, a different
   tool, or a human is. A probe that calls the policy function directly
   re-tests what the unit tests already cover and would miss an unmounted
   guard entirely.

4. **A test may never be adjusted to make a change pass.** If a test fails,
   either the change is wrong or the test encoded the wrong behavior — and
   the second case needs saying out loud, not editing quietly.

5. **Silent failure is a defect in its own right.** A path that cannot succeed
   must say so. The macOS updater's whole cost was that its failure looked
   exactly like being up to date.

6. **Device emulation is not device testing.** A desktop browser's mobile mode
   has already produced a false pass here; only real hardware settles a
   mobile-rendering question.

7. **Report what happened, including the parts that did not.** Partial
   completion stated plainly is useful. Partial completion reported as done is
   the failure the audit exists to catch.

### What counts as proof

A gate that has only ever been green cannot be told apart from one that cannot
fail. **Demonstrate the check failing before you let it pass**, and put both
runs in the close reason. Every gate in `check:` was landed that way.

Close reasons carry one of three tokens:

- `Proof: <what was run, and what it showed>`
- `Verified: <who or what checked it, from outside>`
- `WAIVED: <why no proof is possible here>` — first-class and counted, not a
  loophole. A rising waiver rate is a visible signal; a rising bare-close rate
  was not.

Longer-form records live in `docs/verification/<bead-id>.md`. Recordings stay
outside git; reference them by path and sha256.

### Gates that run in CI

| Gate | What it refuses |
|---|---|
| `go test ./...` | Every package's tests, including the `internal/window` layout, end-to-end and parity tests (Pango-backed text layout on the Linux runner). |
| `go vet ./...` | What the whole of vet finds for the runner's own target, linux; `go test` runs a subset of it, and the cross gates below run the full one for darwin and windows only (aria.fm-i24e.25). |
| `golangci-lint` (the lint job, pinned v2.14.0; `task lint` locally) | Any finding of the default linters (errcheck, govet, ineffassign, staticcheck, unused) on linux/amd64, darwin/amd64, darwin/arm64 or windows/amd64; the tree reads zero. An ignored error is written `_ =` at the call, and a deliberate staticcheck pattern carries `//nolint:staticcheck // reason`; `.golangci.yml` excludes nothing (aria.fm-i24e.29). |
| `scripts/check-librespot-events.sh` | An FFI event tag the pinned librespot-ffi emits that `internal/librespot/bindings.go` does not bind (it would arrive as "unknown librespot event" and be dropped), or one bound to the wrong number. |
| `scripts/check-coverage.sh` | A package below its floor in `scripts/coverage-floors.txt`; a floored package that stops reporting coverage; a floored package whose tests were deleted. Lowering a floor is a one-line diff that needs a reason in the commit message. |
| `scripts/check-provider-boundary.sh` (and its `.test.sh` fixture table) | Provider-specific lines in `app internal pkg cmd` that differ from the floor in `scripts/provider-boundary-floor.txt`, in either direction (ADR 0001). A reduction lowers the floor in the same commit with `--lower`; raising it needs a reason. |
| `scripts/proof-gate.test.sh` | The close-discipline gate's own fixture table. |
| `scripts/fetch-librespot-ffi.test.sh` | A cdylib download that does not match its pinned sha256, a forged cache stamp, a missing or stale pin. |
| `scripts/pushed-files.test.sh` | The pre-push hook misjudging what a push contains (it once answered "nothing" for every first push of a branch). |
| `scripts/signin-proof-run.test.sh` | The sign-in rig's fixture table. The live run (`scripts/signin-proof-run.sh`) drives the native app, with its event capture on `$ARIA_EVENTS` (aria.fm-i24e.9). |
| `scripts/live-proof-run.test.sh` | The live proof rigs' fixture table: the lock guard, and each rig's recorded passing and failing runs replayed through the verdicts. The live runs (`scripts/live-proof-run.sh outage\|soak\|transport\|cachecap\|lyrics\|playshape`, `--dry-run` to rehearse) start the native app with its rig log on `$ARIA_RIG_LOG` (playshape opens it windowless through `cmd/play-shape`, a release pre-flight, aria.fm-9soz) and end in `live-proof <rig> DIR`, whose arithmetic `internal/liveproof`'s tests hold (aria.fm-i24e.12). |
| `scripts/check-close-proof.test.sh` | The close-proof backstop's fixture table. The check itself (`scripts/check-close-proof.sh`) reads the issue database, which is not in git, so the pre-push hook runs it locally: it blocks a push while any close since 2026-09-13 lacks `Proof:`, `Verified:` or `WAIVED:` (aria.fm-7qpv). |
| `scripts/release-manifest.sh --self-test` | A reordered asset classification (the arm64 AppImage also matches the generic pattern). |
| `scripts/copr-bump.test.sh` | `publish-copr.sh` pushing a version bump to main (without CI) that touches more than the RPM spec and the metainfo, did not take, failed its check, or would drop a commit that reached main first (aria.fm-rac3). |
| `scripts/verify-release-signatures.sh --self-test` | The signature sweep no longer able to read the trust anchor out of the source, or its link check passing a dead link, a link outside the package or a link that loops (aria.fm-r13l). |
| Cross-compile | `GOOS=darwin` (amd64, arm64) and `GOOS=windows` builds with `CGO_ENABLED=0`, the only merge-time darwin and windows protection. |

Run by hand, not in CI:

- `scripts/ci-local.sh` runs the **real CI job in the real CI image**, via
  gitlab-ci-local (run through `bunx`, so the machine needs bun) + docker.
  Pushes have gone red because a check passed on a developer machine and
  failed in the container (go1.27.1 against go1.26.8 statement counting was
  one), and none of it was visible locally.

  **This is wired as a pre-push hook**, so it runs whether or not anyone
  remembers it. Run `scripts/install-hooks.sh` once after cloning — hooks are
  per-clone config and cloning does not bring them. A push touching only
  documentation skips the run; anything touching code does not. The escape is
  `SKIP_CI_LOCAL=1 git push`, deliberate and greppable rather than silent.

  beads owns `core.hooksPath` and does **not** chain to `.git/hooks`,
  `.beads/hooks/pre-push.d` or `.githooks` — all three were tested and none
  fire. So `.githooks/pre-push` invokes `bd hooks run pre-push` itself before
  anything else, honoring its exit codes, and nothing beads does is lost.
- `scripts/verify-release-signatures.sh <tag>` sweeps the published registry
  for unsigned artifacts. It shares no asset list with `sign-release.sh`,
  which verifies only what it just signed. `publish-aur.sh` and
  `publish-copr.sh` both refuse to run until it passes — publishing to a
  package repo is an announcement, and nothing is announced until every
  published asset verifies.

### Things that are not true of this repo

- Release signing uses a password-protected minisign key held offline.
  **Agents structurally cannot sign.** Any step needing a signature is
  human-owned, and so is anything needing real macOS/Windows hardware, root,
  or interactive OAuth consent.
- The macOS dmgs are not built in CI. They are cut on a Mac with
  `scripts/package-native.sh <tag> mac` (Developer ID signing, notarization,
  `scripts/verify-mac-signature.sh`) and uploaded by hand.
- The build commands are the Taskfile's: `task dev` (stage the cdylib,
  `go build -o build/bin/aria.fm ./cmd/aria.fm`, run it; `task dev
  VERSION=v0.7.4` links a version in), `task test`, and `task build`
  (`scripts/package-native.sh` for the host OS).
- The product is **aria.fm**. Never bare "aria" in anything a user reads.
- Attribute decisions to bead ids in comments, never to people.

## The coverage ratchet

`scripts/check-coverage.sh` runs in CI and fails when a floored package drops
below its floor, stops reporting coverage at all, or has its tests deleted.
The floors live in `scripts/coverage-floors.txt`.

It is a ratchet, not a report. Nothing measured coverage in CI before it, and
the audit found coverage inverted toward the packages that were pleasant to
test — a number nobody gates on is a number that drifts.

**Raising a floor is free.** When you add tests:

```
scripts/check-coverage.sh --show      # what it measures now
scripts/check-coverage.sh --reseed    # rewrite the floors from measurement
```

**But reseed from the container, not from your machine.** The floors were
seeded in CI's image, and a developer machine can measure differently: when
they were seeded, go1.27.1 on the desktop and go1.26.8 in the container
counted statements differently, by more than the script's epsilon:

| package | desktop | container |
|---|---|---|
| `app` | 27.4 | 26.7 |
| `internal/imgproxy` | 88.7 | 87.0 |
| `internal/mpris` | 14.9 | 13.6 |

So a local `--reseed` can write floors CI cannot meet, and the next push
fails on packages that did not regress. Prefer raising the one floor you
earned, by hand. The pre-push hook runs the real job in the real image, so a
push is the cheapest way to find out what the container actually measures.

**Lowering a floor is a reviewed one-line diff with a reason in the commit
message.** Not forbidden — forbidding it outright is how a rule gets deleted
the first time it is inconvenient — but it has to be deliberate and legible.
Two lowerings are legitimate and look nothing alike:

- **Deleting a well-tested package.** The repo total falls because covered
  code left, not because coverage got worse. Remove that package's floor line
  rather than lowering the rest.
- **Splitting a package.** Coverage redistributes; reseed both halves and say
  so.

And one is not: **a floor lowered so a red pipeline goes green.** That is the
failure the ratchet exists to catch, and it is indistinguishable from the
legitimate cases unless the commit message says which one it is. If you find
yourself lowering a floor to unblock a push, the honest move is to say the
tests are missing and leave it red.

Deleting dead code *raises* coverage, which the ratchet accepts silently —
the seam to watch is the opposite direction.

<!-- BEGIN BEADS INTEGRATION v:1 profile:minimal hash:ca08a54f -->
## Beads Issue Tracker

This project uses **bd (beads)** for issue tracking. Run `bd prime` to see full workflow context and commands.

### Quick Reference

```bash
bd ready              # Find available work
bd show <id>          # View issue details
bd update <id> --claim  # Claim work
bd close <id>         # Complete work
```

### Rules

- Use `bd` for ALL task tracking — do NOT use TodoWrite, TaskCreate, or markdown TODO lists
- Run `bd prime` for detailed command reference and session close protocol
- Use `bd remember` for persistent knowledge — do NOT use MEMORY.md files

## Session Completion

**When ending a work session**, you MUST complete ALL steps below. Work is NOT complete until `git push` succeeds.

**MANDATORY WORKFLOW:**

1. **File issues for remaining work** - Create issues for anything that needs follow-up
2. **Run quality gates** (if code changed) - Tests, linters, builds
3. **Update issue status** - Close finished work, update in-progress items
4. **PUSH TO REMOTE** - This is MANDATORY:
   ```bash
   git pull --rebase
   bd dolt push
   git push
   git status  # MUST show "up to date with origin"
   ```
5. **Clean up** - Clear stashes, prune remote branches
6. **Verify** - All changes committed AND pushed
7. **Hand off** - Provide context for next session

**CRITICAL RULES:**
- Work is NOT complete until `git push` succeeds
- NEVER stop before pushing - that leaves work stranded locally
- NEVER say "ready to push when you are" - YOU must push
- If push fails, resolve and retry until it succeeds
<!-- END BEADS INTEGRATION -->
