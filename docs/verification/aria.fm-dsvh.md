# aria.fm-dsvh — macOS self-update fires: both halves discharged, and the residual with them

The ticket was filed against `pickAsset`, which matched `runtime.GOOS`
("darwin") against release links named `...-mac-arm64.dmg`. Neither half was
fixed where it was filed. Both were overtaken, and the last reassessment
(2026-09-13) left a residual that has since been closed out. This record is
what establishes that, rather than reading today's source and concluding it
looks fine — which is the artifact this effort exists to stop producing.

The short version: a published v0.7.4 mac install was updated in place to
v0.7.5 on real Apple hardware, and the result is the published v0.7.5 artifact
by tree hash. The ticket's headline — *self-update can never fire* — is false
on the platform it is about.

## What was claimed

Three claims, in the order the ticket makes them:

1. **Half 1.** A mac install is offered neither a self-update nor a
   notification, and the failure is silent — indistinguishable from being up
   to date.
2. **Half 2.** The dmgs fall outside `sign-release.sh`'s asset list and ship
   unsigned, so fixing (1) alone would turn a silent no-op into a hard failure
   on every mac, because `downloadVerified` fails closed.
3. **The residual**, added by the 2026-09-13 reassessment: mac self-update
   still cannot fire, because a dmg containing an Apple-unsigned `.app` cannot
   be applied in place. Needs `aria.fm-amj2` (codesign + notarize) and
   `w3-release-integrity-11` (`aria.fm-qcdr`, a `.zip` apply-and-relaunch
   strategy).

Plus the ticket's own adjacent question, and the one its NOTES explicitly
left unclaimed:

4. Mac users have no published signature to verify a manual dmg download
   against.
5. **Were v0.7.0's missing dmg `.minisig` files ever backfilled?** The NOTES
   say this was not checked and is a separate question from whether the
   mechanism now covers them.

## How it was checked

Two machines. Most of it ran on this Linux box, on the worktree at
`audit/dsvh-mac-update-closure` (parent `aad0ac3`), against the **live
registry** — not fixtures, not source reading. The macOS half ran on real Apple
hardware over ssh (`macbook.local:2222`, macOS 26.5.2, arm64), which is
reachable from here and therefore not a human step. The first version of this
record cited `aria.fm-8l18`'s mac run instead of making one; that was weaker
than it needed to be, and the section "The mac update, run here" replaces it.

```
scripts/release-manifest.sh --self-test
scripts/verify-release-signatures.sh --self-test
scripts/verify-release-signatures.sh v0.7.0 --list      # and v0.7.1 … v0.7.5
go test -count=1 ./internal/updater/
go test -count=1 -run TestAssetResolution -v ./internal/updater/
GOOS=darwin GOARCH=arm64 go vet ./internal/updater/
```

Plus two things that are not a test run:

- The **published v0.7.5 manifest** was downloaded with its `.minisig`,
  verified with `minisign` against the key read out of
  `internal/updater/verify.go` (the key the shipped binary embeds), and then
  fed through the **real** `manifest.selectArtifact` for six install shapes,
  via a throwaway test in-package. The throwaway was deleted afterwards; the
  tree is unchanged by it.
- The **published v0.7.5 mac arm64 `.zip` and `.dmg`** were downloaded in
  full (143 MB / 142 MB) and `minisign`-verified against that same key, which
  is the first of the two checks `apply_darwin.go` performs.

On the Mac, `scripts/c4/mac-c4-run.sh` — added by this item, because the macOS
C-4 lane had no checked-in script and existed only as prose:

```
scripts/c4/mac-c4-run.sh 0.7.4          # N-1 -> N, with its own red steps
scripts/c4/mac-c4-run.sh 0.7.5          # red: N-1 is the current release
```

And three mutations, each described where its result belongs.

## What happened

### Half 1 — discharged, by replacement

`CheckForUpdate` resolves through the signed manifest before it ever reaches
`pickAsset` (`internal/updater/updater.go:146`). The live manifest for the
current release verifies, and it declares mac zips applyable:

```
$ minisign -V -p key.pub -x aria-fm-v0.7.5-manifest.json.minisig \
                         -m aria-fm-v0.7.5-manifest.json
Signature and comment signature verified
Trusted comment: aria.fm v0.7.5

aria-fm-v0.7.5-mac-arm64.dmg        darwin/arm64/dmg        applyable=false
aria-fm-v0.7.5-mac-arm64.zip        darwin/arm64/zip        applyable=true
aria-fm-v0.7.5-mac-universal.dmg    darwin/universal/dmg    applyable=false
aria-fm-v0.7.5-mac-universal.zip    darwin/universal/zip    applyable=true
```

Those verified bytes through the real selection code, for every shipped
install shape:

```
tag=v0.7.5 schema=1 artifacts=9
darwin   arm64  zip        -> found=true applyable=true  name="aria-fm-v0.7.5-mac-arm64.zip"
darwin   amd64  zip        -> found=true applyable=true  name="aria-fm-v0.7.5-mac-universal.zip"
darwin   arm64  dmg        -> found=true applyable=false name="aria-fm-v0.7.5-mac-arm64.dmg"
linux    amd64  appimage   -> found=true applyable=true  name="aria.fm-0.7.5.AppImage"
linux    amd64  tarball    -> found=true applyable=false name="aria-fm-v0.7.5-linux-x86_64.tar.gz"
windows  amd64  installer  -> found=true applyable=true  name="aria-fm-setup-v0.7.5.exe"
```

`installKind()` on darwin returns **`"zip"`**, not `"dmg"`
(`internal/updater/manifest.go:66`) — the third of the three shipped bugs the
mac run found. `darwin/arm64/zip` is therefore the tuple a real mac install
looks up, and it resolves to an applyable artifact. Half 1's "no link ever
matches, `Available` stays false" no longer describes this tree.

The reassessment called this "discharged but still unable"; that is the part
that has moved, below.

### Half 2 — discharged, and now observable in the registry

`sign-release.sh` derives its list from the registry's `package_files`
(`aria.fm-95wk`). The registry-derived sweep, which shares no list with the
signing script, reports:

| tag | artifacts | signed | unsigned |
|---|---|---|---|
| v0.7.0 | 7 | 3 | 4 — both dmgs, both linux tarballs |
| v0.7.1 | 7 | 3 | 4 — same |
| v0.7.2 | 7 | 3 | 4 — same |
| v0.7.3 | 7 | 3 | 4 — same |
| **v0.7.4** | 8 | **8** | none — dmgs and manifest included |
| **v0.7.5** | 10 | **10** | none — dmgs, **zips** and manifest included |

The cut is exactly where `aria.fm-95wk` landed. Presence is not verification,
so the two artifacts that matter for the mac path were fetched and checked
against the shipped key:

```
aria-fm-v0.7.5-mac-arm64.zip  143496168 bytes  sha256=0223cef61a06b6b6…
    Signature and comment signature verified / Trusted comment: aria.fm v0.7.5
aria-fm-v0.7.5-mac-arm64.dmg  142553919 bytes  sha256=61c8d332087a9b8f…
    Signature and comment signature verified / Trusted comment: aria.fm v0.7.5
```

So the failure mode half 2 predicted — fix (1) and every mac update turns into
a hard fail-closed error — cannot occur at v0.7.5: the artifact the updater
selects carries a signature that verifies against the key the binary embeds.

### The residual — discharged, and confirmed by a run made here

Both named blockers closed:

- `aria.fm-amj2` — a real 253 MB dmg notarized (`status: Accepted`), stapled,
  `spctl` accepted, `source=Notarized Developer ID`. Its own close reason
  records that every mac dmg shipped before it was ad-hoc signed.
- `aria.fm-qcdr` — `apply_darwin.go` verifies twice (minisign over the zip's
  bytes, then a Developer ID requirement over the **unpacked** bundle, because
  a correctly signed zip of a wrongly signed app passes the first and fails the
  second), unzips via `ditto`, swaps atomically with rollback, and
  `app:restart` relaunches into the new bundle.

`docs/verification/aria.fm-8l18.md` records the first run of this. The section
below is a second, independent one made for this ticket.

**`aria.fm-8l18`'s run is also the reason this ticket should not be closed on a
reading of the source.** It found three bugs that had already shipped and that no amount
of desk review had caught: a missing leading `=` in the `codesign -R`
requirement, `archive/zip` dropping the xattrs a signed `.app` seals, and
`installKind()` returning `"dmg"` for what is published as a zip. The first two
survived because the only signature test asserted that an *unsigned* bundle is
refused — and a malformed requirement refuses everything, so it passed
throughout for the wrong reason.

### The mac update, run here

The claim under test is the ticket's headline: *macOS self-update can never
fire*. It fires. On the MacBook, from a published v0.7.4 install, using the
updater built from the v0.7.5 tag checkout (`ae615d4`, whose
`internal/updater/` and `cmd/update-probe/` trees are byte-identical to
`origin/main` — `git diff` between them is empty, so this is both what shipped
and what is current).

**Setting up a genuine N-1.** The published `aria-fm-v0.7.4-mac-arm64.dmg` was
downloaded on the Mac and, independently, on this Linux box, where it was
`minisign`-verified against the shipped key. Same bytes both places:

```
mac   sha256 4119325034935500e605f522c8813bbe16b0e0b1b08240589a31e317accffdf9
linux sha256 4119325034935500e605f522c8813bbe16b0e0b1b08240589a31e317accffdf9
              Signature and comment signature verified
              Trusted comment: aria.fm v0.7.4
```

The `.app` was copied out of the mounted dmg with `ditto`, never `cp -R`,
because a signed bundle seals xattrs and resource forks. It is **ad-hoc
signed** (`Signature=adhoc`, `TeamIdentifier=not set`) — which is what
`aria.fm-amj2` found of every dmg shipped to date, and which makes it exactly
the install a real v0.7.4 user has. Nothing touched `/Applications`.

**Red first, twice.**

```
$ update-probe -from 9.9.9                      # told it is already newer
{"os":"darwin","arch":"arm64","from":"9.9.9","available":false,
 "version":"v0.7.5","status":"up_to_date","applied":false}

$ probe-outside -from 0.7.4 -apply              # same binary, outside any .app
{... "available":true,"status":"available","method":"bundle","applied":false,
 "error":"updater: this install is not an .app bundle, so there is nothing to replace"}
```

**Green.**

```
$ update-probe -from 0.7.4                      # from INSIDE the v0.7.4 bundle
{"os":"darwin","arch":"arm64","from":"0.7.4","available":true,
 "version":"v0.7.5","status":"available","method":"bundle",
 "download_url":".../v0.7.5/downloads/aria-fm-v0.7.5-mac-arm64.zip","applied":false}

$ update-probe -from 0.7.4 -apply
{... "applied":true,"result":".../install/aria.fm.app"}        real 0m5.777s

BEFORE 0.7.4  ->  AFTER 0.7.5
```

That single check result retires the ticket's headline on the platform itself:
`available=true`, not the `Available=false` the ticket describes. And it is the
manifest path doing it — `method=bundle`, resolving the **zip**, not a dmg.

**The result is the published artifact, by hash — not merely "a newer one".**
The v0.7.5 zip was downloaded separately and `ditto`-extracted, and the two
bundles compared as whole trees (`find -type f`, sorted, `shasum -a 256` each,
then hashed together):

```
updated install : 69e34eda37a802a392b5c24688d83dd10d170010b5e3f605ea1b6ff00ef0bd11  (269 files)
published v0.7.5: 69e34eda37a802a392b5c24688d83dd10d170010b5e3f605ea1b6ff00ef0bd11  (269 files)
```

This is the thing the earlier draft of this record listed as missing: the Linux
lane identifies its result by hash against the published artifact and the macOS
lane did not. Now it does.

**And the bundle that landed is the real thing, checked with Apple's tools:**

```
Authority=Developer ID Application: Kaylin Clotfelter (JUY86U46YQ)
Authority=Developer ID Certification Authority
Authority=Apple Root CA
TeamIdentifier=JUY86U46YQ
codesign --verify --strict -R '=anchor apple generic and certificate
                               leaf[subject.OU] = "JUY86U46YQ"'   -> exit 0
xcrun stapler validate    -> "The validate action worked!"   (offline)
spctl -a -t exec          -> accepted, source=Notarized Developer ID
```

Note the requirement form, with the leading `=`. A bare `codesign --verify`
returns 0 on an ad-hoc signature (`aria.fm-9fwz`) — it would have accepted the
**v0.7.4** bundle this run started from.

**The identity check is falsifiable**, which a hash comparison that has only
ever matched cannot be assumed to be. One byte appended to `Contents/Info.plist`
inside the updated install:

```
live 8f2f45045e71dc36f1a21d79f18c0c03a619140febf2d66279260e87dfd8a78f
ref  69e34eda37a802a392b5c24688d83dd10d170010b5e3f605ea1b6ff00ef0bd11
DIFFER

codesign: invalid Info.plist (plist or signature have been modified)
```

Two independent seals, both noticing.

### The lane is now a command, and running it red found a bug in it

`scripts/c4/mac-c4-run.sh` is the run above as a script: it stages N-1 from the
published dmg, builds the probe into the bundle, runs both red steps, applies,
and then asks something other than the probe — the tree hash, `codesign`,
`stapler`, `spctl`. Green, 27 seconds, every assertion PASS, exit 0.

It was then run red, with N-1 set to the **current** release so no update
exists. It failed and exited 1, which is the point — but it also printed one
line it should not have:

```
PASS  the bundle on disk is now v0.7.5
```

A vacuous pass. The assertion was `AFTER == N`, and the staged bundle was
already at N, so it held while nothing whatsoever had been replaced. That is
this effort's own failure mode reproduced in a harness written for it: a check
passing for the wrong reason. Fixed to assert **both** that the version is N
*and* that it changed, so "nothing happened" now reads:

```
FAIL  the bundle on disk is still v0.7.5 -- nothing was replaced
```

The same red run buried its real message under five cascading FAILs, so the
"N-1 is the current release" case now exits 2 with one sentence instead. Both
re-run afterwards: red exits 2 with the single message, green still passes
10/10.

### The adjacent question (4) — answered

Mac users now do have a published signature to verify a manual download
against, from v0.7.4 onward: both dmgs are signed at v0.7.4 and v0.7.5, and
the v0.7.5 arm64 dmg's signature was verified above against the shipped key.
For v0.7.0–v0.7.3 they still do not. See (5).

### The unclaimed question (5) — answered: NO, and deliberately so

**v0.7.0's dmg `.minisig` files were never backfilled.** They are still
missing today:

```
$ scripts/verify-release-signatures.sh v0.7.0 --list
registry: 7 artifact(s), 3 signature(s)
  signed    aria.fm-0.7.0.AppImage
  signed    aria.fm-0.7.0-arm64.AppImage
  signed    aria-fm-setup-v0.7.0.exe
  UNSIGNED  aria-fm-v0.7.0-linux-aarch64.tar.gz
  UNSIGNED  aria-fm-v0.7.0-linux-x86_64.tar.gz
  UNSIGNED  aria-fm-v0.7.0-mac-arm64.dmg
  UNSIGNED  aria-fm-v0.7.0-mac-universal.dmg
4 artifact(s) have no published signature.
$ echo $?
1
```

The same four are unsigned at v0.7.1, v0.7.2 and v0.7.3. This is not drift:
`aria.fm-utug` is a recorded `WAIVED:` decision not to retro-sign v0.7.3's
four unsigned artifacts, on the grounds that no updater can reach those assets
and it costs a signing session against a superseded tag. Its close reason
states the consequence in advance — "`verify-release-signatures.sh v0.7.3`
will keep reporting 3 passed / 4 failed forever… NOT a regression". The sweep
confirms that prediction, and shows the same state at v0.7.0–v0.7.2, which
`utug` did not name explicitly but which its reasoning covers a fortiori.

No updater reaches them: resolution runs against the **latest** release, which
carries a manifest. The residual exposure is a user manually downloading an
old dmg with nothing to verify it against — which is what `utug` accepted.

### The KNOWN GAP row still fails if the gap closes silently — red-proved

The legacy substring matcher's darwin gap is *unfixed on purpose* and pinned
as a `KNOWN GAP` row in `internal/updater/asset_conformance_test.go`. Green,
it only logs, so green alone proves nothing. The gap was closed by mutation —
`pickAsset` taught to translate `assetMatch == "darwin"` to `"mac"` — and the
row fails:

```
--- FAIL: TestAssetResolution/macOS_arm64
    resolves ".../downloads/macOS arm64 dmg (latest alias)" now — the gap is
    closed, so remove it from this table and assert the real expectation instead.
    gap was: aria.fm-dsvh: release links are named 'mac', the matcher looks for
    'darwin', so no link ever matches
--- FAIL: TestAssetResolution/macOS_universal
    ... same ...
FAIL	aria.fm/internal/updater	0.002s   (exit 1)
```

The mutation was reverted; `git status` is clean of it and
`go test -count=1 ./internal/updater/` is `ok` again.

Two things that failure shows beyond "the tripwire works". First, the naive
darwin fix resolves an **alias** link (`macOS arm64 dmg (latest alias)`) whose
URL is version-less and whose `.minisig` does not exist — the trap
`TestAliasLinksPrecedeVersionedLinks` exists to keep visible. Second, it would
resolve a **dmg**, which `installKind()` deliberately does not ask for. So the
gap is correctly left open: patching it would be a wrong fix on a path that is
already dead.

The path is also dead *honestly*. If a future release ever shipped without a
manifest, `resolveFromManifest` returns `ok=false`, `pickAsset` returns `""`,
and `CheckForUpdate` reports `StatusNoAsset` with a log line — "a newer release
exists, this install cannot update itself". The original defect was that this
was reported as `up_to_date`; that collapse is gone regardless of which path
runs.

### Supporting runs

```
scripts/release-manifest.sh --self-test        → classification table ok (exit 0)
scripts/verify-release-signatures.sh --self-test → trust anchor readable (exit 0)
go test -count=1 ./internal/updater/           → ok
GOOS=darwin GOARCH=arm64 go vet ./internal/updater/ → clean
```

## Who checked it, from outside

- **The registry, not the repo.** Every signature claim above comes from
  GitLab's `package_files` listing and from bytes fetched over the network.
  `verify-release-signatures.sh` shares no asset list with `sign-release.sh`;
  that independence is the point of its existence, and it is what caught four
  unsigned artifacts at v0.7.3.
- **`minisign`, a separate binary**, verified the manifest and both mac
  artifacts against a key extracted from `internal/updater/verify.go` — the
  key the shipped binary embeds, read out of source rather than retyped.
- **Two machines had to agree about the N-1 bytes.** The v0.7.4 dmg was
  fetched on the Mac and on this Linux box independently; the Linux copy was
  the one `minisign` verified, and the sha256 matched. The Mac is never the
  only witness to its own input.
- **The updated bundle was checked by Apple's tools, not aria.fm's** —
  `codesign` in the requirement form, `xcrun stapler validate` offline, and
  `spctl`. And by a tree hash against an independently downloaded copy of the
  published zip, which is the check that does not depend on any of them.
- **`cmd/update-probe` is not a reimplementation.** It calls
  `updater.CheckForUpdate` and `updater.DownloadAndApply`, the same entry
  points the app uses. A probe that reimplemented selection or apply would be
  testing itself.
- **Three mutations** are the outside check on the checks: the conformance
  test's KNOWN GAP row, the C-4 script's assertions, and the tree-hash
  identity. Each was made to fail on purpose, because a gate that has only
  ever been green cannot be told apart from one that cannot fail.

## What this does not prove

- **That the updated app launches and runs.** The bundle on disk is the
  published v0.7.5 to the byte, signed, stapled and accepted by Gatekeeper —
  but nothing opened a window. `applyBundle` returns the path and the Electron
  side calls `app:restart`; that relaunch was not exercised here, and it is
  the one part of the user-visible story still resting on `aria.fm-qcdr`'s
  unit-level red proofs. The Linux lane draws the same line ("the bytes are in
  place" is a different claim from "the app launches").
- **Anything about the universal build.** Every run above is `arm64` on
  `arm64`. The manifest declares `darwin/universal/zip` applyable and
  `selectArtifact` resolves it for `darwin/amd64`, but no Intel Mac and no
  universal artifact was applied. `scripts/c4/mac-c4-run.sh` picks `universal`
  when `uname -m` is not `arm64`, and that branch has never run.
- **That v0.7.5 → v0.7.6 will work.** The run was v0.7.4 → v0.7.5. Every
  release has to keep publishing zips and a manifest for the path to stay
  live; the tripwire for a naming change is
  `TestReleaseAssetNamesDerivationWorks` plus the classification table's
  refusal to emit a manifest for a file it cannot classify, and neither has
  been exercised against a future rename.
- **That the N-1 dmg's own signature was checked on the Mac.** `minisign` is
  not installed there, so the Mac verified nothing about its input; the Linux
  side did, and the two agreed by hash. `scripts/c4/mac-c4-run.sh` says so in
  its own output rather than implying a check it does not make.
- **That v0.7.0–v0.7.3's unsigned artifacts are safe to download manually.**
  They have no signature and will not get one. That is a recorded, accepted
  decision (`aria.fm-utug`), not a discharged risk.
- **That the ad-hoc N-1 is a supported starting point by design.** It worked
  because only the *downloaded* bundle must satisfy the Developer ID
  requirement — the running one is never checked. That is the correct
  behaviour for upgrading users off the unsigned releases, but it is an
  observation from this run, not a property anything asserts. Nothing would
  notice if it changed.
