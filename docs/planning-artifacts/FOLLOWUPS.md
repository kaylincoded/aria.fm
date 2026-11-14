# What the audit left behind, and who owns it now

`aria.fm-rop9` closed on 2026-09-19 with five issues open. None of them is
unworked gap-list work: four of the five gap-list items closed on proof, the
fifth (`aria.fm-a8t`) closed nothing because the test was finally run and the
app failed it. These five are the effort's output.

They fall into two shapes, and the distinction matters when deciding what
"done" looks like.

## One real defect, seen from two sides

`aria.fm-o8dt` — a connectivity outage is invisible. `aria.fm-a8t` — the
reconnect banner never appears on a real drop. Same bug. `a8t` cannot pass its
own acceptance test until `o8dt` is fixed, so they are worked together and
`a8t` closes on `o8dt`'s proof, not on a second run of its own.

The measurement already exists and is unambiguous
(`docs/verification/aria.fm-a8t.md`): five live outages, discovery latency
357.7s, 530.8s, and never, against a 15s requirement. Run 3 blackholed every
Spotify host for fifteen minutes with audio playing and produced zero
`session:state` frames.

## Three things that were always missing and had nobody's name on them

`aria.fm-e45f` (C-1) and `aria.fm-tdrn` (C-2) are contracts that never had a
work item producing their proof. `obl4`'s own description said so on
2026-09-10; six workstreams closed without changing it. They are tickets now
rather than a line in a coverage matrix.

`aria.fm-q2w8` is the half of w2 that silently fell out of scope: the seams
landed and are real, the decomposition was never scoped, and `app/app.go` was
larger on 2026-09-18 (3789) than when the audit named it (3602).

> **Closed 2026-09-19**, not waived. `app/app.go` 3789 -> 1364 against the
> plan's 2,600, `aria.fm/app` 27.7% -> 45.3% (46.4% in the CI container)
> against its 35%, floor 23 -> 45 in the same commit as the tests. The record
> is [`docs/verification/aria.fm-q2w8.md`](../verification/aria.fm-q2w8.md),
> and its section 5 is the part worth reading: the line target was satisfiable
> with `sed`, and the coverage is not evenly earned.

**`e45f` closed on 2026-09-19.** C-1 is covered:
`docs/verification/aria.fm-e45f.md`, a recording plus the frame log plus an
independent capture of the PCM the app emitted, all over the same window. The
rig was `scripts/transport-proof-run.sh` (retired with the Electron app; the native
rebuild is `scripts/live-proof-run.sh transport`, aria.fm-i24e.12). It cost four lock windows of about two
minutes each, two of which were spent finding out that the first run's audio
channel was recording a microphone and its seek never moved. Checking C-1 back
against the three bare closes the backfill triage routed through it also cost
one of them its bucket — `aria.fm-2ve` is not covered and now has its own
ticket, `aria.fm-0fdd`.

## The live lock still applies

`e45f`, `tdrn` and `o8dt`'s verification each need the single app instance —
port 34115, one `~/.config/aria.fm` profile, one Spotify account. Wrap
anything that launches or drives it:

```
scripts/live-lock.sh -- task dev
scripts/live-lock.sh --status
```

Exit 75 means the lock was not obtained in time. That is a retry, not a failed
verification, and it must never be recorded as one.

`tdrn` is the exception that will not finish here. It requires interactive
consent in a desktop browser and a keyring clear that costs a re-sign-in.
An agent can build and prove the recording rig; the run itself is the user's.

**The rig is built** (`scripts/signin-proof-run.sh`, `cmd/signin-proof`,
`internal/signinproof`, all on `followup/c2-signin-proof`). The run is one
command and about ten minutes:

```
scripts/live-lock.sh -- scripts/signin-proof-run.sh
```

`docs/verification/aria.fm-tdrn.md` holds the procedure, what should happen at
each step of the sign-in path, and the blanks only the run can fill. `tdrn`
stays open until it is performed.

## What counts as finishing

Same rule the audit closure was held to. A disproof with a proof artifact is a
finished item, and `WAIVED:` with a stated reason is a first-class outcome —
`q2w8` says so explicitly, because deciding the 2,600-line target is the wrong
goal is legitimate and leaving it on the books unmeasured is not.
