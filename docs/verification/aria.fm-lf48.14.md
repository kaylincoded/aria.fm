# aria.fm-lf48.14 — migration baselines (M0d)

The comparison point for every Providers SDK phase, taken before any code
moves.

## Baseline commit

`1baeaf2fbedd92d138110904bfa7bbf12c1245f4` on `develop`, with a clean working
tree. Its code matches the epic branch at the start of M1. The frontend was
rebuilt from that commit before both captures, and the probe's binary is
`-tags production` (sha256 `de69a3f987104f21…`).

## Files

All under `docs/verification/baselines/M0d/`:

| File | What it is | sha256 |
|---|---|---|
| `probe-surface.txt` | `scripts/probe-surface.sh` transcript | `8c7ef58ad84111f1b4cd02dd723bf17ae69253042e6ee90b66a742ffcbdf9da4` |
| `probe-surface.json` | the same run as JSON | `ce75ba7e6382c1f01304d7f604263529bd92fe11e63ced55a1998bf8a68e7f8a` |
| `perf.json` | `scripts/perf-harness.sh --samples 7` run, with raw samples | `5a4e29ac5cbbc8854b14289392b7e879d0f4402922300ce08f4d8b0e3ac02845` |
| `perf.txt` | the same run as a table | `66201750c2ceffe6bcbf3062c9872d039f2afd5689eb6b61d75911082e329db4` |

Two more values are held at the baseline:

- **API golden:** `cmd/aria-server/testdata/api-surface.txt`, 87 endpoints,
  sha256 `b8291fd240cbe83fdc2f76ef0b5e0db63916459d2b47e7446359a1504a7fb0ac`.
  The plan's M10 requires it unchanged since this baseline.
- **Provider-boundary floor:** 1693.

## Surface probe: 33 passed, 0 failed, 0 known gaps

Gate (2) says a phase's probe "matches the M0d baseline row for row". Some
fields change on every launch: each row's `origin` and `note` carry the
scratch port and the CSP nonce, and the header carries the date and binary
hash. So a row match means these fields:

```
F='.results[] | {case, request, status, expected, outcome}'
diff <(jq -c "$F" docs/verification/baselines/M0d/probe-surface.json) \
     <(jq -c "$F" artifacts/probe-surface-<sha>.json)
```

Checked: a second probe run on the same commit gave identical rows by this
filter, all 33.

## Performance: 7 samples, retries none

| metric (ms) | median | min | max |
|---|---:|---:|---:|
| first_audio.cold | 2152.6 | 2045.0 | 2626.5 |
| first_audio.warm | 1171.2 | 1154.2 | 1207.6 |
| library.cold | 1591.1 | 1461.2 | 2497.9 |
| library.warm | 1785.3 | 1356.0 | 1950.9 |
| search.cold | 700.8 | 570.7 | 862.5 |
| search.warm | 694.3 | 538.6 | 750.1 |

The per-call rows are in `perf.txt`.

These numbers are a record, not the gate. Since lf48.13, each phase is gated
by `scripts/perf-harness.sh --base <phase base>`. That compares the phase's
base and head sampled alternately in one session, because Spotify's latency
drifts by more than 10% within an hour. What this baseline still gives is
drift across the whole migration: a run on M10's head against this file
(`go run ./cmd/perf-harness compare docs/verification/baselines/M0d/perf.json
<run>.json`) shows how far the numbers moved overall, with the network's
drift in between folded in.

## What this does not prove

- **One account, one machine, one network, one evening**
  (2026-10-02, about 22:44 UTC).
- **The probe is the local surface only.** It covers origin and credential
  policy, the CSP, and the served bundle. It doesn't exercise playback or
  library behavior. Real-account verification of those stays with gate (6),
  a human in the running app.
