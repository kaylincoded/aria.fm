# aria.fm-dsvh — macOS self-update: both halves discharged, and the residual with them

The ticket was filed against `pickAsset`, which matched `runtime.GOOS`
("darwin") against release links named `...-mac-arm64.dmg`. Neither half was
fixed where it was filed. Both were overtaken, and the last reassessment
(2026-09-13) left a residual that has since been closed out. This record is
what establishes that, rather than reading today's source and concluding it
looks fine — which is the artifact this effort exists to stop producing.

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

Everything below ran on this Linux box, on the worktree at
`audit/dsvh-mac-update-closure` (parent `aad0ac3`), against the **live
registry** — not fixtures, not source reading. The one thing that cannot run
here is macOS itself; §"What this does not prove" says exactly where that line
falls and cites the run that crossed it.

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

And one mutation, described in its own section below.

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

### The residual — discharged, on hardware, by a run I did not make

Both named blockers closed:

- `aria.fm-amj2` — a real 253 MB dmg notarized (`status: Accepted`), stapled,
  `spctl` accepted, `source=Notarized Developer ID`. Its own close reason
  records that every mac dmg shipped before it was ad-hoc signed.
- `aria.fm-qcdr` — `apply_darwin.go` verifies twice (minisign over the zip's
  bytes, then a Developer ID requirement over the **unpacked** bundle, because
  a correctly signed zip of a wrongly signed app passes the first and fails the
  second), unzips via `ditto`, swaps atomically with rollback, and
  `app:restart` relaunches into the new bundle.

And `docs/verification/aria.fm-8l18.md` records the run that makes the claim
concrete — a published v0.7.4 `.app` updated **in place** to v0.7.5 by the
real updater on real Apple hardware:

```
BEFORE: 0.7.4
probe:  available=true version=v0.7.5 method=bundle applied=true
        download_url=.../v0.7.5/downloads/aria-fm-v0.7.5-mac-arm64.zip
AFTER:  0.7.5
Authority=Developer ID Application: Kaylin Clotfelter (JUY86U46YQ)
stapled: present / Gatekeeper: accepted
PASS: C-4 macOS -- 0.7.4 -> 0.7.5
```

`cmd/update-probe` drives `updater.CheckForUpdate` and
`updater.DownloadAndApply` directly, so this is the shipped path, not a
reimplementation of it.

**That run is also the reason this ticket should not be closed on a reading of
the source.** It found three bugs that had already shipped and that no amount
of desk review had caught: a missing leading `=` in the `codesign -R`
requirement, `archive/zip` dropping the xattrs a signed `.app` seals, and
`installKind()` returning `"dmg"` for what is published as a zip. The first two
survived because the only signature test asserted that an *unsigned* bundle is
refused — and a malformed requirement refuses everything, so it passed
throughout for the wrong reason.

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
- **The macOS run in `aria.fm-8l18` was made on different hardware, by a
  different process**, and its result was checked with `codesign`, `stapler`
  and `spctl` — Apple's tools, not aria.fm's. This record cites that run; it
  does not re-derive it.
- **The mutation** is the outside check on the conformance test: a gate that
  has only ever been green cannot be told apart from one that cannot fail.

## What this does not prove

- **That a mac user's install updates itself.** No macOS ran here; this is
  Linux. What this record establishes from this machine is everything that is
  machine-independent: that the published manifest verifies, declares the mac
  zip applyable, and resolves through the real selection code for the tuple a
  darwin install actually presents; and that the artifact it names carries a
  valid signature. The in-place swap and relaunch on real hardware is
  `docs/verification/aria.fm-8l18.md`'s macOS run, **cited, not reproduced**.
- **That v0.7.5 → v0.7.6 will work.** The mac run was v0.7.4 → v0.7.5. Every
  release has to keep publishing zips and a manifest for the path to stay
  live; the tripwire for a naming change is
  `TestReleaseAssetNamesDerivationWorks` plus the classification table's
  refusal to emit a manifest for a file it cannot classify, and neither has
  been exercised against a future rename.
- **That the macOS run is repeatable from a script.** `scripts/c4/` holds
  `windows-c4-run.ps1` only. The macOS lane was driven by hand over ssh, so
  re-running it means reconstructing the steps from `aria.fm-8l18.md` rather
  than executing a tracked file. The Linux lane has `TestC4`; the macOS lane
  has a written record.
- **That the mac result was identified by hash.** The Linux lane compares the
  swapped file's `sha256` against the published artifact's. The macOS record
  reports `AFTER: 0.7.5` plus signature, staple and Gatekeeper state — strong,
  but a different and weaker form of identity than the Linux lane's.
- **That v0.7.0–v0.7.3's unsigned artifacts are safe to download manually.**
  They have no signature and will not get one. That is a recorded, accepted
  decision (`aria.fm-utug`), not a discharged risk.
- **Anything about the frontend's wording.** `applyMethod()` returns
  `"bundle"` on darwin and the UI is supposed to word the restart prompt from
  it. Nothing here opened a window.
