# Audit closure: the gap list that outlived the remediation

`aria.fm-obl4` closed all six workstreams and 75 work items. `aria.fm-rop9`,
the audit itself, is still open, because five findings from its GAPS list were
never discharged — they were made honest instead of made true.

That was the right call at the time. `aria.fm-t0si` reopened four features that
had been closed carrying their own "NOT YET VERIFIED" note, moved the untried
test from a `bd remember` blob onto the ticket, and gated each one. `aria.fm-dsvh`
had its blocker recorded rather than papered over. Nothing here is a regression;
this is the part that was deferred with its reasons written down.

## What changed since, and why this is workable now

Three of the five were human-only in September because the tooling to do them
from an agent did not exist. It does now, and it was built by the remediation:

- `aria.fm-n3vh` installed `/usr/local/sbin/aria-netcut` with a scoped sudoers
  rule, so a real connectivity outage is a passwordless command.
- `aria.fm-tebo` built `scripts/outage-observe.mjs`, which attaches a browser to
  a live authenticated session and records every WebSocket frame. It already
  takes the `--play` flag that `aria.fm-a8t` needs, and that run has never been
  made.
- `aria.fm-amj2` and `aria.fm-qcdr` — the two blockers `aria.fm-dsvh` names in
  its own dependency — both closed.

So `aria.fm-a8t` is no longer a human action. Its gate says so explicitly, and
the gate text is now out of date in the agent's favour.

## Work items

Each branch is cut from `feat/audit-remediation-closure` and merges back into it.
`main` sees one merge, not five.

| Branch | Beads | Gate to close | Needs the live app |
|---|---|---|---|
| `audit/a8t-reconnect-proof` | `aria.fm-a8t`, `aria.fm-o8dt` | `aria.fm-7j8b` | yes |
| `audit/80l-cache-cap-proof` | `aria.fm-80l` | `aria.fm-lq8r` | yes |
| `audit/lyrics-live-proof` | `aria.fm-ota`, `aria.fm-b1h` | `aria.fm-wqkx`, `aria.fm-9jp2` | yes |
| `audit/dsvh-mac-update-closure` | `aria.fm-dsvh` | — | no |
| `audit/rop9-audit-closure` | `aria.fm-rop9` | — | no; runs last |

`aria.fm-ota` and `aria.fm-b1h` share a branch because they share a run: one
track with synced lyrics answers both, and splitting them would mean signing in
twice to ask one question.

## The live lock

Three of these need a running aria.fm with a real session, and they are being
worked in parallel. Only one may run at a time — port 34115, the shared
`~/.config/aria.fm` profile, one Spotify account, and a token refresh race that
costs a human re-sign-in to recover from (`aria.fm-8bm`).

Wrap anything that launches or drives the app:

```
scripts/live-lock.sh -- task dev
scripts/live-lock.sh -- node scripts/outage-observe.mjs out.json ap 120 --play
scripts/live-lock.sh --status
```

Exit 75 means the lock was not obtained inside the timeout. That is a retry, not
a failed verification, and it must never be recorded as one.

## What a finish looks like

A run that disproves the feature is a success for this effort. Three of these
tickets were closed once already on the strength of nobody having looked; the
value is in the looking, not in the closing. An item that ends with the issue
still open, a defect written down and a proof artifact showing how it was found
has done its job. `aria.fm-tebo` is the worked example — it went looking for a
banner, found that nothing fires at all, and that answer became `aria.fm-o8dt`.
