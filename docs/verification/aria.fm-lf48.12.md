# aria.fm-lf48.12 — M0b: provider-boundary ratchet

**Date:** 2026-10-02 · **Branch:** `epic/providers-sdk`

## What landed

- `scripts/check-provider-boundary.sh`: counts tracked lines in `app/
  internal/ pkg/ cmd/ frontend/src electron/` that match
  `spotify|librespot|spclient|scdn` (case-insensitive, substring). It fails
  when the count is **above** the floor (new coupling) or **below** it (a
  reduction whose floor wasn't lowered in the same commit). It refuses
  (exit 2) when the floor file or a scope directory is missing.
- `scripts/provider-boundary-floor.txt`: floor **1693**, today's count.
- `scripts/check-provider-boundary.test.sh`: 15-case fixture table on
  throwaway repos.
- Both run in the `.gitlab-ci.yml` check job after `check-coverage.sh`.

Baseline per directory:

```
app            830
internal       464
pkg            15
cmd            185
frontend/src   192
electron       7
total          1693
```

"Liked Songs" (25 lines in `frontend/src`) is aria.fm vocabulary and matches
no pattern, so no allowlist was needed.

## Shown failing before passing (real tree)

| # | Change | Result |
|---|---|---|
| A | One `spotify` comment line appended to `pkg/types/spotify.go` | **exit 1**: "1694 … floor is 1693 (+1)"; the suggested `git diff develop … \| grep` found the added line |
| B | One matching line deleted from the same file, floor untouched | **exit 1**: "1692 … (-1) … lower the floor in this same commit" |
| C | File restored | exit 0, "1693 (floor 1693)" |

## The fixture table caught its own harness

The first run of the fixture table reported 8 passes and 7 failures, and the
passes were false. `local name=… dir="$WORK/$name"` expanded `$name` before
it was assigned, so every fixture path was empty, and the gate's
`PROVIDER_BOUNDARY_ROOT` fallback quietly checked the real repo instead.
Fixed by splitting the declaration. The harness now also refuses any fixture
path outside the scratch directory, so an empty path can't pass silently
again. Rerun: 15 passed, 0 failed.

Two smaller things fixed after the first real-tree run:
- Case A first exited 141. That was SIGPIPE from piping the output into
  `head`, not the gate.
- The over-floor message listed the last 20 matching lines as "where it
  grew", which shows nothing about what grew. It now prints the `git diff`
  command that does.

## Outside verification

The pre-push hook runs the real CI job in the CI image (`scripts/ci-local.sh`).
That run is recorded in the close reason.
