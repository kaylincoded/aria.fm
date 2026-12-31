# aria.fm-9abh: a replayed song starts at once

Run 2026-12-31 on the desktop (x86_64), main account, by `cmd/key-proof
-mode warm -songs 8 -dwell 2s` (request to the player's "playing" event),
engine log with millisecond timestamps. Logs in `/home/kaylin/Projects/aria.fm-artifacts/key-proof/20261231T0937`.

Before (`timing.log`, fork 6f3ebe4 + ffi 103d8f0), one replayed song,
319 ms:

| step | ms |
|---|---|
| host's activate, ignored, still pushed the connect state and waited for it | 165 |
| a second push, then the load reached the player | 38 |
| extended-metadata request for the song | 115 |
| cached file + kept key + decoder | 1 |

Fixes: fork feat/fast-start 22f2b5c (an ignored command pushes nothing)
and e946528 (Track and Episode read a host MetadataCache first; refresh in
the background past a week; dropped on a failed load); ffi feat/engine-db
829853f (engine.db, SQLite, 20,000 most recent songs); aria.fm: Clear Cache
removes engine.db.

| run | engine.db | songs 2-8, request to playing |
|---|---|---|
| timing (before) | none | 314-427 ms |
| fill (22f2b5c + e946528, engine.db empty) | filling | 142-167 ms |
| fast (same build, engine.db filled) | kept | 9-35 ms |

In `fast.log` the load of Run Away With Me reaches the player 3 ms after
the request and is playing 12 ms later; no metadata request goes out. The
first song after connecting still takes 370-825 ms: that load activates the
device. Not covered: the window (key-proof drives the same App calls), the
zenbook, a second account.

```
776352caf01efe520516c0a5aab241057a2c5ddf6d5c8ecc12b22ff737955d36  timing.log
6b162e95a195882e0c63592626167480f2b69154ba05f81357cffc6663b88386  fill.log
b897928975c11df8ae12e50069e92f8be9ada69d0fbb8b37011de6c703a532f8  fast.log
```
