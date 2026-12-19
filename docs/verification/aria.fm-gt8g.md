# aria.fm-gt8g: port to mygo 1.0, verification record

## Baseline on v0.11 (aria.fm-gt8g.4)

- Commit: develop `05dcc8a8`, mygo v0.11.1, 2026-12-18.
- Run: `ARIA_SHOTS=<dir> scripts/go-test-shards.sh` (4 shards), exit 0,
  34 packages ok, **301 s** wall clock on the 16-core desktop.
- Screenshots: 637 PNGs (69 MB), kept outside git at
  `~/Projects/aria.fm-artifacts/mygo-port/baseline-v0.11-05dcc8a8/shots`.
  Per-file sha256 list in `shots.sha256` beside them; sha256 of that list:
  `dc3ec6f0faf223ad80deb8d73faefe107907945d1422384c01a89ad7e12ef4a3`.
- Every ported screen is compared against these; the suite is timed again
  the same way once the port's tests pass.
