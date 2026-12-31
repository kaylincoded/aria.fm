# aria.fm-dpa4.9: kept audio keys, live proof

Run 2026-12-31 on the desktop (x86_64), on the owner's main account, by
`cmd/key-proof`: it opens the app as the window does, minus the window,
and plays the account's first liked songs one by one. Key traffic is read
from the engine's own log (`RUST_LOG=librespot_core::audio_key=debug,
librespot_playback::player=debug`): "Asking for the audio key" is a request
on the wire, "Opened <song> with its remembered key" is a kept key used.
Builds: aria.fm epic/morning-build cea2c8c4 + this commit; librespot fork
feat/remember-keys e7dd5db, then 6f3ebe4; librespot-ffi feat/remember-keys
974c0e9. Logs: `/home/kaylin/Projects/aria.fm-artifacts/key-proof/20261231T0937` (sha256 below).

| run | what | songs played | key requests | kept keys used | median / max start |
|---|---|---|---|---|---|
| cold | every kept key dropped first; 5 s a song | 8/8 | 9 (8 songs + 1 at session start) | 0 | 423 / 1228 ms |
| warm | the same 8 songs, keys kept | 8/8 | 1 (session start, a song not played before) | 8 | 292 / 849 ms |
| spoil | every kept key resealed as a wrong one | 8/8 | 9; 8 wrong keys caught and dropped | 0 | 405 / 443 ms |
| warm2 | warm again, engine log on | 8/8 | 1 (session start) | 8 | 353 / 944 ms |
| rapid | 12 songs, 1 s each (8 kept, 4 new) | 12/12 | 5 (4 new + session start), 0 refused | 8 | 1163 / 1369 ms |
| rapid2 | rapid again, after 6f3ebe4 | 12/12 | 1 (session start), 0 refused | 12 | 297 / 811 ms |

What it shows:

- A song played before starts with no key request: 8 of 8, then 12 of 12
  in a 1 s skip run. Before this change every one of them was a request.
- A wrong kept key never plays: the engine catches all 8 at the file's
  header, drops them, asks once each, and the song starts in 383-443 ms,
  no slower than a cold load (the acceptance asked for under 1 s over it).
- The first rapid run found a defect: a song with a kept key still waited
  out the run-of-skips window (about 0.9 s on every other song). Fixed in
  the fork's 6f3ebe4 (test red first); rapid2 is the same run after it.
- The extra request at each session start is the song the account's
  player loads on connecting, a different one each run, never played
  through this rig.

Not covered here: the window itself (key-proof drives the same App calls
without it), a second account, and the zenbook (aarch64).

Log sha256:

```
f2fb4a094a800adaaf217a94d9d4736c784c1d42a19db2c6c1bea2cb60fa41a8  cold.log
12c29f8cce993798ee44cdfb5e22e5b71f84131c3e0716dd62ee5caa5b4e683c  rapid2.log
e7d809c60363db04991c40116f36625c53b032c37bb4a19f03fac46193971843  rapid.log
57726e7a104d3e3e9c0850ab5a9aeaad7c1f4e094b98d7dcbabf4e1b6346c112  spoil.log
ac5d179d3cfb708a70b4be6bc3ce83bb2ffb2c2f5816fa5d5a6ad7a13ad9ad50  warm2.log
3456e83bb0e2fe46ea8649589743cd6b2dc6580f1d8d8d826633b6a8ff9b605f  warm.log
```
