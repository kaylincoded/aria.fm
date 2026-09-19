# aria.fm-6ty4 — the coverage floor that was never a measurement

`scripts/check-coverage.sh` reported `FAIL aria.fm/internal/librespot 9.7%
below its floor of 9.8%` on untouched `main`. The ticket asked for three
things before any number was nudged: whether the script's exit code was
honest, whether 9.8 was ever true, and whether any other floor sat in the
same position. All three were checked. Two of the three answers were not
what the ticket expected.

---

## 1. The exit-code claim is false

The ticket reported the script printing `FAIL` and exiting 0 — which, if
true, would mean the CI check stage had been green through every one of
these failures and the gate was decoration.

Checked from outside the script, reading `$?` directly rather than reading
the source:

| invocation | printed | `$?` |
|---|---|---|
| gate, librespot below floor (the reported symptom) | `FAIL … below its floor` | **1** |
| gate, seven packages regressed (§4) | 7 × `FAIL` | **1** |
| gate, a floored package that reports nothing | `FAIL … reported no coverage at all` | **1** |
| gate, all floors met | `17 floored package(s) at or above…` | 0 |
| `--show` | per-package percentages | 0 |

Every branch that prints `FAIL` exits 1. `scripts/check-coverage.sh` is
byte-identical at `8fc4ae6` and at `HEAD` (`git diff 8fc4ae6 HEAD --
scripts/check-coverage.sh` is empty), so this is not a fix that landed in
between. The CI check stage invokes it unpiped, so nothing swallows the
status either. **Nothing was changed for this; there was nothing to
change.** Whatever produced the exit 0 that was observed, it was not this
script failing a floor.

## 2. 9.8 was never true, and neither is any single number

The ticket's hypothesis was a toolchain disagreement — `aria.fm/app` reads
45.3 locally and 46.4 in `golang:1.26-trixie`, so perhaps librespot's floor
was captured in one position and checked in the other.

That is not what this was. `go tool cover -func` on both profiles differs
in **exactly one function**:

```
loader_linux.go:47: extractEmbedded   36.8%  (desktop)
loader_linux.go:47: extractEmbedded   55.9%  (container)
```

`extractEmbedded` writes the embedded cdylib to `os.UserCacheDir()` and
returns early if a copy with the same content hash is already there.
`TestExtractEmbedded` called it against the **real user cache**. On any
machine that had run the suite before, the early return fired and the
write/chmod/rename the test exists to cover never ran. A CI container is
cold every time; a developer machine is warm after the first run. (This
machine's `~/.cache/aria/lib` held seven extracted `.so`s dating back to
July — the test had been depositing ~10 MB per embed bump for months.)

Same commit, same code, four numbers:

| | warm cache | cold cache |
|---|---|---|
| desktop go1.27.1 | **9.7%** | 12.8% |
| container go1.26.8 | 10.2% | **13.9%** |

The floor of 9.8 falls in the gap between the two warm readings. It is not
reproducible as a measurement of any of the four states, and it was red on
every warm machine and green in CI from `c2c56e0` onward. Nobody could have
picked the right number, because there was no number to pick.

**Fix: `t.Setenv("XDG_CACHE_HOME", t.TempDir())`.** The first call is then
cold and the second warm, so one run covers both halves everywhere:

```
desktop    12.8%  warm, cold, and on a repeat run
container  13.9%  warm and cold
```

The 4.2-point spread collapses to 1.1, which is ordinary toolchain spread.
The darwin twin got the same treatment (`HOME`, since `UserCacheDir` is
`$HOME/Library/Caches` there), including the quarantine test, which was
planting a `com.apple.quarantine` xattr on the developer's real cached
cdylib.

### The darwin half, run on darwin

Not a cross-compile check — run on `macbook.local` (macOS 26.5.2, arm64,
go1.25.0, a third toolchain) in a throwaway `git worktree`, against a
`loader_darwin_test.go` byte-identical to this branch's parent. The real
`~/Library/Caches/aria/lib` there held two stale extracted dylibs going
back to July, the same littering linux showed.

| | measured |
|---|---|
| pre-fix, real cache warm — run 1, 2, 3 | 10.7% each |
| pre-fix, real cache cold for the staged hash | **14.3%**, then 10.7%, 10.7% |
| **post-fix** — run 1, 2, 3 | **14.3% each** |
| **post-fix**, from a fresh `HOME` | **14.3%** |

Same shape as linux: 3.6 points of swing driven by nothing but whether the
machine had run the test before, gone after the fix. `extractEmbedded` goes
to 55.6%. And the real cache's mtimes are unchanged across every post-fix
run — the test no longer writes to it at all.

**A separate bug, found on the way in.** The `.dylib` staged in that
checkout is the wrong architecture: `.librespot_ffi.dylib.stamp` reads
`v0.1.6 liblibrespot_ffi-darwin-x86_64.dylib` and `file` agrees, on an
arm64 Mac. `dlopen` fails with *incompatible architecture*, so
`TestExtractEmbedded` is red there for reasons that have nothing to do with
this ticket. The two older copies in the cache are arm64, so this is a
regression in what was staged on 2026-09-14, not a standing condition. The
runs above used one of those arm64 copies as the embed artifact. Filed
separately; not fixed here.

### The toolchain premise itself holds

Worth stating, since it was the ticket's hypothesis: the floors file's
claim that "statement counting is not stable across Go minor versions" is
**true**. go1.27 splits coverage blocks more finely than go1.26 — 1987
counted statements in `aria.fm/app` against 1677 for the same source. It
just was not what was biting librespot.

## 3. Six other floors were in the same position

Checked every floor in both toolchains, not just the one that was red.
Margin against the lower of the two readings:

| package | margin | | package | margin |
|---|---|---|---|---|
| librespot | **−0.1** | | whatsnew | **0.0** |
| audio/eq | **0.0** | | signinproof | **0.3** |
| mpris | **0.0** | | localorigin | 0.0 *(at 100%)* |
| radio | **0.0** | | all others | 2.9 – 37.1 |
| settings | **0.0** | | | |

`EPSILON` is 0.05 — smaller than one statement in any of those packages. Six
floors were one moved line away from going red for no reason; librespot had
already got there. Fixing the one red line would have left the trap set.

A third variance source turned up while measuring, which nothing in the
file had accounted for: **coverage moves between runs on one machine.**
`auth` reads 59.8 ↔ 60.1 and `wshub` 89.1 ↔ 92.7 on the same commit and
toolchain. `wshub` only dips under full-suite load; in isolation it is 92.7
six times out of six. A floor set to a single observation is set to a
sample.

So floors are now the min of both toolchains **rounded down to a whole
percent**, and down one more when that leaves under half a point — roughly
0.6–1.3 points of slack. That is a judgement call and the file says so.

```
audio/eq     94   -> 93        radio        91.8 -> 91
mpris        13.6 -> 13        settings     77.8 -> 77
whatsnew     95.8 -> 95        signinproof  95   -> 94
librespot    9.8  -> 12    (a RAISE, earned by §2)
```

Six lowerings **accommodating no code**: coverage dropped nowhere, and every
package still measures above its old floor. `app` stays at 45 (it was raised
with the tests that earned it in aria.fm-q2w8 and measures 48.2/49.0).
`localorigin` stays at 100 with no headroom on purpose — at 100% there is no
jitter to absorb and any drop is a real uncovered statement.

### Where the fix belongs

The ticket offered two places: seed the floors from the image, or make the
script measure consistently everywhere. **Neither, as stated.** Seeding from
the image would not have worked — the image gives 13.9 cold and 10.2 warm,
so a floor seeded there is hostage to whether CI ever gains a cache. And the
script cannot normalise this from outside; the variance is inside the test.
The fix belongs in the test, which is now deterministic in both positions.
The floors file keeps its two-toolchain rule and gains a headroom rule on
top, because the residual toolchain spread is real and so is the jitter.

## 4. Red-proof

A ratchet that cannot catch a regression is worse than no ratchet, so the
new floors were shown catching one. One test skipped in each re-floored
package (all of them, in one run), plus the librespot cache isolation
removed to restore the original bug:

```
FAIL  aria.fm/internal/audio/eq     90.3%  below its floor of 93%
FAIL  aria.fm/internal/librespot     9.7%  below its floor of 12%
FAIL  aria.fm/internal/mpris        12.8%  below its floor of 13%
FAIL  aria.fm/internal/radio        89.4%  below its floor of 91%
FAIL  aria.fm/internal/settings      0.0%  below its floor of 77%
FAIL  aria.fm/internal/whatsnew     70.0%  below its floor of 95%
FAIL  aria.fm/internal/signinproof   0.0%  below its floor of 94%
exit 1
```

Every re-floored package trips. The tightest case is `mpris`: a 2.1-point
drop against 1.9 points of new headroom, caught. `settings` and
`signinproof` needed every test in the package skipped to move at all —
their coverage is redundant enough that no single test shifts the number,
which is worth knowing before anyone trusts a small margin there.

Restored with `git checkout` from the commits below, tree clean, and green
in both positions:

```
scripts/check-coverage.sh                       exit 0, 17 packages    (go1.27.1)
docker run … golang:1.26-trixie … check-coverage exit 0, 17 packages    (go1.26.8)
```

## 5. What this does not prove

- **Darwin is verified but not gated.** It was run on a real arm64 Mac
  (above), on go1.25.0 — a toolchain neither of the other two positions
  uses, so its 14.3% is not comparable to the linux floors and no floor was
  set from it. There is still no macOS in CI, so nothing stops the darwin
  test regressing again; only someone running it by hand would notice.
- **That run needed an arm64 cdylib substituted in** because the staged one
  is x86_64. The fix was exercised against a genuine arm64 librespot_ffi,
  but an older build than the version pinned in `librespot-ffi.version`.
- **`internal/audio` reads 36.7 desktop against 30.2 container**, a 6.5-point
  spread against the ~1 point everything else shows. Unexplained. Its floor
  is 4.9 so nothing depends on the answer today, but anyone raising that
  floor should find out why first — it may be another §2.
- **The headroom is a judgement, not a derivation.** 0.6–1.3 points was
  sized to the widest spread on record (imgproxy, 1.7) and to the jitter in
  §3. A future Go release that moves statement counting further will break
  it again, and the answer then is to re-measure, not to widen `EPSILON`.
- **No pipeline has run.** Both positions were reproduced locally, the
  second in the image `.gitlab-ci.yml` names, via the same `docker run`
  aria.fm-q2w8 used. That is not GitLab.
- **This says nothing about coverage being adequate.** librespot is 12.8%.
  The floor stops it getting worse; it is not a claim that the package is
  tested.
