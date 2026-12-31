# aria.fm-uvsa: kept songs don't count toward a run of skips

Run 2026-12-31 10:24 on the desktop, main account, `cmd/key-proof`: five
songs with kept keys 1.2 s apart, then one without. The two engines differ
only by fork commit 6460385 (before-settle: e946528; settle: 6460385), same
ffi 829853f. The sixth song's key was dropped again between the runs.

| engine | songs 2-5 (kept) | song 6 (new) | keys asked | waited to settle | refused |
|---|---|---|---|---|---|
| before | 12-35 ms | 1103 ms | 2 | 1 | 0 |
| after | 13-35 ms | 122 ms | 2 | 0 | 0 |

Song 6's metadata and audio were cached by the first run, so part of the
gap is not the wait; the wait itself is the log's "Waiting for the run of
skips to settle", present once before and absent after. Unit: key_run_tests
(5), of which 2 failed while a kept load was still counted. A run of new
songs waits as before (unit only; not repeated live).

An earlier comparison the same morning is void: its songs partly played on
the zenbook, and its "before" engine was the v0.1.21 release.

Logs in `/home/kaylin/Projects/aria.fm-artifacts/key-proof/settle-ab-1024`:

```
c104efb5584c99016ed3306365b472fc802f228334301c14fb2fd6ef32b1b377  new.log
80821817c28e11c0ac6b23341e99f37c36c97cc35bad5f2f9971c746e8edab4d  old.log
601d0bf4d5c3bd48ffd71eee1289fc94d329742afc9c42b330427afb0c017083  prime.log
```
