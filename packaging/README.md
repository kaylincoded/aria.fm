# Packaging

Three distro packages, all repacking the same published release tarball rather
than building from source:

| Path                  | Target                     | Artifact consumed                          |
| --------------------- | -------------------------- | ------------------------------------------ |
| `aur/PKGBUILD`        | Arch (AUR, `aria-fm-bin`)  | `aria-fm-v<ver>-linux-<arch>.tar.gz`       |
| `rpm/aria-fm.spec`    | Fedora / COPR              | `aria-fm-v<ver>-linux-<arch>.tar.gz`       |
| `flatpak/fm.aria.Client.yml` | Flatpak / Flathub   | `aria-fm-v<ver>-linux-<arch>.tar.gz`       |

None of them build from source. The tarball produced by
`scripts/package-electron.sh` already contains the Electron shell, its bundled
Chromium runtime, and the Go sidecar with the librespot cdylib `go:embed`ed
into it. Fedora proper would reject a bundled Chromium outright, so the RPM
targets COPR and self-hosted repos — the same audience as the AUR package.

## AppStream metadata

There is one metainfo file and it lives at `flatpak/fm.aria.Client.metainfo.xml`.
The flatpak installs it directly. The release tarball now carries a copy too:
`scripts/package-electron.sh` stages it beside `aria.desktop` and `aria.png`, so
the RPM and AUR packages can install it without a new `Source`, an extra AUR
source URL, or anything from rpkg — both already unpack that tarball.

Exactly one line legitimately differs between the two copies. The flatpak
installs `fm.aria.Client.desktop`; the RPM and AUR packages install
`aria.desktop`. So the packaging script rewrites the `<launchable>` on its way
into the tarball, and *checks the rewrite landed*: a `sed` matching nothing is
not an error under `set -e`, and the breakage it would cause is silent and
remote — a metainfo naming a desktop file the package never installs, which
software centres answer by offering no launch button at all.

The component `<id>` is deliberately `fm.aria.Client` in all of them. It
identifies the app, not the package, so AppStream merges them: someone with
Flathub and the COPR both enabled sees one application offered from two sources
rather than two applications. Do not give the RPM an id of its own.

Without this metadata a package appears in KDE Discover and GNOME Software as a
bare package hit in search rather than as an application with icon, summary and
description. It does not make the COPR *discoverable* — nothing short of Flathub
does that — it makes it present properly for someone who has enabled it.

### Screenshots

`screenshots/*.png` are referenced by the metainfo over GitLab's raw endpoint,
which was checked to return a real `image/png` content-type rather than
`text/plain`. They are pinned to `main`, not to a tag, so the listing tracks the
current UI; Flathub mirrors screenshots into its own CDN at build time, so the
raw endpoint is not in any user's hot path once review is done.

They live in this repo, beside the metainfo that names them, so the two version
together — a screenshot rename and the reference to it cannot end up in
different commits, or different repos.

**PNG, not WebP, deliberately.** AppStream 1.2 accepts WebP: it fetches one and
validates it without complaint. But the software centre reading this file is
whatever the user's distro shipped, and older AppStream does not. PNG costs
about a megabyte across the three and is understood by every version that has
ever existed. Do not "optimise" these to WebP.

**Provenance, which is the awkward part.** They are not captured from a running
aria.fm. They come from the *site* repo (`cmdly/aria.fm-site`), whose
`tools/capture-mkt.ts` serves the real frontend against the fixture data in
`tools/mock-marketing.ts` and shoots it at 1360x850 with deviceScaleFactor 2.
That is the genuine UI — not a mockup — with a stand-in library, which it has to
be, since a real one is somebody's personal Spotify account.

To regenerate:

```sh
# in the site repo
bun tools/mock-marketing.ts        # serves the mock on :34198
bun tools/capture-mkt.ts           # writes tools/out/m-*.png at 2720x1700
# then, per shot, into this repo:
magick tools/out/m-<name>.png -resize 1600x1000 -strip \
  ../aria.fm/packaging/screenshots/<name>.png
```

1600x1000 is the native aspect exactly (2720x1700 is 16:10), so the resize adds
no letterboxing and the `width`/`height` in the metainfo stay honest. `-strip`
drops EXIF, which otherwise carries capture metadata into a published asset.
`tools/out/` is gitignored in the site repo, so the 2x originals are local-only
— regenerate rather than hunt for them.

Known wart: the sidebar in these shots reads v0.6.7, the version they were
captured at. Cosmetic, and only worth fixing next time they are regenerated.

### The RPM and AUR packages do not install it yet, on purpose

**A package may only require a file the tarball it is built from actually
contains.** The spec and the PKGBUILD both build from a *published* release
tarball, and every tarball published before the change above lacks the metainfo
— verified against v0.8.0, which carries `aria.desktop`, `aria.png` and
`LICENSE` and nothing else of the sort.

So adding `install -Dm644 fm.aria.Client.metainfo.xml` to either package today
does not add a file; it breaks the build, for COPR and AUR alike, until the
first release produced by the changed script exists. Wiring the two consumers up
is therefore gated on that release rather than done here.

The same shape applies to anything else added to the tarball later: land the
producer, ship a release, then teach the consumers to expect it. It is the same
rule as the hash pinning below — packaging follows what has actually been
published, never what is about to be.

## Debian / Ubuntu

Unlike the AUR, RPM and Flatpak packages, the `.deb` is **not** a repack of the
release tarball — it is an electron-builder target, produced in the same CI job
as the AppImage and uploaded beside it. `electron/package.json` carries the
config; there is no file under `packaging/deb/` and deliberately so.

**The dependency list is hand-written and mirrors the RPM's.** electron-builder
26's default is wrong for this app in two ways that both matter: it lists
`libappindicator3-1`, which no longer exists in Debian trixie or Ubuntu 24.04
and would make the package uninstallable there, and it omits `libasound2`,
which is the one dependency this project's own notes call load-bearing —
Chromium carries a hard `NEEDED` on `libasound.so.2` and the sidecar `dlopen`s
the same soname. The list in `deb.depends` is the RPM's `Requires:` translated
package for package.

Each entry that was renamed in the 64-bit-time transition is written as an
alternative (`libasound2t64 | libasound2`), so one package installs on bookworm
and on trixie/noble alike rather than one of them silently failing.

**The maintainer scripts are electron-builder's, untouched.** Setting
`deb.afterInstall` does not add to the default template, it *replaces* it — and
that template does more than it looks: `update-alternatives` for the binary
link, a chrome-sandbox suid that is conditional on whether the kernel gives the
app user namespaces (more careful than the RPM's unconditional 4755), mime and
desktop database refreshes, and installation of an AppArmor profile, which is
what keeps Electron working on Ubuntu 24.04+. Overriding it to add a one-line
symlink would quietly drop all of that. Do not.

### The apt repository

`scripts/publish-apt.sh` builds the static repo served at `https://aria.fm/apt`.
It runs **locally after a release is signed**, like `bump-aur.sh` and
`publish-copr.sh` and for the same reason — the signing key never reaches a
runner.

Why not a Launchpad PPA, which would be one command less for the user:
Launchpad builds from source in an **offline** builder. This app cannot be
built that way — it bundles Chromium and its build fetches Electron and
librespot-ffi from the network — which is the same reason nothing here is a
from-source package. Working around it means a source package wrapping ~100 MB
of prebuilt binaries per arch per Ubuntu series, plus a second signing key
registered with Launchpad. And a PPA only reaches Ubuntu; `add-apt-repository
ppa:` does not work on Debian.

**The repo holds metadata only.** A conventional apt repo keeps the packages
under `pool/` beside the indexes. Two debs is ~200 MB per release, and the
site's pages job pins `artifacts: expire_in: never` so the legal pages cannot
go dark — so a pool would grow forever. Instead the site carries one rule in
`_redirects`:

```
/apt/pool/main/a/aria-fm/*  https://gitlab.com/cmdly/aria.fm/-/releases/permalink/latest/downloads/:splat  302
```

apt follows redirects, so it cannot tell. The rule needs no per-release edit:
`permalink/latest/downloads/` resolves the *versioned* filename as well as the
aliases, and the script always writes a `Packages` naming the current version.

Publishing a release into it:

```sh
scripts/publish-apt.sh 0.8.0 --gpg-key <repo-signing-key-id>
# then copy dist/apt/dists and dist/apt/key.asc into cmdly/aria.fm-site
# under apt/, commit, and let Pages deploy
```

The script refuses to build from anything it cannot vouch for: it downloads
each published `.deb` and its `.minisig` and verifies them against
`aria-fm-release.pub` before writing a byte. Without `--gpg-key` it emits an
unsigned tree, which apt will reject — useful for inspecting the metadata,
useless for publishing.

**The repo signing key.** RSA-4096, sign-only, no expiry:

```
aria.fm apt repository <kaylin@cmdly.dev>
52731224 F51325D3 FB66F548 399917BE 93400A04
```

Deliberately *not* the minisign release key — apt cannot verify minisign, and
the two attest different things: one the artifacts, one this index. The public
half is published at `https://aria.fm/apt/key.asc`; the script re-exports it on
every run.

No expiry, on purpose. A lapsed repo key breaks `apt update` for every user at
once, with no warning a solo maintainer would notice in advance, and the
recovery is worse than the risk it hedges. Compromise is covered instead by the
revocation certificate gpg wrote at generation time. That file is as sensitive
as the key — anyone holding it can kill the repo — so it does not stay in
`~/.gnupg`, where gpg would happily reach for it. It lives beside the minisign
release key in `~/.config/aria-fm-signing/`, which is signing material only and
nothing else.

Note that directory is **not** `~/.config/aria.fm`. That one is the Electron
app's own userData on Linux — Cookies, Cache, Preferences, the sidecar log —
and both keys used to sit inside it, in a tree the app itself writes to and
that clearing app data or reinstalling could take with them.

To rotate later, publish the new public key alongside the old one for a release
or two before dropping the old — a user who has not run `apt update` in that
window otherwise just sees the repo break.

The secret half is passphrase-protected, so `publish-apt.sh --gpg-key` prompts
through pinentry and **cannot run unattended** — not from CI, and not from a
non-interactive shell. That is the same shape as `sign-release.sh` prompting for
the minisign passphrase, and it is the point: publishing an index is a
deliberate act, not something a pipeline does on your behalf.

What a user then runs:

```sh
curl -fsSL https://aria.fm/apt/key.asc | sudo gpg --dearmor -o /etc/apt/keyrings/aria-fm.gpg
echo "deb [signed-by=/etc/apt/keyrings/aria-fm.gpg] https://aria.fm/apt stable main" \
  | sudo tee /etc/apt/sources.list.d/aria-fm.list
sudo apt update && sudo apt install aria-fm
```

Until that exists, a deb is still a one-liner, just without updates —
which is why the manifest marks it `applyable=false`: the in-app updater will
not fight dpkg, so apt is the only update channel there will be.

```sh
sudo apt install ./aria-fm-amd64.deb   # from /-/releases/permalink/latest/downloads/
```

### Four things the deb target needs that nothing else does

All four were found by actually building one, not by reading docs:

- **`homepage`, `author` (with an email) and `license` in
  `electron/package.json`.** electron-builder *refuses to build a deb* without a
  project homepage and an author email — it needs the latter for Debian's
  `Maintainer:` field. They are inert metadata for every other target and hard
  requirements for this one, so deleting them breaks the release pipeline and
  nothing else.
- **`deb.packageName`.** Without it the package is called `aria-shell`, after
  `name` in package.json, so users would `apt install aria-shell` — matching
  neither the filename nor the COPR package (`aria-fm`) nor the AUR one
  (`aria-fm-bin`).
- **`deb.recommends: []`.** electron-builder adds `libappindicator3-1` as a
  *Recommends* even when `depends` is fully overridden, and that package is gone
  from trixie and noble. apt installs Recommends by default.
- **`linux.category` and `linux.description`, not `desktop.entry`.** The entry
  map is spread into the desktop file first and then `Categories` and `Comment`
  are overwritten from those two options, so an entry override of either is
  silently discarded. Other keys — `Keywords`, say — do work through `entry`.
  One consequence: `Comment` in the menu and the extended `Description:` in
  `apt show` come from the same string and cannot differ.

### Building a deb for an already-published release

Useful for backfilling a release that predates the deb target. The trick is
`--prepackaged`, which makes electron-builder package a directory it did not
build — so the deb carries the **published** bytes rather than a local rebuild,
which matters because `docs/RELEASING.md` is explicit that release builds are
not byte-reproducible.

```sh
V=0.8.0; A=x86_64        # or aarch64, with --arm64 below
curl -sLO "https://gitlab.com/cmdly/aria.fm/-/releases/v$V/downloads/aria-fm-v$V-linux-$A.tar.gz"
curl -sLO "https://gitlab.com/cmdly/aria.fm/-/releases/v$V/downloads/aria-fm-v$V-linux-$A.tar.gz.minisig"
minisign -Vm "aria-fm-v$V-linux-$A.tar.gz" -p aria-fm-release.pub   # verify BEFORE trusting it
tar xzf "aria-fm-v$V-linux-$A.tar.gz"
# package-electron.sh stages these three into the tarball; electron-builder's
# own linux-unpacked has none of them, so strip them or they land in /opt.
rm -f "aria-fm-v$V-linux-$A"/{aria.desktop,aria.png,LICENSE}
(cd electron && npx electron-builder --linux deb --x64 \
   --prepackaged "../aria-fm-v$V-linux-$A" --config.extraMetadata.version="$V")
```

Verify the result carries the published bytes rather than assuming it:

```sh
ar x dist/electron/aria-fm_$V_amd64.deb && tar xf data.tar.xz
sha256sum opt/aria.fm/{aria-shell,resources/app.asar,resources/aria-server}
# compare against the same three inside the unpacked tarball
```

electron-builder adds exactly three files the tarball does not have —
`resources/apparmor-profile`, `resources/app-update.yml` and
`resources/package-type` — and removes nothing. That diff is the expected one;
anything else means the prepackaged directory was not normalised properly.

### Known divergence: the command is `aria-shell`, not `aria`

The RPM, the AUR package and the flatpak all put `aria` on `PATH`. The deb puts
`aria-shell`, because electron-builder derives both the binary name and the
`/usr/bin` link from `name` in `electron/package.json`, and that is
`aria-shell`. It also generates its own `aria-shell.desktop` rather than
shipping the tarball's `aria.desktop`, so the package is at least
self-consistent.

Setting `linux.executableName` would fix it and break more than it fixes: the
same value renames the binary inside the `dir` target, which is what the release
tarball is built from, so the RPM spec, the AUR PKGBUILD and the flatpak
manifest would all be left pointing at an `aria-shell` that no longer exists.
Unifying the name is worth doing as its own change, with the producer/consumer
sequencing that implies. Tracked separately.

Consequence to remember for when the metainfo reaches the deb (see the RPM/AUR
section above): its `<launchable>` would have to name `aria-shell.desktop`, not
`aria.desktop`.

## Homebrew (macOS)

`homebrew/aria-fm.rb` is the odd one out: it repacks nothing. The dmgs are
Developer ID signed, notarized and stapled, so Homebrew only moves the bundle
into place — none of the tarball-repacking machinery the other three packages
need applies.

Every literal in the cask was read out of the artifact rather than assumed. From
the v0.8.0 arm64 dmg's `Info.plist`: the bundle is `aria.fm.app`,
`CFBundleIdentifier` is `fm.aria.desktop`, and `LSMinimumSystemVersion` is 12.0,
which is where `depends_on macos: ">= :monterey"` comes from. The zap paths come
from `internal/cache`, `internal/settings` and `electron/main.js` rather than
from the usual guesses.

**Two routes, and they are not equivalent.**

- *Own tap* — a `cmdly/homebrew-aria` repo. Works immediately, no gatekeeping,
  but users must `brew tap` first and the install line is longer.
- *homebrew-cask proper* — `brew install --cask aria-fm` with no tap. This is
  the one worth having, but homebrew-cask applies notability requirements to new
  casks, and most of that policy is written around GitHub. Check the current
  threshold, and how they treat a GitLab-hosted project, before spending the
  effort.

Nothing is published yet either way, so the cask is version-pinned and dormant.

### Bumping it per release

Two sha256s and a version. There is deliberately no `bump-cask.sh` yet —
automating a package that is not published anywhere would be automating
nothing. Write one when it goes live, alongside `bump-aur.sh`.

```sh
V=0.8.1
for a in arm64 universal; do
  printf '%-10s ' "$a"
  curl -sL "https://gitlab.com/cmdly/aria.fm/-/releases/v$V/downloads/aria-fm-v$V-mac-$a.dmg" \
    | sha256sum | cut -d' ' -f1
done
```

Hash the **published** artifacts, never a local build — the same rule as the AUR
sums, and for the same reason. Worth confirming authenticity while you are
there, since the signatures exist and cost one extra download:

```sh
curl -sLO "https://gitlab.com/cmdly/aria.fm/-/releases/v$V/downloads/aria-fm-v$V-mac-arm64.dmg"
curl -sLO "https://gitlab.com/cmdly/aria.fm/-/releases/v$V/downloads/aria-fm-v$V-mac-arm64.dmg.minisig"
minisign -Vm "aria-fm-v$V-mac-arm64.dmg" -p aria-fm-release.pub
```

Two things that will bite whoever edits this file:

- The URL must stay **versioned**, not `/-/releases/permalink/latest/`. A cask
  pins a sha256, so the URL has to keep serving the exact bytes that hash; the
  permalink is right for the site's download button and wrong here.
- `verified:` is not decoration. The download host is `gitlab.com` and the
  homepage is `aria.fm`, and Homebrew requires the assertion when they differ.

## Identifiers

There are four, they are not the same, and that is correct. Aligning them was
considered and rejected; this section is the reason, so it is not reopened by
accident.

| Identifier | Value | Set by | Scope |
| --- | --- | --- | --- |
| Flatpak app ID | `fm.aria.Client` | `flatpak/fm.aria.Client.yml` | Flathub, and the AppStream component `<id>` everywhere |
| electron-builder `appId` | `fm.aria.desktop` | `electron/package.json` | macOS `CFBundleIdentifier`, Windows NSIS uninstall key |
| Desktop file | `aria.desktop` | `scripts/package-electron.sh` | RPM and AUR; the flatpak installs `fm.aria.Client.desktop` instead |
| MPRIS bus name | `org.mpris.MediaPlayer2.aria` | `internal/mpris` | the session bus |

**Why the first two are not merged.** `mac.bundleId` is unset, so
electron-builder uses `appId` as the macOS `CFBundleIdentifier`. Changing it
would not break the update chain — `internal/updater/apply_darwin.go` pins the
Developer ID requirement to the *team* identifier (`subject.OU`), not to the
bundle — but `CFBundleIdentifier` is how macOS decides two builds are the same
application. A new one means new preferences, new keychain ACLs and a fresh
LaunchServices registration, and on Windows a new NSIS uninstall key means the
next installer adds a second entry rather than upgrading the first. That is a
one-time discontinuity for every existing macOS and Windows install, in exchange
for tidiness.

Changing the *flatpak* ID instead is free today, since nothing is published —
but `fm.aria.Client` is the idiomatic one of the pair, and an ID ending in
`.desktop` reads as a desktop-file suffix and is discouraged on Flathub. (That
last point is Flathub policy, not an AppStream rule: `appstreamcli` validates
`fm.aria.desktop` as a component ID without complaint. Confirm against Flathub's
current guidance before relying on it.)

Nothing requires the two to match. A flatpak app ID, a macOS bundle identifier
and a Windows install key are separate namespaces that happen to share a
reverse-DNS shape. The cost of divergence is somebody being confused by it once,
which this table fixes.

**The AppStream `<id>` is the exception that must not diverge.** It is
`fm.aria.Client` in every package, including the RPM and AUR ones that install
`aria.desktop`. It names the application, not the package, so AppStream merges
the entries and someone with Flathub and the COPR both enabled sees one app from
two sources. The desktop file each package actually installs is declared through
`<launchable>` instead.

## Shared invariants

These hold for all three and are the things most likely to be got wrong:

- **`alsa-lib` is a runtime dependency only.** No `BuildRequires`, no
  `pkg-config`, no headers. It is reached two ways: `aria-shell` carries a hard
  `NEEDED` on `libasound.so.2`, and the cgo-free Go sidecar `dlopen`s the same
  soname through purego (`internal/audio/backend_alsa_linux.go`, opening PCM
  `"default"`).

  The AUR PKGBUILD used to describe this as a dependency "even though nothing
  links it at build time", which was wrong — Chromium links it directly, as
  `objdump -p aria-shell | grep NEEDED` shows. The comment now names both
  routes; the dependency itself never changed.

- **openssl/libssl is not a dependency.** librespot-ffi is rustls, not
  native-tls. The cdylib's only `NEEDED` entries are `libgcc_s.so.1`,
  `libm.so.6`, `libc.so.6` and the loader. Trust roots come from the system
  store. Re-confirm with `objdump -p <cdylib> | grep NEEDED` after any TLS
  change rather than trusting this paragraph.

- **Electron bundles its own Chromium.** No gtk4, no webkitgtk, no libsoup3.
  The GTK dependency is gtk3.

- **Do not strip.** Stripping the Electron binaries produces a broken app. AUR
  uses `options=('!strip')`; the spec uses `%global __os_install_post %{nil}`
  plus `%global debug_package %{nil}`; the flatpak manifest sets
  `build-options: { strip: false, no-debuginfo: true }`.

To re-derive the dependency list after an Electron bump, run over an unpacked
tarball:

```sh
find . -type f -exec sh -c 'file -b "$1" | grep -q ELF && objdump -p "$1" \
  | awk "/NEEDED/{print \$2}"' _ {} \; | sort -u
```

## RPM specifics

The spec suppresses rpm's ELF scanner over `/opt/aria.fm` in **both**
directions, and the dependency list is hand-maintained as a result:

- Auto-**provides** would advertise the bundled `libEGL.so`, `libGLESv2.so`,
  `libffmpeg.so`, `libvulkan.so.1` and `libvk_swiftshader.so` as though they
  were the system libraries of those names.
- Auto-**requires** would then generate a dependency on `libffmpeg.so`, which
  `aria-shell` resolves out of its own directory and which nothing declares —
  making the package uninstallable.

Build and inspect (both arch tarballs must be in `~/rpmbuild/SOURCES` — see
below for why):

```sh
rpmbuild -bb packaging/rpm/aria-fm.spec
rpm -qp --requires  <built.rpm>   # expect the hand-written list, no libffmpeg.so
rpm -qp --provides  <built.rpm>   # expect no bundled .so names
rpm -qp --dump      <built.rpm> | grep chrome-sandbox   # expect mode 0104755
```

### Why both tarballs are Sources

`Source0` is the x86_64 tarball and `Source1` the aarch64 one, listed
unconditionally, with `%prep` unpacking whichever matches `%{_arch}`. The
obvious alternative — one `Source0` templated on `%{_arch}` — is what this spec
used to have, and it cannot work under COPR.

**COPR builds the SRPM once and reuses it for every enabled chroot.** An
arch-templated `Source0` gets resolved on whichever builder makes the SRPM, so
that SRPM carries only one arch's tarball, and the other chroot's `%prep` fails
looking for a directory that was never packed. Listing both keeps a single SRPM
valid everywhere, preserves rpm's sha256 verification of each source, and avoids
needing network permission inside the build chroot.

The cost is a ~262MB SRPM that every chroot downloads whole. That is deliberate.

### COPR

The COPR package is an **SCM source**: COPR clones the repo, rpkg builds the
SRPM from `rpm/aria-fm.spec` (spectool-fetching Source0/Source1 by
`%{version}`), and that one SRPM builds in every enabled chroot — the same
dual-arch SRPM described above. `.copr/Makefile` is a manual equivalent for
`make -f .copr/Makefile srpm outdir=<dir>`; COPR itself is driven by
`scripts/publish-copr.sh`, not the Makefile.

`scripts/publish-copr.sh <version>` is the one-shot release flow:

1. verifies both arch tarballs are published for `<version>`,
2. bumps `rpm/aria-fm.spec` + `fm.aria.Client.metainfo.xml` to `<version>`,
   opens an MR, and merges it (skipped when already bumped),
3. creates the **`cmdly/aria-fm`** project if missing — chroots
   `fedora-43/44/rawhide` × `x86_64`/`aarch64` —
4. configures the `aria-fm` SCM source, and
5. triggers a build of the default branch and waits for it.

Wire a GitLab webhook to the COPR package so a release tag triggers a rebuild —
that needs no CI secrets, since COPR pulls rather than being pushed to. The
script only turns on the package's `--webhook-rebuild` flag; registering the
webhook URL itself is a one-time manual step on the project settings page.

Consumers:

```sh
dnf copr enable cmdly/aria-fm
dnf install aria-fm
```

Note the spec's `Version` must already point at a **published** release when
COPR builds, because `spectool` fetches the release tarballs by version — the
script enforces this (step 1) before bumping or building.

## Flatpak specifics

The flatpak differs from AUR/RPM in exactly one structural way: **the sandbox**.
AUR and RPM ship `chrome-sandbox` setuid root. A flatpak cannot — setuid bits do
not survive deployment, and the app is already sandboxed. The supported answer
is **zypak**, from `org.electronjs.Electron2.BaseApp`, which redirects
Chromium's sandbox calls onto the flatpak sandbox. The launcher is therefore
`exec zypak-wrapper /app/aria.fm/aria-shell "$@"`, and `chrome-sandbox` is
deleted from the deployed tree. Using `--no-sandbox` instead would work but
would trade away Chromium's renderer isolation.

Three permissions are load-bearing and non-obvious:

- **`--talk-name=org.freedesktop.secrets` is required for the app to start at
  all.** The OAuth token is persisted through `github.com/zalando/go-keyring`
  (`internal/auth/store.go`), which on Linux is the Secret Service D-Bus API.
  `store.load()` maps only `keyring.ErrNotFound` to `ErrNotSignedIn` and
  propagates everything else, so an unreachable secret service fails `auth.New`
  and takes sidecar startup down with it:

  ```
  aria-server: auth.New: auth: load persisted token: org.freedesktop.DBus.Error.ServiceUnknown
  ```

  The sidecar then never binds `:34115`, so the window never loads and MPRIS
  never appears — it presents as a broken build, not a missing permission. This
  was observed in a sandboxed run before the permission was added.

  Worth noting the same brittleness exists outside flatpak: any Linux session
  without a running gnome-keyring/kwallet takes the same fatal path. Treating a
  missing secret service as "not signed in" would be more robust, but that is an
  app change, not a packaging one.

- **`--share=network` is required for sign-in, not just for streaming.** The
  sidecar binds an OAuth callback listener on `127.0.0.1:8888`
  (`internal/auth/defaults.go`) and opens the user's browser via `xdg-open`,
  which the portal routes to a browser on the *host*. `--share=network` puts the
  sandbox in the host network namespace so both ends see the same loopback.
  Without it, sign-in fails at the callback — after credentials are entered.

- **`--socket=pulseaudio` works despite the app speaking ALSA**, because the
  freedesktop runtime ships `libasound_module_conf_pulse.so` and
  `libasound_module_pcm_pulse.so`, so ALSA's `"default"` PCM resolves through
  the pulse plugin. Verified present in `org.freedesktop.Platform//25.08`. If a
  future runtime drops alsa-plugins, audio fails at `snd_pcm_open` and this is
  the first thing to check.

MPRIS needs `--own-name` for both `org.mpris.MediaPlayer2.aria` and
`org.mpris.MediaPlayer2.aria.*` — `internal/mpris` falls back to an
`.instance<pid>` suffix when the primary name is taken. This is also what makes
hardware media keys work; nothing in the app registers a global shortcut.

The `~/.cache/aria/lib` concern is a non-issue under flatpak: `os.UserCacheDir()`
honors `XDG_CACHE_HOME`, which flatpak redirects to
`~/.var/app/fm.aria.Client/cache`, and flatpak does not mount that `noexec`.
Confirmed in a sandboxed run — the cdylib lands at
`~/.var/app/fm.aria.Client/cache/aria/lib/librespot_ffi-<hash>.so` and `dlopen`
succeeds (the sidecar logs `librespot event: connect:initialized`, which only
happens after a successful FFI call).

Chromium logs `Failed to connect to socket /run/dbus/system_bus_socket` a few
times at startup. That is expected — the app is not granted system bus access
and does not need it. It is noise, not a fault.

### Verified

A flatpak built from this manifest was installed and run on Fedora Asahi
(aarch64). Confirmed working: zypak sandbox startup, sidecar bind on
`127.0.0.1:34115`, cdylib extraction and `dlopen`, and MPRIS registration on
the session bus via `xdg-dbus-proxy`.

**Not** verified: actual audio output, sign-in, and playback — those need a
Spotify Premium login. The ALSA→PulseAudio route is verified only to the extent
that the runtime ships the plugins and the sidecar starts.

### Before submitting to Flathub

All three of the original prerequisites are now met; this list is kept as the
pre-flight check rather than as a list of blockers (aria.fm-u96r.1).

- **Screenshots are required, and are now shipped.** `fm.aria.Client.metainfo.xml`
  carries three `<screenshot>` entries served over GitLab's raw endpoint; all
  three return `200 image/png` anonymously. See "Screenshots" above.
- The app ID `fm.aria.Client` requires control of `aria.fm` to be demonstrable.
  The metainfo `homepage` is `https://aria.fm`, which is the reverse-DNS of the
  ID and returns 200 — that is the pairing a reviewer checks (aria.fm-u96r.3).
- The app ID divergence is deliberate and settled — see "Identifiers" below.
- **The manifest's tarball URLs must match the newest `<release>` in the
  metainfo.** They drifted once already: the manifest sat on v0.6.5 while the
  metainfo advertised 0.8.0 (aria.fm-u96r.14). Bumping a release means bumping
  both, and re-hashing the published tarballs rather than copying the sha256
  the GitLab API reports for them.

## aarch64 release artifacts

**Both arches ship as of v0.6.5.** `.gitlab-ci.yml`'s `build:linux-arm64`
cross-builds on the existing x86 runner (no arm64 runner needed — the sidecar is
cgo-free, so `GOOS`/`GOARCH` suffice and electron-builder fetches the arm64
Electron), uploads `aria-fm-v<ver>-linux-aarch64.tar.gz` and
`aria.fm-<ver>-arm64.AppImage`, and is a blocking `needs` of `release` with
matching `--assets-link` entries.

Verified on Fedora Asahi against the *published* v0.6.5 tarball rather than a
local build: the sidecar binds `127.0.0.1:34115`, the embedded cdylib extracts
and `dlopen`s (`librespot event: connect:initialized`, which only appears after
a successful FFI call), `org.mpris.MediaPlayer2.aria` registers on the session
bus, and a real Spotify account authenticates and negotiates a playback format.

Getting here took two independent fixes. The second is the one worth
remembering.

**1. No aarch64 cdylib existed.** The pinned librespot-ffi release (`v0.1.3`)
predated that crate's linux-aarch64 build lane, so
`scripts/fetch-librespot-ffi.sh linux aarch64` failed at fetch. Resolved by
pinning `v0.1.5`, the first librespot-ffi release publishing
`liblibrespot_ffi-linux-aarch64.so`.

**2. The staging gate could not identify a foreign-arch ELF.** With a correct
cdylib published, the first v0.6.5 pipeline *still* failed — and the artifact
was not at fault:

```
error: internal/librespot/embedded/librespot_ffi.so is 'elf64-little' but was
       requested as aarch64 — wrong-arch cdylib, refusing to stage
```

The gate identified the architecture from `objdump -f`, and GNU BFD can only
*name* the architectures it was compiled with — so on the x86 runner a perfectly
good aarch64 cdylib read as the generic `elf64-little` and was refused. Fixed in
`0c42406`, which reads `e_machine` straight out of the ELF header with `od`:
host-independent, and needs no cross binutils.

The rule that falls out of it: **never ask a host-dependent tool what a file
is.** The same gate still *skips* its ISA (SVE/AVX-512) disassembly when no
cross-objdump is present — honest, because it genuinely cannot see — but the
arch assertion must not be skipped along with it. It therefore runs before the
disassembler is chosen at all; while it sat after, a wrong-arch cdylib staged on
a foreign host sailed straight through and would only have failed at `dlopen` on
the user's machine.

### Pinning hashes

The AUR PKGBUILD and the flatpak manifest both pin sha256s computed from the
**published** tarballs, never from a local build — the release build is not
byte-reproducible against one. `scripts/bump-aur.sh <ver>` fetches both arches,
rewrites both `sha256sums_<arch>` fields and regenerates `.SRCINFO`; it aborts
with the PKGBUILD untouched if either tarball is missing.

Note that the package registry accepts duplicate uploads under one name and
serves the newest. Re-running a release pipeline on the same tag therefore
*changes* the published bytes, and any hash pinned beforehand goes stale.
Compute hashes after the pipeline you intend to ship, not while it is running.
