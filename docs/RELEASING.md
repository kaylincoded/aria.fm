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

Every artifact comes out of one script, `scripts/package-native.sh [VERSION]
[linux|mac|win]`, which runs `mygo build` over `cmd/aria.fm` (configured by
`mygo.json` at the repo root) and renames the output to the release asset
names. Those names predate the native app — they are the ones the Electron
releases used — and they are kept exactly, because installs in the field, the
site's download links and the self-updater all look for them.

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
| 8 | Build the mac dmgs and zips on the MacBook | agent |
| 9 | Upload the mac artifacts from the desktop | agent |
| 10 | Check the mac build on the Mac | agent, plus one **human** check |
| 11 | **Sign, pass 2 — the mac artifacts** | **human** |
| 12 | The independent sweep | agent |
| 13 | Publish to the AUR | **human** |
| 14 | Publish to COPR | **human** |
| 15 | Publish to apt | **human** |
| 16 | Per-platform update verification (C-4) | **human** |
| 17 | Confirm the site rebuilt | agent |

---

## The first native release

The first release cut from the native app has a few things no later release
will. Read this before step 0 of that release, and delete the section once it
has shipped.

- **Its tag is v0.9.0** (decided in `aria.fm-i24e.35`). Its notes are
  already drafted in `docs/releases/` under that tag's name, which is what
  the release job, the site's release page and the What's New modal look
  for (`docs/releases/<tag>.md`; a file under any other name is passed over
  without a word). Should the number change after all, `git mv` the draft
  to `<tag>.md` in the commit of step 1: the notes do not state their own
  version anywhere, so the rename is the whole change, and
  `TestPendingReleaseNotesDoNotStateTheirVersion` keeps it that way. The
  placeholder in `packaging/aur-beta/` (`_tag`, `pkgver`, `.SRCINFO`) is
  rewritten by `scripts/bump-aur.sh <tag>` from the first candidate.
- **Windows installs side by side, not over the old one (`aria.fm-i24e.11`).**
  The Electron installer was per-machine: `Program Files`, an HKLM uninstall
  key, a UAC prompt. mygo's NSIS installer is per-user:
  `%LOCALAPPDATA%\Programs\aria.fm`, an HKCU uninstall key, no elevation. An
  Electron install that self-updates launches the new installer, which puts
  the native app beside the old one — two Start menu entries, and the Electron
  app still runnable. The native app says so once, in a notice that names
  the old version and Settings ▸ Apps (`internal/window/oldinstall.go`); its
  registry read has never run on Windows, and the installer hook that would
  remove the old install is a draft that is not shipped
  (`packaging/README.md`, "Windows: the per-machine Electron install", with
  both manual tests). So the release notes must tell Windows users to
  uninstall the old version from Settings → Apps, and the step 16 Windows
  run must record what the user is left with and whether the notice came
  up. The native app
  asks a still-running 0.8.x app to close when it starts
  (`aria.fm-i24e.25`, `internal/migrate/electron/electronapp.go`); that has never run on
  Windows, so the same step records whether one window or two were left
  after the installer's last page, and what `aria.log` says about "the
  previous version".
- **Linux: the hand-over from a running 0.8.x app has never met Electron
  (`aria.fm-i24e.31`).** On Linux the native app finds a 0.8.x aria.fm still
  running by the `SingletonLock` in `~/.config/aria.fm` and sends it SIGTERM
  (`internal/migrate/electron/electronapp_linux.go`). The tests run that against a stand-in
  process on a real kernel; that the Electron app quits on the signal and
  stops its sidecar is read from its source, not seen. The step 16 Linux run
  starts this release twice with 0.8.2 open, once as the AppImage beside the
  0.8.2 AppImage and once after upgrading the installed package under the
  running app, and records whether one window or two were left, whether
  `pgrep -x aria-server` is empty, and what `aria.log` says about "the
  previous version".
- **On macOS, "Restart now" in the Electron app closes it and nothing comes
  back (`aria.fm-i24e.19.44`; suspected, not yet seen on a Mac).** The update
  itself is applied: the zip is verified and the bundle swapped. But Electron
  relaunches through a helper inside its own bundle
  (`Contents/Frameworks/aria.fm Helper.app`), and by then the bundle at that
  path is the native one, which has no `Frameworks`, so only the quit takes
  effect. Nothing can be changed in the Electron builds already installed, so
  the release notes say it: "macOS: open aria.fm again after this update",
  under `### 🖥 Platform` in this release's notes (the release page and
  the site are where someone whose app just vanished will look; the What's New
  modal only shows once the new app is open, which is too late for this). If
  the step 16 run shows the app does come back, take the line out.

  The step 16 macOS run for this release is done through the app's own
  buttons (see "Then once through the app" there) and records what happened:
  whether the app came back, and what About reports after reopening.
- **The packaging manifests name 0.8.1 until they are bumped.** The AUR
  PKGBUILD, the RPM spec, the flatpak manifest and the Homebrew cask already
  describe the native tarball layout (`aria-fm`, `aria-fm.desktop`,
  `aria-fm.png`), but their version and hash fields still point at the
  Electron 0.8.1 assets, which contain none of those files. Building any of
  them from the tree before steps 13–14 and the manual flatpak/cask bump fails
  at install. That is expected; bump, don't patch.
- **Step 16's N-1 side is an Electron install.** The cross-shell update is the
  one worth proving: 0.8.1 (Electron) → the first native tag, per platform.
  The asset names are unchanged precisely so the 0.8.1 updater finds them.
  Two things do not carry over and belong in the release notes: the Electron
  app's sidebar mode and zoom, which lived in its localStorage and are
  removed with it, not imported (`aria.fm-i24e.6`), and the Windows install
  location above.

---

## Release candidates (the beta channel)

A tag with a pre-release suffix, `v0.9.0-rc1`, is a release candidate. It
reaches installs on the beta channel (aria.fm-pekr): self-updating installs
whose Preferences say Beta, and Arch users of `aria-fm-beta-bin`. Cut it with
the same steps as a release, with these differences:

- **It never becomes "latest".** CI's `release:date` job dates the release one
  second before the current latest one, so the site's download buttons, its
  version stamp and updaters older than 0.8.2 keep pointing at the stable
  release. `trigger:site` does not run (step 17 is skipped). If the job fails
  with "no latest release to date … behind", do not publish around it.
- **Step 13 publishes `aria-fm-beta-bin`.** `scripts/bump-aur.sh v0.9.0-rc1`
  and `scripts/publish-aur.sh v0.9.0-rc1` pick `packaging/aur-beta` from the
  tag; pkgver becomes `0.9.0rc1`. The first time, the AUR repo for
  `aria-fm-beta-bin` has to be created by pushing to it.
- **Steps 14 and 15 are skipped.** `publish-copr.sh` and `publish-apt.sh`
  refuse candidate tags: neither has a beta channel yet (aria.fm-pekr.10), and
  dpkg would sort `aria-fm_0.9.0-rc1` above the final 0.9.0.
- **Flatpak and Homebrew are not bumped** for a candidate.
- Release notes: `docs/releases/v0.9.0-rc1.md` when there is something to say
  to testers; otherwise the generic fallback is fine.

---

## 0. Pre-flight — [agent]

Check all of these before cutting the tag. Each one is a thing that has
stopped a release after the tag was already public, which is the expensive
place to find out.

- [ ] `docs/releases/<tag>.md` is written (step 1).
- [ ] `librespot-ffi.version` points at a librespot-ffi release that publishes
      a cdylib for **every** arch this release ships (step 2), and
      `librespot-ffi.sha256` was regenerated for it with
      `scripts/pin-librespot-ffi.sh`, then the Rust crates' license list
      for that version if it publishes none
      (`scripts/gen-crate-notices.sh`), then the notices
      (`go test . -run TestNoticesAreCurrent -update`). `go test .` fails
      until all three agree (`packaging/README.md`, "Third-party notices").
- [ ] `main` is green — the `check` job (step 3).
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
- [ ] **Every play shape still plays on the real player** (aria.fm-9soz).
      Quit aria.fm first (the rig takes the single-instance device), then:

      ```bash
      scripts/live-lock.sh -- scripts/live-proof-run.sh playshape
      ```

      It needs a signed-in account and no one at the keyboard: about three
      minutes of music from the account's own library, each shape sent
      through the App call a click makes, each judged on the track the
      player started. `VERDICT: PASS` or no tag. A failing shape names the
      Web API status and the player's own error; that is the finding, not
      a flake to rerun past. It exists because 0.9.0 shipped a bare-list
      play the service had stopped accepting, and every test passed
      against a fake that accepts anything (aria.fm-4n0l).

A dry run costs nothing and needs no key — do it before you commit to a tag:

```bash
scripts/release-manifest.sh --self-test      # the classification table, offline
scripts/verify-release-signatures.sh --self-test   # can the sweep still read the trust anchor?
```

Both also run in CI on every push, for the reason in step 12.

---

## 1. Write the release notes — [agent]

```bash
$EDITOR docs/releases/<tag>.md        # e.g. docs/releases/v0.9.0.md
$EDITOR docs/release-history.md       # the compact changelog entry, too
```

Format and section vocabulary: `docs/releases/README.md`. Optional YAML
front-matter carrying 3–5 bullets feeds the in-app What's New modal
(`aria.fm-7lx1`), and its `date` is shown in the app's list of releases: set it
to the day you tag. `scripts/release-notes.sh` strips both from the GitLab body.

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

The app `go:embed`s the librespot cdylib on linux and darwin and ships
`librespot_ffi.dll` beside `aria.fm.exe` on Windows, so the fetch is a
build-time dependency of every packaging run. The pin must resolve to a
published artifact for each arch in this release:
`liblibrespot_ffi-linux-{x86_64,aarch64}.so`, `librespot_ffi.dll`, and — for
the mac build — `liblibrespot_ffi-darwin-{arm64,x86_64}.dylib`. The mac build
needs **both** darwin dylibs: the universal app embeds the two `lipo`'d
together.

The fetch deliberately fails rather than falling back to another arch: a
wrong-arch cdylib compiles fine and only fails at `dlopen` on a user's
machine.

**Failure looks like:** `build:linux-arm64` dies at the cdylib fetch. That job
is **not** `allow_failure` and **is** in `release:`'s `needs`, so the release
job never runs and the tag publishes nothing. A missing darwin dylib does not
show up in the pipeline at all — there is no mac job — and only surfaces at
step 8, after the tag is public. librespot-ffi's darwin lane is
`allow_failure` upstream, so a librespot-ffi tag can exist without the
dylibs. Check, don't assume.

---

## 3. Confirm `main` is green — [agent]

`check` must be passing on the commit you are about to tag. It does not run
on tags — its rules are push/MR — so a tag pipeline will happily package a
commit whose tests never ran.

`check` runs `go test ./...` (the `cmd/aria.fm` tests take about 7 minutes,
and on Linux need Pango and fontconfig for real text layout), the behavior
gates, and the darwin/windows cross-compiles. Locally, the same gates:
`scripts/ci-local.sh` (wired as a pre-push hook; run `scripts/install-hooks.sh`
once per clone).

---

## 4. Cut and push the tag — [agent]

```bash
git tag -a v0.9.0 -m "aria.fm v0.9.0"
git push origin v0.9.0
```

This is the point of no return: the tag is what triggers packaging, uploading
and the GitLab release. Everything after this is repair rather than
prevention.

---

## 5. Watch the tag pipeline — [agent]

Five jobs fire on `$CI_COMMIT_TAG`. The three build jobs run on
`golang:1.27-trixie`:

| Job | Produces | Blocks the release? |
|---|---|---|
| `build` | `aria-fm-<tag>-linux-x86_64.tar.gz`, `aria.fm-<ver>.AppImage`, `aria-fm_<ver>_amd64.deb` | yes |
| `build:linux-arm64` | `…-linux-aarch64.tar.gz`, `aria.fm-<ver>-arm64.AppImage`, `aria-fm_<ver>_arm64.deb` (cross-built on the x86 runner) | yes |
| `build:windows` | `aria-fm-setup-<tag>.exe` (mygo's NSIS installer, cross-built with the image's `makensis`; `retry: 2`) | yes |
| `release` | the GitLab release + every asset link | — |
| `trigger:site` | rebuilds `cmdly/aria-fm-site` (step 17) | no — `allow_failure` |

Each build job runs `scripts/package-native.sh "$CI_COMMIT_TAG" <platform>`
and uploads straight to the generic package registry; `release` only creates
links to URLs that are deterministic from the tag.

**There is no mac job.** The dmgs and zips are signed with the Developer ID in
the MacBook's signing keychain and notarized from there, so they are built by
hand in step 8. `release` creates the four mac links (two dmgs, two zips, plus
their version-less aliases) unconditionally, so a release page always
advertises mac downloads that 404 until step 9 fills them.

**Failure looks like:** a red `build`, `build:linux-arm64` or `build:windows`
means no release exists at all. `package-native.sh … win` exits 1 if mygo
wrote no installer — mygo skips the installer with only a note when
`makensis` is missing, and a release without it would link a 404.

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
  it names already resolves. Pass 2 regenerates it — which is how the mac
  artifacts get into it.

**Failure looks like:** the script ends with

> The independent sweep found unsigned or unverifiable artifacts.
> That is the check that matters — do not announce this release.

and exits 1. **After pass 1 this is expected**, and it is not about signing:
the mac links `release:` advertised do not resolve yet. The script says so
itself. Read the sweep's per-line output — if every `FAIL` row is a mac dmg or
zip link, continue to step 8. If anything else is failing, stop.

---

## 8. Build the mac dmgs and zips on the MacBook — [agent]

The Mac's login shell is **fish**, so pipe a `bash` script in rather than
passing a command string:

```bash
printf '%s\n' \
  'set -euo pipefail' \
  'export PATH="$HOME/.nix-profile/bin:$PATH"' \
  'cd ~/Projects/aria.fm' \
  'git fetch --tags --force origin' \
  'git checkout --detach v0.9.0' \
  './scripts/package-native.sh v0.9.0 mac' \
  'ls -la dist/mac/*.dmg dist/mac/*.zip' \
  | ssh -p 2222 macbook.local bash -s
```

The Mac needs Go at the `go.mod` version (1.27.3) or newer, `jq` (the script
stamps the version into `mygo.json`), and Xcode's command-line tools
(`xcrun`, `lipo`, `ditto`). No Node, no Bun.

`package-native.sh … mac`, in one invocation:

1. refuses to build unless `HEAD` is the commit `origin` says the tag points
   at (below);
2. unlocks the dedicated signing keychain (`scripts/mac-signing-keychain.sh
   unlock`);
3. fetches both darwin dylibs, then runs `mygo build -platform darwin/arm64
   -sign "$ARIA_SIGNING_IDENTITY"` and, after `lipo`ing the two dylibs into
   the embed slot, the same for `darwin/universal` — each producing a signed
   `aria.fm.app` and dmg, plus a zip of the `.app` made with `ditto`;
4. runs `scripts/mac-notarize.sh` (`ARIA_MAC_OUT=dist/mac`), which notarizes
   each `.app` and staples it, rebuilds the zips around the stapled bundles,
   then signs, notarizes and staples each dmg;
5. runs `scripts/verify-mac-signature.sh` over all four artifacts and refuses
   (exit 1, "Do not publish") if any fails.

Output, in `dist/mac/`: `aria-fm-<tag>-mac-arm64.{dmg,zip}` and
`aria-fm-<tag>-mac-universal.{dmg,zip}`. The zips are what an in-place macOS
update applies (`aria.fm-qcdr`); the dmgs are the download-and-drag artifact.

`ARIA_SKIP_NOTARIZE=1` skips step 4 for a local trial; step 5 then refuses
the result, so it cannot be published by accident.

**Four things that will cost you a build if you get them wrong:**

- **The argument order is `[VERSION] [PLATFORM]`.** `scripts/package-native.sh
  mac` does not build for mac: it builds for **linux** with the version string
  `"mac"`, because VERSION is `$1` and PLATFORM defaults to linux. No dmg comes
  out. Always pass the version first — on the Mac,
  `scripts/package-native.sh "$(git describe --tags --always)" mac` if you
  are not typing the tag.
- **The tag-vs-remote guard.** For a `vX.Y.Z` version the script compares
  `HEAD` against `git ls-remote origin refs/tags/<tag>^{}` and refuses on a
  mismatch, printing the fix (`git fetch --tags --force origin && git
  checkout --detach <tag>`). If the tag is not on the remote at all it only
  warns and builds — so push the tag (step 4) before building. Why the guard
  exists is in step 16.
- **Stay attached to the ssh session.** The Mac's toolchain PATH comes from
  its nix profile; a detached shell (`nohup`, a backgrounded job, a
  `bash -lc` wrapper) loses it and the build dies on a missing tool. A plain
  `ssh host bash -s` with the script piped in, as above, is what works. Let it
  run to the end in the foreground — notarization waits on Apple and takes
  minutes.
- **Never sync into `~/Projects/aria.fm` on the Mac.** That checkout is the
  dmg workspace — normally a detached HEAD at the tag being cut, often with
  local edits. Never `git pull`, `rsync --delete` or copy a tree into it; move
  it with `git fetch` and `git checkout --detach <tag>` only.

**Failure looks like:** the cdylib fetch failing (step 2 — no darwin dylib at
the pinned version); `errSecInternalComponent` from codesign (the keychain
was not unlocked in this invocation — see "Signing the macOS artifacts
without sitting at the Mac" below); `FAIL notarization of …` followed by
Apple's log naming the binaries at fault; or `REFUSED — these artifacts are
not properly signed`, with the failing assertion named above it.

---

## 9. Upload the mac artifacts from the desktop — [agent]

Copy them back and upload from the desktop, to the same generic-registry
endpoint `sign-release.sh` publishes signatures to:

```bash
mkdir -p /tmp/aria-mac && rm -f /tmp/aria-mac/*
scp -P 2222 'macbook.local:Projects/aria.fm/dist/mac/aria-fm-<tag>-mac-*' /tmp/aria-mac/

for f in /tmp/aria-mac/aria-fm-<tag>-mac-*.{dmg,zip}; do
  env -u GITLAB_TOKEN glab api --method PUT --input "$f" \
    "projects/cmdly%2Faria.fm/packages/generic/aria-fm/<tag>/$(basename "$f")"
done
```

Upload all four. The zips matter as much as the dmgs: the signed manifest
addresses each artifact by its `/-/releases/<tag>/downloads/<name>` URL, so a
missing zip advertises a 404 to every Mac that tries to update.

The asset links already exist — `release:` created them in step 5 — so
uploading the files is all that is needed for them to start resolving. The
names must match exactly: `release:` hardcoded them from the tag, and
`classify()` matches on shape.

**Failure looks like:** a 403 (a stray `GITLAB_TOKEN` — note the `env -u`), or
a successful upload under a name that does not match, which surfaces in step 6
as an unclassified file and in step 12 as a still-dead link.

---

## 10. Check the mac build on the Mac — [agent, plus one human check]

Signing and notarization were already gated in step 8. What that does not
prove is that the app loads its cdylib and plays. There is no scripted darwin
gate for that, so run the pieces over ssh in the workspace, which is at the
tag:

```bash
printf '%s\n' \
  'set -euo pipefail' \
  'export PATH="$HOME/.nix-profile/bin:$PATH"' \
  'cd ~/Projects/aria.fm' \
  'go run ./cmd/ffi-smoke' \
  'scripts/verify-mac-signature.sh dist/mac/*.dmg dist/mac/*.zip' \
  | ssh -p 2222 macbook.local bash -s
```

`ffi-smoke` goes locate → `dlopen` → every `lrs_*` symbol → `lrs_version`
equals the pin, and exits non-zero naming the stage that failed.

**[human] Audio cannot be proven over ssh.** An ssh session has no audio
session, so CoreAudio accepts the samples and never drains — the tone starts
and the process hangs. In a real terminal **on** the Mac, run
`go run ./cmd/audio-smoke -seconds 1` and listen for the tone, then open the
arm64 dmg, drag the app out, and confirm it launches without a Gatekeeper
warning.

---

## 11. Sign, pass 2 — the mac artifacts — [human]

**No agent can do this step.** Same key, same passphrase prompts.

```bash
scripts/sign-release.sh <tag>
```

Signing is two-pass in practice, and that is a property of the flow rather
than a mistake: the mac artifacts are built by hand **after** the pipeline,
and signing cannot reach what is not published yet. The already-signed check
makes this cheap — it skips every artifact whose published signature
verifies, so the passphrase is asked only for the four new mac files and the
manifest.

This pass also regenerates, re-uploads and re-signs the manifest, so the
manifest now describes the mac artifacts.

**Failure looks like:** the same sweep summary as pass 1 — but this time there
is no expected-failure escape hatch. A `FAIL` row here is a real one.

---

## 12. The independent sweep — [agent]

```bash
scripts/verify-release-signatures.sh <tag>
```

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

**Every release MUST be fully signed.** This is a cliff, not a preference. An
install resolves its update through the **signed manifest**: it fetches
`<asset>.minisig`, and `internal/updater/verify.go` fails closed when that
fetch does not produce a valid signature. Publish an unsigned release and
every self-updating install fetches a `.minisig`, gets a 404, and refuses the
update. They do not fall back to unsigned — that path does not exist.

**Failure looks like:** `N passed, M failed` with `M > 0`, exit 1. Per-row:

- `no <file>.minisig published` → run step 7/11.
- `signature did not verify against the shipped key` → the artifact was
  re-uploaded after signing, or the key in `verify.go` is not the key that
  signed it. Do not announce the release.
- `link returns 404` → an advertised link with no file behind it. For the mac
  artifacts before step 9, expected. For anything else, the release page is
  offering a download that does not exist.

Also note the `--self-test` this script carries and CI runs on every push: it
checks the script can still read `updatePublicKey` out of the source. When the
declaration changed from `const` to `var`, the grep silently matched nothing
and took the release flow's only independent check with it.

---

## 13. Publish to the AUR — [human]

```bash
scripts/bump-aur.sh <version>      # e.g. 0.9.0 — fetches both tarballs, recomputes sha256, regenerates .SRCINFO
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

The flatpak manifest and the Homebrew cask are **not** bumped by any script;
`packaging/README.md` has the per-release commands for both.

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

The MR is set to merge when its pipeline succeeds, because the project sets
`only_allow_merge_if_pipeline_succeeds` and an immediate merge is refused with
a bare `405`. GitLab refuses that request too until the MR has a pipeline
attached, so the script first waits for one (up to 5 minutes); asking straight
away is what ended the v0.10.0 run (aria.fm-7shq). It is safe to re-run at any
point: while the bump's MR is still open, a re-run waits on that MR instead of
bumping again. The script then waits **up to 20 minutes** for the bump to reach
`main`, printing a heartbeat each minute. That wait is not optional: the build
targets the default branch, so triggering it early builds the previous
version's spec and reports success.

**Failure looks like:** `<arch> tarball for v<ver> not published yet`, or an MR
that 403s — the latter is almost always an exported `GITLAB_TOKEN` for another
account overriding the `glab` login. If it stops with `the bump has not reached
main after 20 minutes`, the pipeline is slow or red; re-run the script, which
picks the open MR back up.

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
install of the previous release to update *from*. Per platform: install N-1,
let the in-app check run, apply, confirm the app comes back reporting N. For
the first native release, N-1 is the Electron 0.8.1 — see "The first native
release" above.

Each platform applies differently, and each depends on the asset names staying
what they are: the AppImage replaces the file at `$APPIMAGE`, which the
updater trusts only when the running executable is inside `$APPDIR` (an
AppImage moved or renamed while it runs is refused with a message, not
updated at the path it left); macOS downloads
the zip and swaps the `.app`; Windows downloads and runs the installer.

Watch for the three distinct outcomes the updater separates — up to date,
newer-but-not-applyable, and applyable. `applyable: false` is a positive
statement, not an omission: the dmgs, the debs and the linux tarballs declare
it, so those installs must report "a newer release exists but this install
cannot update itself" with a download link, never "you are up to date". That
conflation is exactly what told every Mac it was current while newer releases
sat published (`aria.fm-dsvh`, `aria.fm-bwq`).

### Run it with `cmd/update-probe`, not by hand — [agent]

The run is a command, so each platform is done the same way:

```bash
go run ./cmd/update-probe -from 0.8.1            # check only
go run ./cmd/update-probe -from 0.8.1 -apply     # check, verify and apply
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
| Windows | `DisplayVersion` under the app's uninstall key, before and after — HKCU for a native install, HKLM for an Electron one |
| macOS | `CFBundleShortVersionString`, plus `codesign -dv`, `stapler validate`, `spctl` |

On Windows this is not pedantry: `applyViaInstaller` hands off to NSIS and
returns immediately, so `"applied": true` means *the installer was launched*
and nothing more. The updater cannot witness its own handoff.

Record the run in `docs/verification/<bead-id>.md`.

### Then once through the app — [human]

`cmd/update-probe` and `TestC4` call `internal/updater` directly. Everything
the app puts in front of it is skipped: whether the install reads as
package-managed (which hides the Check button altogether), Preferences ▸
About's check and apply, and "Restart now". A probe run can pass on a
platform where the app itself cannot update, or updates and does not come
back (`aria.fm-i24e.19.10`, `.11`, `.44`).

So on each platform, after the probe run, do it once the way a user does:

1. Install N-1 and start it from its launcher, not a terminal.
2. Preferences ▸ About ▸ **Check for updates**. It must offer N. "Updates are
   managed by your package manager" on an AppImage, a dmg install or the
   Windows installer is a failure of this step.
3. Apply it, and click **Restart now** when it is offered.
4. Record what happened without helping it: did the app come back by itself,
   and what version does About report? If it did not come back, open it by
   hand and record the version then.

For the first native release the macOS run is expected to end at "did not
come back"; that is the line in the release notes above. Any other platform
not coming back is a bug in N.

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

That last one is now guarded: `scripts/package-native.sh` compares `HEAD`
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

## 18. Copy the release to the GitHub mirror — [agent]

`github.com/kaylincoded/aria.fm` is a read-only push mirror of this repository
(aria.fm-r6pu): GitLab pushes every branch and tag to it, but not releases.
Once both signing passes are done, copy the release's notes and every file,
signatures included:

```bash
scripts/mirror-release-github.sh <tag>
```

It needs `gh` signed in as `kaylincoded`. The files are copied byte for byte,
so each `.minisig` still verifies; a re-run skips what GitHub already has.
GitLab blocks an IP for an hour once its anonymous requests pass a limit: one
release fits under it, but for a backfill (`--all`) set `ARIA_GITLAB_TOKEN` to
a `read_api` token (`ssh git@gitlab.com personal_access_token <name> read_api 1`)
and revoke it afterward. GitHub Actions is off on the mirror and stays off: no
CI runs there.

---

## Why this is a runbook and not a checklist item

Contract **C-5** — every published asset carries a signature — was "covered"
by a script that signed a hand-typed list and verified the same list. It
passed every time, including the time it left four of seven assets unsigned.
The independence in step 12, the classification gate in step 6, and the
manifest in steps 7/11 all exist because that specific failure shipped.

Related reading: `packaging/README.md` (AUR / RPM + COPR / apt / Flatpak /
Homebrew), `docs/releases/README.md` (notes format),
`docs/verification/README.md` (where proof goes), `internal/updater/manifest.go`
(what the updater does with the manifest).

## Building the mac artifacts outside a release

The same script, with the same rules as step 8, run on the Mac:

```
scripts/package-native.sh "$(git describe --tags --always --dirty)" mac   # VERSION FIRST, then platform
task darwin:build VERSION=v0.9.0                                         # the same, via Taskfile
```

A version that is not `vX.Y.Z` skips the tag-vs-remote guard. Add
`ARIA_SKIP_NOTARIZE=1` to skip the Apple round trip; the verification at the
end then refuses the artifacts, which is what you want for anything that is
not going to be published.

## Signing the macOS artifacts without sitting at the Mac

`codesign` cannot reach the **login** keychain from an ssh session. It fails
with `errSecInternalComponent`, and `security show-keychain-info` on the login
keychain answers `User interaction is not allowed`. Since the mac artifacts
are built over ssh, that would make every release a trip to the machine.

`scripts/mac-signing-keychain.sh` removes that. It builds a **dedicated**
keychain holding only the Developer ID identity, unlocked from a passphrase
file rather than a prompt:

```
scripts/mac-signing-keychain.sh setup            # once
scripts/mac-signing-keychain.sh unlock           # what package-native.sh and mac-notarize.sh call
scripts/mac-signing-keychain.sh sign <artifact>  # unlocks, signs, verifies
scripts/mac-signing-keychain.sh verify <artifact>
scripts/mac-signing-keychain.sh status
```

`package-native.sh … mac` unlocks the keychain itself before `mygo build
-sign`, and `mac-notarize.sh` unlocks it again before signing the dmgs, so a
release build needs nothing extra. Three details that are easy to get wrong
and produce the same error:

- **`security set-key-partition-list` is the line that matters.** Without it the
  key is in the keychain, the keychain is unlocked, and codesign *still*
  answers `errSecInternalComponent`. Unlocking alone is not enough.
- **An unlock does not survive between ssh invocations.** Unlock and sign in one
  command. If you sign anything by hand, do it in the same `ssh … bash -s` as
  the unlock, or use `sign`, which unlocks for itself.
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
genuinely signed and notarized. `package-native.sh … mac` runs it over every
dmg and zip as its last step and will not finish without it; it exits
non-zero and names which assertion failed.

It checks, per artifact:

1. the **Developer ID anchor**, by requirement — not "valid on disk"
2. the **hardened runtime** (code only; a dmg is a container and carries no
   such flag — demanding one there refuses a perfectly good image)
3. a **secure timestamp**
4. **every nested mach-o, individually** — `--deep` skips executables outside
   the standard bundle locations
5. for a dmg, a **stapled ticket** and Gatekeeper acceptance; for a zip, the
   same for the `.app` inside it, extracted with `ditto`

Red/green, measured 2026-09-13 on the Electron bundle:

| artifact | `codesign --verify --deep --strict` | this gate |
|---|---|---|
| shipped v0.7.4 dmg (ad-hoc) | — | **1**, 5 failures |
| signed app, one nested binary re-signed ad-hoc | **0 — accepted** | **1**, names the nested binary |
| bare ad-hoc binary | 0 — accepted | **1** |
| notarized + stapled dmg | 0 | **0** |

Row two is why check 4 exists: `--deep` did not reach a plain executable in
`Contents/Resources`, and Apple rejected that submission while the standard
verify called it fine. The native bundle embeds its dylib instead of shipping
it as a file, but the per-binary check costs nothing and stays.
