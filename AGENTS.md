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

A fresh `wt switch --create` worktree is a clean checkout, and three build
inputs are not in git: `frontend/node_modules` (tsc — without it the first
Taskfile step fails with `tsc: command not found`),
`internal/librespot/embedded/librespot_ffi.so` (go:embed'ed, so bare
`go build`/`go test` do not COMPILE without it), and `electron/node_modules`.

`.config/wt.toml` installs them — the first two blocking, Electron in the
background because it pulls ~120MB most sessions never use. Project hooks
require the user's approval once per machine (`wt config approvals add`); an
agent must not approve them. Without approval, stage them by hand:

```bash
(cd frontend && bun install --frozen-lockfile)   # bun may need ~/.bun/bin on PATH
bash scripts/fetch-librespot-ffi.sh
```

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
| `go test ./...` | Includes `TestAPISurfaceMatchesGolden` — the `/api` route table exists nowhere else, since routes are reflected off `*app.App`. Deleting an exported method deletes an endpoint with no compile error. |
| | And `TestFrontendRPCNamesAreRegistered` — every `rpc<T>("Name")` in `backend.ts` must resolve to a registered method. |
| `scripts/check-frontend-contract.sh` | A WebSocket topic the frontend subscribes to that Go never names; a committed spec carrying `test.skip`/`.only`/`.fixme`. |
| `scripts/check-librespot-events.sh` | An FFI event tag the pinned librespot-ffi emits that `internal/librespot/bindings.go` does not bind (it would arrive as "unknown librespot event" and be dropped), or one bound to the wrong number. |
| `scripts/check-coverage.sh` | A package below its floor in `scripts/coverage-floors.txt`; a floored package that stops reporting coverage; a floored package whose tests were deleted. Lowering a floor is a one-line diff that needs a reason in the commit message. |

Run by hand, not in CI:

- `scripts/ci-local.sh` runs the **real CI job in the real CI image**, via
  gitlab-ci-local + docker. Two pushes went red because a check passed on a
  developer machine and failed in the container — go1.27.1 vs go1.26.8
  statement counting, and jsdom crashing on the Node that `golang:1.26-trixie`
  ships. Neither was visible locally.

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
- `scripts/probe-surface.sh` builds, starts a server on a scratch loopback
  port, and drives `cmd/surface-probe` against it from outside the process.
- `scripts/verify-served-bundle.sh <origin>` answers the question a build log
  cannot: is the bundle being served the one on disk?

### Things that are not true of this repo

- A production build embeds the frontend into the Go binary. **A build log is
  not evidence the new bundle is being served; the served hash is.**
- Release signing uses a password-protected minisign key held offline.
  **Agents structurally cannot sign.** Any step needing a signature is
  human-owned, and so is anything needing real macOS/Windows hardware, root,
  or interactive OAuth consent.
- `Taskfile.yml` is largely aspirational. The real flow is
  `cd frontend && bun run build`, then
  `go build -tags production -o build/bin/aria-server ./cmd/aria-server`,
  then `cd electron && npm start`.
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
seeded in CI's image, and a developer machine measures HIGHER — go1.27.1
against the container's go1.26.8 counts statements differently, by more than
the script's epsilon:

| package | desktop | container |
|---|---|---|
| `app` | 27.4 | 26.7 |
| `internal/auth` | 59.8 | 59.2 |
| `internal/imgproxy` | 88.7 | 87.0 |
| `internal/mpris` | 14.9 | 13.6 |

So a local `--reseed` writes floors CI cannot meet, and the next push fails on
half a dozen packages that did not regress. Prefer raising the one floor you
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
