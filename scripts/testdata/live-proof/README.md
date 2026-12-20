# Recorded runs for the live proof rigs

One directory per rig and outcome, `<rig>-pass` and `<rig>-fail`, each in
the exact formats a real run of `scripts/live-proof-run.sh <rig>` leaves:
`run.json`, `rig.jsonl` (the app's `$ARIA_RIG_LOG`; the play-shape rig writes `shapes.jsonl` from its own driver, `cmd/play-shape`, instead), and for the audio rigs
`rms.txt` (ffmpeg's ametadata dump of `audio.wav`) and `rms-live.jsonl`
(`live-proof rms`), plus the `aria.log` slices and `settings.json`
snapshots the rig reads.

They are synthetic: no run here may use a real account (aria.fm-i24e.12),
so they were generated to the formats, with the timings of the recorded
0.8.x runs the old rigs' tests used. They are what `--dry-run` decides,
what `cmd/live-proof`'s replay tests and `scripts/live-proof-run.test.sh`
replay, and the shape a first real run should resemble. Each `-fail` is
the defect its rig exists to catch:

| run | the defect |
|---|---|
| outage-fail | unreachable reported 41s after the cut, and the readout echoing a position under the strip |
| soak-fail | 20s of silence mid-track, playing still claimed, no stop event (aria.fm-2ve's swallow) |
| transport-fail | a capture that does not hear the app: volume 0 is not silent, the ladder moves nothing |
| cachecap-fail | Apply toasted and restarted, and the disk and the new session kept the old cap |
| lyrics-fail | lines arrived and drew, and they are not the track's |
| playshape-fail | a bare list of tracks refused with 403 "Restriction violated" and nothing played (aria.fm-4n0l) |

They sit under `scripts/` rather than beside the Go code because they carry
the provider's URIs and banner text verbatim, as the app writes them.
