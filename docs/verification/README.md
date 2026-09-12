# Verification records

A close reason carries the short form. This directory holds the long form, for
work whose proof does not fit on one line — a recording, a multi-step probe
run, a measurement with a method worth writing down.

One file per issue: `docs/verification/<bead-id>.md`.

## Why this exists

The delivery audit (`aria.fm-rop9`) found 44% of 219 closed issues carrying a
bare "Closed", and five features closed carrying their own "NOT YET VERIFIED"
warning. Those warnings were real and were written honestly — into
`bd remember` blobs, which no close path reads and no `bd` command
cross-references against an issue. The caveat and the status field lived in
different systems, and only one of them was visible.

So: proof goes where the issue is, in a form someone else can check.

## The short form

Every close reason carries one of three tokens. The hook in
`scripts/proof-gate.sh` refuses a close without one.

- `Proof:` — what was run, and what it showed.
- `Verified:` — who or what checked it, from outside the system that produced it.
- `WAIVED:` — why no proof is possible here.

`WAIVED:` is first-class, not a loophole. It is greppable and counted, which a
bare "Closed" was not. A rising waiver rate is a signal; the thing it replaces
was invisible.

## The long form

A record has five parts. `_example.md` is a real one.

1. **What was claimed** — the assertion being tested, in one sentence.
2. **How it was checked** — the exact command line, or the steps taken.
3. **What happened** — the output, or the path and `sha256` of a recording.
4. **Who checked it, from outside** — a different process, a different tool, or
   a person. An agent reading its own log is not verification.
5. **What this does not prove** — named plainly. This section is the point of
   the format. A record without it is claiming more than it earned.

## Rules that keep a record honest

- **Show the check failing first.** A gate that has only ever been green cannot
  be told apart from one that cannot fail. Where a red run was available, it
  belongs in the record next to the green one.
- **Recordings stay out of git.** They are large and they age badly. Reference
  them by absolute path and `sha256`, so a record names a specific file rather
  than "the video I made".
- **A build log is not evidence.** Production builds embed the frontend into
  the Go binary. The served hash is the evidence; the build log is the claim.
- **Device emulation is not device testing.** A desktop browser's mobile mode
  has already produced a false pass here.

## When a test has not been run

Do not write "NOT YET VERIFIED" into a note and close the issue. Create a gate:

```bash
bd gate create --blocks <id> --reason "<the exact test that has not been run>"
```

`bd close` then refuses with `blocked by open issues` until someone runs
`bd gate resolve`. The bypass — `bd close --force` — needs `WAIVED:` in the
reason, so taking it is a deliberate, recorded act rather than a quiet one.
