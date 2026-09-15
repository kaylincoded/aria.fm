# aria.fm-zplm — the two dangling bead references, investigated

Investigation only; nothing was written to the tracker and no tracked file was
touched. Every claim below is reproducible with the commands quoted.

## Summary

| Dangling id | Cited where | Best candidate | Confidence |
|---|---|---|---|
| `aria.fm-3wq` | 6 sites in `internal/audio/eq/`, 1 in `docs/releases/v0.7.0.md`, commit trailer of `b1feb9a` | **`aria.fm-h1td`** — "EQ presets clip: boosts have no makeup headroom" | **High** |
| `aria.fm-nrm` | 1 site: inside `aria.fm-h1td`'s own description (**not** `aria.fm-3v0o`, as the audit says) | **`aria.fm-3v0o`** — "No volume normalization: source arrives full-scale and clips" | **High** |

Both ids resolve to nothing, and **neither has ever existed**:

```
$ bd show aria.fm-3wq   → Error fetching aria.fm-3wq: no issue found matching "aria.fm-3wq"
$ bd show aria.fm-nrm   → Error fetching aria.fm-nrm: no issue found matching "aria.fm-nrm"
$ bd --readonly sql "SELECT id,title FROM issues WHERE id LIKE '%3wq%' OR id LIKE '%nrm%'"   → (0 rows)
$ bd memories 3wq / bd memories nrm   → No memories matching
$ git log --all -S'"id":"aria.fm-3wq"' -- .beads/   → (no commits)
$ git log --all -S'"id":"aria.fm-nrm"' -- .beads/   → (no commits)
```

That last pair matters and rules out the audit's "renamed or deleted"
hypothesis: the JSONL export is committed on every bead change, so an id that
ever existed would appear in its history. Searching `.beads/` for the bare
strings `3wq` and `nrm` across all branches returns exactly one commit —
`56a0730`, which is the commit that added **`aria.fm-zplm` itself**, the task
asking for this repair. These ids were never assigned by the tracker. They were
written by hand (or by an agent) at the moment of citing, without reading back
the id the tracker had actually assigned.

---

## `aria.fm-3wq`

### Every reference site

All six code references were introduced by a single commit, `b1feb9a`
(2026-09-02 21:04:16 -0800), *"fix(eq): trim boosted curves so presets stop
clipping"* — confirmed by `git blame` on each line individually.

| File:line | Introduced by | What the surrounding text says the id means |
|---|---|---|
| `internal/audio/eq/eq.go:183` | `b1feb9a` | The int16 clamp "used to be the normal path, and with Aria's full-scale source it meant a preset like Rock (+5 dB) clipped every loud master (aria.fm-3wq)" — i.e. the authority for the makeup-trim design |
| `internal/audio/eq/eq_test.go:68` | `b1feb9a` | "Divide the output trim back out (aria.fm-3wq)" — why `TestBandCenterResponse` compensates for the trim |
| `internal/audio/eq/eq_test.go:110` | `b1feb9a` | "since aria.fm-3wq a boosting curve is scaled down so it cannot clip" |
| `internal/audio/eq/eq_test.go:215` | `b1feb9a` | "Both expectations carry the cascade's makeup trim (aria.fm-3wq)" |
| `internal/audio/eq/eq_test.go:280` | `b1feb9a` | "since aria.fm-3wq the cascade is trimmed to unity" |
| `internal/audio/eq/eq_test.go:298` | `b1feb9a` | Section header: "--- makeup attenuation (aria.fm-3wq) ---" |
| `docs/releases/v0.7.0.md:21` | `aed0d65` (2026-09-02 21:14:15 -0800, *"docs(releases): 0.7.0 notes, and version bumps"*) | The 0.7.0 "Equalizer presets clipped" bullet, prose lifted almost verbatim from `b1feb9a`'s commit message, ending `(aria.fm-3wq)` |
| commit trailer of `b1feb9a` | — | The commit's own attribution line is the bare id `aria.fm-3wq` |

Also described (not cited as authority) in the audit's own write-up:
`docs/planning-artifacts/audit-remediation/w5-bug-cluster.md:254,316,489,859`
and `docs/planning-artifacts/audit-remediation/PLAN.md:60,304`.

`grep -rno "aria\.fm-[a-z0-9]*" internal/audio/eq/` returns exactly two
distinct ids: `aria.fm-3wq` (6×) and `aria.fm-h1td` (1×, at
`eq_test.go:412`). That single `h1td` citation is the key to the whole thing.

### Why the candidate is `aria.fm-h1td`

Four independent lines of evidence, all pointing the same way.

1. **Subject match, exactly.** `aria.fm-h1td` is titled "EQ presets clip:
   boosts have no makeup headroom". Its description reports "audible clipping
   at any volume with the Rock preset active", cites `eq.go:173`'s
   intentional-hard-clamp comment, notes that rock is `+4/+3/+1/-1/-2/-1/+2/+4/+5/+5`
   dB, explains that aria has no headroom because librespot pins the Connect
   volume to `u16::MAX`, and proposes the fix: "automatic makeup attenuation —
   trim output by the maximum positive band gain (**or the measured peak filter
   response**)". `b1feb9a` implements precisely the parenthesised option, and
   `eq.go:183` is the comment explaining it.

2. **Timing: h1td was created 20 minutes before the fix commit.** `h1td` was
   created `2026-09-03T04:43:50Z` = 2026-09-02 20:43:50 -0800. `b1feb9a` was
   authored 2026-09-02 21:04:16 -0800. That is the ordinary flow — file the
   bug, fix it, cite it in the trailer — with the trailer carrying an id that
   was never the one the tracker assigned.

3. **The same package already cites `h1td` for the same work.**
   `internal/audio/eq/eq_test.go:412` says "librespot pins the Spotify-side
   volume to `u16::MAX`, so aria's PCM arrives with no headroom of its own
   (aria.fm-h1td)". That line came from `a5f3e11` (2026-09-13), the follow-up
   that proves the trim is actually applied, whose trailer reads
   `Refs: aria.fm-h1td, aria.fm-k55r`. So the identical subject matter is cited
   under `3wq` in the September 2 commit and under `h1td` in the September 13
   one.

4. **`h1td` was closed on the strength of exactly this code.** Its close reason
   (2026-09-13) reads: "the makeup trim exists in `internal/audio/eq/eq.go`
   (`makeupFor` scales the cascade so a boosted curve cannot exceed full scale,
   applied in `ProcessS16LE`), and `a5f3e11` adds the test that proves it is
   APPLIED rather than merely computed."

**Confidence: high.** The only thing short of certainty is that nobody can now
ask the author what they typed; every artifact points one way and none points
anywhere else. The two other EQ-adjacent beads are not plausible alternatives:
`aria.fm-q47y` (2026-08-13, "configurable 10-band parametric EQ in Settings")
is the feature that introduced the EQ, and `aria.fm-blkh` (2026-08-19, "Port
the 10-band EQ onto the post-refactor audio backend") is still open and is
about the backend port, not clipping.

### Suggested repair (not performed)

Replace `aria.fm-3wq` with `aria.fm-h1td` at all six sites in
`internal/audio/eq/`. That also satisfies w5-bug-cluster-12's stated acceptance
criterion — "`bd show <id>` resolves for every ID cited in
`internal/audio/eq/eq.go`" — and makes the package self-consistent with the
`h1td` citation already sitting at `eq_test.go:412`.

`docs/releases/v0.7.0.md:21` is the awkward one: the file is a source for the
**published** v0.7.0 release body, which already shipped carrying the dead id.
Editing the file now corrects the repo but cannot correct what GitLab is
serving. Correcting it anyway is still right — the file is what anyone reads
next — but it should not be recorded as having fixed the published note.

Commit messages (`b1feb9a`'s trailer) are immutable history and should be left
alone.

---

## `aria.fm-nrm`

### Every reference site

**Exactly one real citation, and it is not in tracked source at all** — it is
inside a bead description:

- **`aria.fm-h1td`, description, final sentence:** "Independent of
  `aria.fm-nrm` (normalization), which addresses the source level rather than
  the EQ stage."

Found with:

```
bd --readonly sql "SELECT id,status,'desc' FROM issues WHERE description LIKE '%nrm%'
  UNION ALL SELECT id,status,'design' FROM issues WHERE design LIKE '%nrm%'
  UNION ALL SELECT id,status,'notes' FROM issues WHERE notes LIKE '%nrm%'
  UNION ALL SELECT id,status,'close' FROM issues WHERE close_reason LIKE '%nrm%' …"
→ aria.fm-h1td | closed | desc
  aria.fm-zplm | open   | title      (the repair task itself)
```

Everything else that mentions `nrm` in the repo is the audit describing the
problem: `w5-bug-cluster.md:255,316,490,859` and `PLAN.md:60,304`, plus
`zplm`'s own row in `.beads/issues.jsonl`. Introduced by `447a588`
(2026-09-10, *"docs(audit): plan the delivery-audit remediation"*) and
`56a0730` (2026-09-11).

Since the only citation lives in the tracker rather than in a file, `git log -S`
finds no commit that introduced it. Its origin is instead datable from the
bead: `h1td` was created `2026-09-03T04:43:50Z`, so the sentence was written
then.

### Correction to the audit's own description

`PLAN.md:60` and `w5-bug-cluster.md:255,490` all state that `aria.fm-nrm` is
"cited inside `aria.fm-3v0o`'s own description". **That is wrong.** `3v0o`'s
description contains no bead citations at all (`bd show aria.fm-3v0o`, and the
SQL sweep above). The citation is inside `aria.fm-h1td`. The two beads were
created in the same second and are a matched pair, so the mix-up is an easy
one — but it matters here, because w5-bug-cluster-12's acceptance criterion
sends the repairer to `aria.fm-3v0o` to find a citation that is not there.

### Why the candidate is `aria.fm-3v0o`

1. **Subject match.** `aria.fm-3v0o` is titled "No volume normalization: source
   arrives full-scale and clips". Its description: librespot-ffi builds its
   player with `normalisation: false` while pinning the Connect volume to
   `u16::MAX`, so lossy-decode overshoot clips while the signal is still at
   unity. That is *precisely* "normalization … addresses the source level
   rather than the EQ stage".

2. **Created in the same instant as the citing bead.** Both `h1td` and `3v0o`
   carry `created_at = 2026-09-03 04:43:50 +0000 UTC` — one batch, two beads:
   the EQ-stage bug and the source-stage bug, with `h1td` explicitly
   disclaiming overlap with its sibling.

3. **The string itself looks like a mnemonic, not a typo.** `nrm` is
   "normalization" abbreviated. Unlike `3wq`, it does not resemble a mistyped
   random suffix — it reads as a placeholder written for a bead whose real id
   (`3v0o`) the writer had not read back.

4. **No competing candidate exists.** No issue in the database has
   normalization as its subject other than `3v0o` (searched titles for
   `%normalis%`/`%clip%`/`%EQ%`; the only hits are `q47y`, `blkh`, `3v0o`,
   `h1td` and three unrelated UI issues).

**Confidence: high** on the referent. Note what that does *not* settle: whether
the writer intended a bead that existed, or wrote a placeholder for one they
had just created. Given `3wq` has the same shape of error in the same session,
the second reading is more likely.

### Suggested repair (not performed)

The only fix is a bead write — editing `aria.fm-h1td`'s description to say
`aria.fm-3v0o` instead of `aria.fm-nrm`, or rewriting the clause as prose
("independent of the source-level normalization bug"). `h1td` is **closed**
(2026-09-13), so this is an archival correction, not a change to live work.
That is also why w5 marked this item human-owned: the session that found it was
forbidden from writing to beads.

No tracked file needs to change for `nrm` — but `PLAN.md:60` and
`w5-bug-cluster.md:255,490` should have their "cited inside `aria.fm-3v0o`"
claim corrected to `aria.fm-h1td` if those documents are treated as a record
worth keeping accurate.

---

## What this says beyond the two ids

Both dangling ids were produced the same way, in one working session on
2026-09-02/03: beads were created, and then the code, commit trailer and
sibling-bead cross-reference cited ids that the tracker had never assigned.
The tracker generates random short suffixes, so a cited id that was never read
back cannot be right by luck. The convention "attribute decisions to bead ids"
(`AGENTS.md`) has no read-back step, and nothing in CI checks that a cited id
resolves — `scripts/check-close-proof.sh` and the proof gate check close
reasons, not citations. A `grep -rno 'aria\.fm-[a-z0-9]\{3,4\}'` sweep over the
tree, checked against `bd show`, would have caught both on the day they were
written. That is a candidate follow-up, not part of this item.

## Commands used

```bash
grep -rn "3wq" --exclude-dir=node_modules --exclude-dir=.git .
grep -rn "nrm" --exclude-dir=node_modules --exclude-dir=.git .
grep -rno "aria\.fm-[a-z0-9]*" internal/audio/eq/
bd show aria.fm-3wq ; bd show aria.fm-nrm ; bd show aria.fm-3v0o
bd --readonly sql "SELECT id,title FROM issues WHERE id LIKE '%3wq%' OR id LIKE '%nrm%'"
bd --readonly sql "… description/design/notes/close_reason LIKE '%nrm%' …"
bd --readonly sql "SELECT id,status,created_at,closed_at,title FROM issues WHERE title LIKE '%EQ%' OR …"
bd memories 3wq ; bd memories nrm
git log -S'3wq' -- . ; git log -S'nrm' -- .
git log --all -S'"id":"aria.fm-3wq"' -- .beads/
git blame -L <n>,<n> -- internal/audio/eq/eq.go internal/audio/eq/eq_test.go
git show b1feb9a ; git show a5f3e11 ; git log -3 aed0d65
```
