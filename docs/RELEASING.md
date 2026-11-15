# Releasing aria.fm

**If you only read one thing: the release is not done when the pipeline is
green — it is done when `scripts/verify-release-signatures.sh <tag>` passes,
and that script is the only thing in this flow that can tell you it did not.**

Every step below is ordered, and the order is load-bearing. Signing cannot
reach an artifact that is not published yet; the sweep cannot prove anything
if it runs before signing; the manifest is generated after signing so that
every signature URL it names already resolves. Steps are marked **[agent]**
or **[human]**. A `[human]` step is not a formality — it needs a passphrase,
a private key, an authenticated CLI, or real hardware, and no agent can do it.

| # | Step | Who |
|---|---|---|
| 0 | Pre-flight | agent |
| 1 | Write the release notes | agent |
| 2 | Check the cdylib pin covers every arch you ship | agent |
| 3 | Confirm `main` is green | agent |
| 4 | Cut and push the tag | agent |
| 5 | Watch the tag pipeline | agent |
| 6 | Classify what was actually published | agent |
| 7 | **Sign, pass 1 — the CI artifacts** | **human** |
| 8 | Build the mac dmgs on the MacBook | agent |
| 9 | Upload the dmgs from the desktop | agent |
| 10 | Run the darwin P0 gate against the dmg | agent |
| 11 | **Sign, pass 2 — the dmgs** | **human** |
| 12 | The independent sweep | agent |
| 13 | Publish to the AUR | **human** |
| 14 | Publish to COPR | **human** |
| 15 | Publish to apt | **human** |
| 16 | Per-platform update verification (C-4) | **human** |
| 17 | Confirm the site rebuilt | agent |

---

## 0. Pre-flight — [agent]

Check all of these before cutting the tag. Each one is a thing that has
stopped a release after the tag was already public, which is the expensive
place to find out.

- [ ] `docs/releases/<tag>.md` is written (step 1).
- [ ] `librespot-ffi.version` points at a librespot-ffi release that publishes
      a cdylib for **every** arch this release ships (step 2), and
      `librespot-ffi.sha256` was regenerated for it with
      `scripts/pin-librespot-ffi.sh`.
- [ ] `main` is green — `check` and `frontend-proof` both (step 3).
- [ ] The offline minisign key exists at
      `~/.config/aria-fm-signing/aria-fm-release.key`, and **whoever is cutting the
      release has the passphrase to hand**. It is prompted once per artifact.
- [ ] `glab` is logged in as `cmdly`. Note that every script here calls it as
      `env -u GITLAB_TOKEN glab`: an exported work-identity `GITLAB_TOKEN`
      silently overrides the stored login and 403s on this registry.
- [ ] `curl`, `jq`, `minisign` and `glab` are on `PATH` (`sign-release.sh`
      exits 2 on a missing one).
- [ ] The MacBook is awake and reachable: `ssh -p 2222 macbook.local true`.
- [ ] For steps 13–14: the AUR SSH key is loaded in `ssh-agent`, and
      `copr-cli` is authenticated (`~/.config/copr`).

A dry run costs nothing and needs no key — do it before you commit to a tag:

```bash
scripts/release-manifest.sh --self-test      # the classification table, offline
scripts/verify-release-signatures.sh --self-test   # can the sweep still read the trust anchor?
```

Both also run in CI on every push, for the reason in step 12.

---

## 1. Write the release notes — [agent]

```bash
$EDITOR docs/releases/<tag>.md        # e.g. docs/releases/v0.7.5.md
$EDITOR README.md                     # the compact changelog entry, too
```

Format and section vocabulary: `docs/releases/README.md`. Optional YAML
front-matter carrying 3–5 bullets feeds the in-app What's New modal
(`aria.fm-7lx1`); `scripts/release-notes.sh` strips it from the GitLab body.

**Write it before cutting the tag.** `release-notes.sh` resolves its sources
in order: the authored file, then the README changelog entry, then the literal
line `Automated release <tag>.`

**Failure looks like:** nothing fails. The release is created with a thin
body, and you find out by reading the release page. That is why this is
step 1 and not an afterthought.

---

## 2. Check the cdylib pin covers every arch you ship — [agent]

```bash
cat librespot-ffi.version
```

The sidecar `go:embed`s the librespot cdylib on linux and darwin, so the fetch
is a compile-time dependency of every build job. The pin must resolve to a
published artifact for each arch in this release:
`liblibrespot_ffi-linux-{x86_64,aarch64}.so`, `librespot_ffi.dll`, and — for
the mac dmgs — `liblibrespot_ffi-darwin-{arm64,x86_64}.dylib`.

The fetch deliberately fails rather than falling back to another arch: a
wrong-arch cdylib compiles fine and only fails at `dlopen` on a user's
machine.

**Failure looks like:** `build:linux-arm64` dies at the cdylib fetch. That job
is **not** `allow_failure` and **is** in `release:`'s `needs`, so the release
job never runs and the tag publishes nothing. `.gitlab-ci.yml` records that
librespot-ffi's linux-aarch64 lane was not yet in a tagged release when that
job was written, and that its darwin lane is `allow_failure` upstream — so a
librespot-ffi tag can exist without the dylibs. Check, don't assume.

---

## 3. Confirm `main` is green — [agent]

`check` and `frontend-proof` must both be passing on the commit you are about
to tag. Neither runs on tags — their rules are push/MR — so a tag pipeline
will happily package a commit whose tests never ran.

Locally, the same gates: `scripts/ci-local.sh` (wired as a pre-push hook; run
`scripts/install-hooks.sh` once per clone).

---

## 4. Cut and push the tag — [agent]

```bash
git tag -a v0.7.5 -m "aria.fm v0.7.5"
git push origin v0.7.5
```

This is the point of no return: the tag is what triggers packaging, uploading
and the GitLab release. Everything after this is repair rather than
prevention.

---

## 5. Watch the tag pipeline — [agent]

Five jobs fire on `$CI_COMMIT_TAG`:

| Job | Produces | Blocks the release? |
|---|---|---|
| `build` | `aria-fm-<tag>-linux-x86_64.tar.gz`, `aria.fm-<ver>.AppImage` | yes |
| `build:linux-arm64` | `…-linux-aarch64.tar.gz`, `aria.fm-<ver>-arm64.AppImage` | yes |
| `build:windows` | `aria-fm-setup-<tag>.exe` (NSIS, under Wine; `retry: 2`) | yes |
| `build:mac` | both dmgs, on a hosted Apple-silicon runner | **no** — `allow_failure`, not a `needs` |
| `release` | the GitLab release + every asset link | — |

Each build job uploads straight to the generic package registry; `release`
only creates links to URLs that are deterministic from the tag.

**`release` creates the two mac dmg links unconditionally, whether or not
`build:mac` produced anything.** That is deliberate — a mac-runner flake must
never block the linux/windows release — and it is why the release page can
advertise a download that 404s. Steps 8–9 are what fill those links.

**Failure looks like:** a red `build`, `build:linux-arm64` or `build:windows`
means no release exists at all. A red `build:mac` means the release exists
with two dead links, which is the normal case today.

---

## 6. Classify what was actually published — [agent]

```bash
scripts/release-manifest.sh <tag> --check
```

This reads the registry's own `package_files` listing and classifies every
name through an explicit table. It is the gate `sign-release.sh` runs first,
before touching the key — a release carrying a file no rule describes must
stop here rather than be signed halfway through a passphrase sequence.

**Failure looks like:**

- exit **3** — `nothing published under <tag>`. The tag isn't cut, or the
  build jobs failed. Go back to step 5.
- exit **1** — a published file matches no classification rule, printed by
  name. A file the manifest cannot describe is one the updater cannot reach
  (`aria.fm-9lbw`). Add a rule to `classify()` in
  `scripts/release-manifest.sh` — its os, arch, kind, and whether it is
  applyable — and commit that before continuing.

---

## 7. Sign, pass 1 — the CI artifacts — [human]

**No agent can do this step.** Signing uses a password-protected minisign key
that is held offline and never reaches CI — which is the whole point: a
pipeline compromise cannot mint a signature the updater accepts. The key is
read from `~/.config/aria-fm-signing/aria-fm-release.key`, and `minisign -S` prompts
for the passphrase **once per artifact**. There is no unattended mode, and
adding one would remove the property the design is built on.

Plan the run first — this needs no key and touches nothing:

```bash
scripts/sign-release.sh <tag> --dry-run
```

Then, on the machine holding the key:

```bash
scripts/sign-release.sh <tag>
```

What it does, in order: classify (step 6's gate) → download each published
artifact and sign the exact published bytes → upload each `.minisig` and link
it → link signatures for the version-less alias paths → generate the manifest,
upload it, sign it, link it → run the independent sweep (step 12).

Two behaviors worth knowing before you start:

- It **skips an artifact that already has a published, verifying signature**,
  so re-running is cheap and safe. Re-running is the normal flow, not the
  exception (step 11). `--force-resign` overrides.
- The manifest is generated **after** the artifact signing, so every `sig` URL
  it names already resolves. Pass 2 regenerates it — which is how the dmgs
  get into it.

**Failure looks like:** the script ends with

> The independent sweep found unsigned or unverifiable artifacts.
> That is the check that matters — do not announce this release.

and exits 1. **After pass 1 this is expected**, and it is not about signing:
the two mac links `release:` advertised do not resolve yet. The script says so
itself. Read the sweep's per-line output — if every `FAIL` row is a mac dmg
link, continue to step 8. If anything else is failing, stop.

---

## 8. Build the mac dmgs on the MacBook — [agent]

The dmgs are cut on the MacBook, not in CI. `build:mac` exists and is allowed
to fail, and today it usually does — the darwin cdylibs it needs may not be
published at the pinned version (step 2).

The Mac's login shell is **fish**, so pipe a `bash` script in rather than
passing a command string:

```bash
printf '%s\n' \
  'set -euo pipefail' \
  'export PATH="$HOME/toolchain/go/bin:$HOME/toolchain/node/bin:$HOME/.bun/bin:/opt/homebrew/bin:$PATH"' \
  'cd ~/Projects/aria.fm' \
  'git fetch --tags' \
  'git checkout v0.7.5' \
  './scripts/package-electron.sh v0.7.5 mac' \
  'ls -la dist/electron/*.dmg' \
  | ssh -p 2222 macbook.local bash -s
```

`package-electron.sh … mac` builds an arm64 and an amd64 sidecar, each
`go:embed`ing its own-arch dylib, `lipo`s them into one universal binary,
runs electron-builder for both mac targets, and gates the asar of **both**
produced bundles (`aria.fm-14z`, `aria.fm-tkl`). Output:
`aria-fm-<tag>-mac-arm64.dmg` and `aria-fm-<tag>-mac-universal.dmg`.

`~/Projects/aria.fm` on that machine is the dmg workspace — normally a
detached HEAD at the tag being cut, often with local edits. **Never point
`scripts/mac-test.sh` at it**: that script `rsync --delete`s into its own
scratch tree (`~/src/aria.fm-p0gate`) precisely so it cannot destroy work in
progress (`aria.fm-c0s3`).

**Failure looks like:** the cdylib fetch failing (step 2 again — the registry
has no darwin dylib at the pinned version), or the dmg step dying in
`dmgbuild` over Homebrew `libintl` (see `scripts/fix-dmgbuild-gettext.sh`).

---

## 9. Upload the dmgs from the desktop — [agent]

Copy them back and upload from the desktop, to the same generic-registry
endpoint `sign-release.sh` publishes signatures to:

```bash
scp -P 2222 macbook.local:Projects/aria.fm/dist/electron/*.dmg /tmp/

for f in /tmp/aria-fm-<tag>-mac-*.dmg; do
  env -u GITLAB_TOKEN glab api --method PUT --input "$f" \
    "projects/cmdly%2Faria.fm/packages/generic/aria-fm/<tag>/$(basename "$f")"
done
```

The asset links already exist — `release:` created them in step 5 — so
uploading the files is all that is needed for them to start resolving. The
names must match exactly: `release:` hardcoded them from the tag, and
`classify()` matches on shape.

**Failure looks like:** a 403 (a stray `GITLAB_TOKEN` — note the `env -u`), or
a successful upload under a name that does not match, which surfaces in step 6
as an unclassified file and in step 12 as a still-dead link.

---

## 10. Run the darwin P0 gate against the dmg — [agent]

```bash
scripts/mac-test.sh /tmp/aria-fm-<tag>-mac-arm64.dmg
```

Drives the P0 set on the Mac over ssh and prints a result table: `go test`,
ffi-smoke (dlopen/symbols/version), a production sidecar boot polled to
`/health`, the Electron shell E2E specs, audio-smoke, and — with a dmg
argument — mount, `.app` at the root, `Contents/Resources/aria-server`
executable.

**Failure looks like:** any `FAIL` row; the script exits 1. Two rows never
fail the run and must not be read as passes:

- **P0-7 SKIP** is the expected state over ssh. An ssh session has no audio
  session, so CoreAudio accepts the samples and never drains — the tone starts
  and the process hangs. The oto/CoreAudio path is therefore **unproven** by
  this gate. To actually cover it, run in a real terminal **on** the Mac:
  `go run ./cmd/audio-smoke -seconds 1`.
- **P0-6 SKIP** just means you passed no dmg.

---

## 11. Sign, pass 2 — the dmgs — [human]

**No agent can do this step.** Same key, same passphrase prompts.

```bash
scripts/sign-release.sh <tag>
```

Signing is two-pass in practice, and that is a property of the flow rather
than a mistake: the dmgs are built by hand **after** the pipeline, and signing
cannot reach what is not published yet. The already-signed check makes this
cheap — it skips every artifact whose published signature verifies, so the
passphrase is asked only for the two new dmgs. Without it the second pass
re-downloaded roughly a gigabyte and prompted seven times to sign two files.

This pass also regenerates, re-uploads and re-signs the manifest, so the
manifest now describes the dmgs.

**Failure looks like:** the same sweep summary as pass 1 — but this time there
is no expected-failure escape hatch. A `FAIL` row here is a real one.

---

## 12. The independent sweep — [agent]

```bash
ARIA_VERIFY_TOKEN=$(env -u GITLAB_TOKEN glab config get token --host gitlab.com) \
  scripts/verify-release-signatures.sh <tag>
```

The token is optional and changes only where bytes come from. Without it the
sweep fetches anonymously from the public release page, and gitlab.com limits
anonymous traffic per IP: signing a release downloads enough to hit that limit,
which blocked the v0.9.0 sweep and the AUR and COPR gates for 45 minutes. With
it, files come from the package API on your account's limit; the release-page
route ignores tokens. Every file is still verified against the shipped key and
every advertised link must still lead to a file. A 429 exits 3 with the reset
time: nothing was judged, so it is not an unsigned verdict. `publish-aur.sh` and
`publish-copr.sh` pass the token through, so export it before them too
(aria.fm-jtc9).

**This is the required step, not an advisory one.** Run it after signing —
before signing it can only tell you what you already know.

It shares no asset list with the signing script. It re-enumerates the
registry's `package_files`, downloads every artifact and its `.minisig`, and
verifies each against the public key read out of
`internal/updater/verify.go` — the key the shipped binary actually embeds.
Then it checks that every link the release **advertises** resolves, which is a
different question from what the registry holds.

That independence is the entire point, and it is not theoretical:

> **v0.7.3 shipped with 4 of its 7 assets unsigned and nobody noticed.**
> `sign-release.sh` carried a hand-typed three-entry array commented "the
> exact names CI uploads"; it had drifted, leaving both dmgs and both linux
> tarballs unsigned. Its own verification pass iterated that same array — so
> it verified exactly what it had just signed and was structurally incapable
> of noticing the four it skipped. **v0.7.4 was 8 of 8.** (`aria.fm-15wn`,
> `aria.fm-95wk`; contract C-5 names this failure mode directly.)

**From 0.7.5 onward, every release MUST be fully signed.** This is a cliff,
not a preference. A 0.7.4 install resolves its update through the **signed
manifest**: it fetches `<asset>.minisig`, and `internal/updater/verify.go`
fails closed when that fetch does not produce a valid signature. Publish an
unsigned 0.7.5 and every Mac and bare-linux install on 0.7.4 fetches a
`.minisig`, gets a 404, and refuses the update. They do not fall back to
unsigned — that path does not exist.

**Failure looks like:** `N passed, M failed` with `M > 0`, exit 1. Per-row:

- `no <file>.minisig published` → run step 7/11.
- `signature did not verify against the shipped key` → the artifact was
  re-uploaded after signing, or the key in `verify.go` is not the key that
  signed it. Do not announce the release.
- `link returns 404` → an advertised link with no file behind it. For the mac
  dmgs before step 9, expected. For anything else, the release page is
  offering a download that does not exist.

Also note the `--self-test` this script carries and CI runs on every push: it
checks the script can still read `updatePublicKey` out of the source. When the
declaration changed from `const` to `var`, the grep silently matched nothing
and took the release flow's only independent check with it.

---

## 13. Publish to the AUR — [human]

```bash
scripts/bump-aur.sh <version>      # e.g. 0.7.5 — fetches both tarballs, recomputes sha256, regenerates .SRCINFO
git -C packaging/aur diff          # review
scripts/publish-aur.sh <version>   # clones the AUR repo over ssh, commits, pushes
```

**Human-owned** because the push goes to `ssh://aur@aur.archlinux.org` and
needs the maintainer's AUR SSH key in `ssh-agent` — which is why it is not in
CI.

`bump-aur.sh` hashes both arch tarballs **before** touching the PKGBUILD, so a
release missing one aborts with the file untouched rather than leaving a new
`pkgver` against a stale sum. `publish-aur.sh` refuses to run if
`packaging/aur/PKGBUILD` is not already at that version.

It also **refuses to publish a release whose assets do not all verify**: it
runs the full `verify-release-signatures.sh` sweep first and stops on any
failure. Publishing to a package repo is an announcement — from that point
people install the artifact — and v0.7.2 went out with four unsigned artifacts
with nothing downstream to notice (`aria.fm-wljb`). The sweep re-derives the
asset list from the registry, so it sees what `sign-release.sh` skipped.

**Failure looks like:** `could not fetch the <arch> tarball for v<ver>` — the
release pipeline has not published it (step 5).

---

## 14. Publish to COPR — [human]

```bash
scripts/publish-copr.sh <version>
```

**Human-owned**: it needs `copr-cli` credentials, and it opens **and merges an
MR into `main`**.

It is idempotent end to end: it verifies both tarballs are published, bumps
`packaging/rpm/aria-fm.spec` and the Flatpak metainfo on `origin/main` via an
MR (COPR builds the SRPM from the repo, and rpkg fetches `Source0`/`Source1`
by `%{version}` — so main must say the new version before the build is
triggered), ensures the project and its SCM package exist, then triggers a
build and watches it.

It runs the same signature gate as `publish-aur.sh`, for the same reason, and
for the same reason it does not accept `--list` in its place: `--list` only
asks whether a `.minisig` was published, so a signature that does not verify
against the key compiled into the updater still reads as "signed".

The MR is merged with `--when-pipeline-succeeds`, because the project sets
`only_allow_merge_if_pipeline_succeeds` and an immediate merge is refused with
a bare `405`. The script then waits **up to 20 minutes** for the bump to reach
`main`, printing a heartbeat each minute. That wait is not optional: the build
targets the default branch, so triggering it early builds the previous
version's spec and reports success.

**Failure looks like:** `<arch> tarball for v<ver> not published yet`, or an MR
that 403s — the latter is almost always an exported `GITLAB_TOKEN` for another
account overriding the `glab` login. If it stops with `the bump has not reached
main after 20 minutes`, the pipeline is slow or red; re-run the script once the
MR has landed.

---

## 15. Publish to apt — [human]

```bash
scripts/publish-apt.sh <version> --gpg-key 399917BE93400A04
```

Then copy `dist/apt/dists`, `dist/apt/key.asc` and `dist/apt/aria-fm.sources`
into `cmdly/aria.fm-site` under `apt/`, commit, and let Pages deploy.

**Human-owned**, and it cannot be otherwise: the repo signing key is
passphrase-protected, so the script prompts through pinentry. That is the same
shape as step 7 prompting for the minisign passphrase, and deliberate — an
index is published on purpose, not by a pipeline.

**Skipping this step fails silently, which is why it is a numbered step rather
than a note.** Nothing goes red. The apt repository simply keeps serving the
previous version, and every Debian and Ubuntu user's `apt upgrade` says there
is nothing to do — indefinitely, and with no signal anywhere that a release
happened. The deb is marked `applyable=false` in the manifest precisely so the
in-app updater does not fight dpkg, so apt is the *only* update channel those
installs have.

The script verifies before it writes: it downloads each published `.deb` and
its `.minisig` and checks them against `aria-fm-release.pub`, so it cannot
build an index over an artifact that is unsigned or not yet published. Run it
**after** step 7, or it will refuse with `no signature for
aria-fm_<ver>_<arch>.deb`.

**Failure looks like:** `no published aria-fm_<ver>_amd64.deb` when the tag
pipeline has not finished, or a pinentry prompt that never appears over SSH —
export `GPG_TTY=$(tty)` first.

Confirm it landed, once Pages has deployed:

```bash
curl -fsSL https://aria.fm/apt/dists/stable/Release | grep -A2 SHA256 | head -3
docker run --rm debian:trixie-slim bash -lc '
  apt-get update -qq && apt-get install -y -qq curl ca-certificates >/dev/null
  curl -fsSL https://aria.fm/apt/aria-fm.sources -o /etc/apt/sources.list.d/aria-fm.sources
  apt-get update -qq && apt-cache policy aria-fm | head -3'
```

---

## 16. Per-platform update verification (C-4) — [human]

The contract is **self-update works on every platform shipped**, proven by an
actual **N-1 → N** run on Linux (AppImage), Windows, and macOS.

**Human-owned and hardware-gated**: real Windows and real macOS, plus an
install of the previous release to update *from*.

**This needs two consecutive manifest-aware releases. v0.7.4 was the first**,
so it is the first release that can serve as the N-1 side of a real run. Per
platform: install N-1, let the in-app check run, apply, confirm the app comes
back reporting N.

Watch for the three distinct outcomes the updater now separates — up to date,
newer-but-not-applyable, and applyable. `applyable: false` is a positive
statement, not an omission: the dmgs and the linux tarballs declare it, so
those installs must report "a newer release exists but this install cannot
update itself" with a download link, never "you are up to date". That
conflation is exactly what told every Mac it was current while newer releases
sat published (`aria.fm-dsvh`, `aria.fm-bwq`).

### Run it with `cmd/update-probe`, not by hand — [agent]

The run is now a command, so each platform is done the same way:

```bash
update-probe -from 0.7.4            # check only
update-probe -from 0.7.4 -apply     # check, verify and apply
```

It drives the same `internal/updater` code the app does — signed manifest,
signature checks, platform apply strategy — and prints one JSON object. Linux
also has `ARIA_C4_RUN=1 go test -run TestC4 ./internal/updater/`, which does the
whole thing including identifying the result by hash.

**Verify the outcome with something that is not the updater.** Each platform
has a witness that does not depend on the code under test:

| platform | witness |
|---|---|
| Linux AppImage | sha256 of the swapped file against the published N |
| Windows | `DisplayVersion` in the uninstall registry, before and after |
| macOS | `CFBundleShortVersionString`, plus `codesign -dv`, `stapler validate`, `spctl` |

On Windows this is not pedantry: `applyViaInstaller` hands off to NSIS and
returns immediately, so `"applied": true` means *the installer was launched*
and nothing more. The updater cannot witness its own handoff.

Record the run in `docs/verification/<bead-id>.md`.

### What the first real C-4 runs found

Three bugs, none visible from reading code, tests, or a green pipeline —
which is the argument for doing this per release rather than once:

- **`codesign -R` reads its argument as a file path** unless the string starts
  with `=`. Without it a correctly signed bundle is rejected as unsigned.
- **`archive/zip` cannot restore a signed `.app`.** Extended attributes and
  resource forks are sealed by the signature; extraction must use `ditto`.
- **A release was built from a stale local tag.** v0.7.5 was re-cut after a
  fix, the build machine kept the old tag object, and
  `git describe --exact-match` confirmed the wrong tag. A complete set of
  artifacts was notarized, uploaded and signed from the wrong source — every
  signature valid, the code simply not the code.

That last one is now guarded: `scripts/package-electron.sh` compares `HEAD`
against `git ls-remote origin refs/tags/<tag>^{}` and refuses to build
otherwise. **The remote is the only authority on what a released tag means.**
If you re-cut a tag, every machine that builds it needs
`git fetch --tags --force`; `--prune-tags` did not replace the stale object.

---

## 17. Confirm the site rebuilt — [agent]

`trigger:site` fires after `release:` and rebuilds `cmdly/aria-fm-site`, whose
pages job re-reads the latest release tag from the API and stamps the version
into the HTML. It is `allow_failure: true` — a website hiccup should not paint
the release pipeline red — so check it rather than assume it.

The site links the **version-less alias paths**
(`/-/releases/permalink/latest/downloads/<alias>`), which makes those alias
names a published contract: renaming one breaks the site. `sign-release.sh`
links a signature for each alias too, because an alias is what a name-based
matcher returns first and its `.minisig` has to resolve.

---

## Why this is a runbook and not a checklist item

Contract **C-5** — every published asset carries a signature — was "covered"
by a script that signed a hand-typed list and verified the same list. It
passed every time, including the time it left four of seven assets unsigned.
The independence in step 12, the classification gate in step 6, and the
manifest in steps 7/11 all exist because that specific failure shipped.

Related reading: `packaging/README.md` (AUR / RPM + COPR / Flatpak
invariants), `docs/releases/README.md` (notes format),
`docs/verification/README.md` (where proof goes), `internal/updater/manifest.go`
(what the updater does with the manifest).

## Building the mac artifacts

```
ssh -p 2222 macbook.local
scripts/package-electron.sh <VERSION> mac      # VERSION FIRST, then platform
```

**The argument order is `[VERSION] [PLATFORM]`, and getting it wrong fails
quietly-ish.** `scripts/package-electron.sh mac` does not build for mac: it
builds for **linux** with the version string `"mac"`, because VERSION is `$1`
and PLATFORM defaults to linux. On a Mac that gets as far as fetching the
*linux* cdylib before the Go build refuses to overwrite `build/bin/aria-server`.
Pass the version explicitly:

```
scripts/package-electron.sh "$(git describe --tags --always)" mac
```

The run must stay **attached to the ssh session**: the toolchain lives in a nix
profile and `~/.bun/bin`, and a detached shell loses `bun`. Note that
`bash -lc` also loses it — a plain `ssh host 'bash -s'` is what works.

The signing keychain must be unlocked in the same invocation, or
electron-builder will not find the Developer ID identity and will fall back to
ad-hoc signing:

```
scripts/mac-signing-keychain.sh unlock && scripts/package-electron.sh "$VER" mac
```

## Signing the macOS artifacts without sitting at the Mac

`codesign` cannot reach the **login** keychain from an ssh session. It fails
with `errSecInternalComponent`, and `security show-keychain-info` on the login
keychain answers `User interaction is not allowed`. Since the dmgs are built
over ssh, that would make every release a trip to the machine.

`scripts/mac-signing-keychain.sh` removes that. It builds a **dedicated**
keychain holding only the Developer ID identity, unlocked from a passphrase
file rather than a prompt:

```
scripts/mac-signing-keychain.sh setup            # once
scripts/mac-signing-keychain.sh sign <artifact>  # unlocks, signs, verifies
scripts/mac-signing-keychain.sh verify <artifact>
scripts/mac-signing-keychain.sh status
```

Three details that are easy to get wrong and produce the same error:

- **`security set-key-partition-list` is the line that matters.** Without it the
  key is in the keychain, the keychain is unlocked, and codesign *still*
  answers `errSecInternalComponent`. Unlocking alone is not enough.
- **An unlock does not survive between ssh invocations.** Unlock and sign in one
  command, which is why `sign` unlocks for itself.
- **The passphrase is not a login password.** It guards a keychain containing
  only this identity, it is generated on the Mac, and it lives at
  `~/.config/aria/signing-keychain.pass`, mode 600. The script refuses to run if
  that file is more permissive.

### Verification must name the anchor

**`codesign --verify` is not a signing check.** Measured on a binary whose
signing had just failed with exit 1:

```
codesign --verify --deep --strict  →  exit 0, "valid on disk",
                                      "satisfies its Designated Requirement"
codesign -dv --verbose=4           →  Signature=adhoc, TeamIdentifier=not set
```

clang emits an ad-hoc linker signature and a bare verify is satisfied by it. So
the gate asserts the leaf:

```
codesign --verify --strict \
  -R '=anchor apple generic and certificate leaf[subject.CN] = "Developer ID Application: …"'
```

Red/green, run 2026-09-13 over ssh:

| artifact | requirement check | bare `--verify` |
|---|---|---|
| ad-hoc (clang default) | **exit 1**, refused | exit 0, accepted |
| signed | exit 0, accepted | exit 0 |

A signed artifact reports the full chain — `Developer ID Application` →
`Developer ID Certification Authority` → `Apple Root CA` — plus
`TeamIdentifier=JUY86U46YQ`, `flags=0x10000(runtime)` and a secure `Timestamp`.
The hardened runtime and the timestamp are both required for notarization; an
artifact missing either will sign fine and fail notarization later.

### The macOS artifact gate

`scripts/verify-mac-signature.sh <artifact…>` refuses anything that is not
genuinely signed and notarized. Run it on the Mac against the dmgs before they
are published; it exits non-zero and names which assertion failed.

It checks four things, because the obvious checks do not:

1. the **Developer ID anchor**, by requirement — not "valid on disk"
2. the **hardened runtime** (code only; a dmg is a container and carries no
   such flag — demanding one there refuses a perfectly good image)
3. a **secure timestamp**
4. **every nested mach-o, individually** — the one that matters

Red/green, measured 2026-09-13:

| artifact | `codesign --verify --deep --strict` | this gate |
|---|---|---|
| shipped v0.7.4 dmg (ad-hoc) | — | **1**, 5 failures |
| signed app, one nested binary re-signed ad-hoc | **0 — accepted** | **1**, names `Contents/Resources/aria-server` |
| bare ad-hoc binary | 0 — accepted | **1** |
| notarized + stapled dmg | 0 | **0** |

Row two is the reason this exists. `--deep` does not reach a plain executable in
`Contents/Resources`, aria.fm ships the Go sidecar exactly there, and Apple
rejected that submission while the standard verify called it fine.
