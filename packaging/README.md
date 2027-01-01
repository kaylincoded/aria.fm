# Packaging

aria.fm is one Go executable: `cmd/aria.fm`, a native UI drawn with MyGo,
with the librespot cdylib `go:embed`ed into it on linux and darwin. Every
package here repackages a **published** release artifact rather than building
from source:

| Path / channel                | Target                     | Artifact consumed                          |
| ----------------------------- | -------------------------- | ------------------------------------------ |
| `aur/PKGBUILD`                | Arch (AUR, `aria-fm-bin`)  | `aria-fm-v<ver>-linux-<arch>.tar.gz`       |
| `aur-beta/PKGBUILD`           | Arch (AUR, `aria-fm-beta-bin`) | `aria-fm-v<ver>-rcN-linux-<arch>.tar.gz` |
| `rpm/aria-fm.spec`            | Fedora / COPR              | `aria-fm-v<ver>-linux-<arch>.tar.gz`       |
| `flatpak/fm.aria.Client.yml`  | Flatpak / Flathub          | `aria-fm-v<ver>-linux-<arch>.tar.gz`       |
| apt (`https://aria.fm/apt`)   | Debian / Ubuntu            | `aria-fm_<ver>_<amd64\|arm64>.deb`         |
| `homebrew/aria-fm.rb`         | macOS (Homebrew cask)      | `aria-fm-v<ver>-mac-<arm64\|universal>.dmg` |

All of those artifacts come out of `scripts/package-native.sh`, which runs
`mygo build` (configured by `mygo.json` at the repo root) and renames the
output to the asset names the Electron releases used, so installs in the field
and the site keep finding them. Fedora proper would reject an embedded
library, so the RPM targets COPR and self-hosted repos — the same audience as
the AUR package.

**The version and hash fields of all four manifests here still name 0.8.1**,
the last Electron release, until the first native release is bumped. The
0.8.1 tarball contains none of the files the manifests now install, so none of
them builds from the tree until then (`docs/RELEASING.md`, "The first native
release").

## The Linux tarball

`aria-fm-<tag>-linux-<x86_64|aarch64>.tar.gz` unpacks to one directory named
after the archive:

```
aria-fm-<tag>-linux-<arch>/
  aria-fm                        the executable (cdylib embedded)
  aria-fm.desktop                mygo's desktop entry: Exec=aria-fm, Icon=aria-fm
  aria-fm.png                    the 512x512 icon
  fm.aria.Client.metainfo.xml    AppStream metadata (below)
  LICENSE
  THIRD-PARTY-NOTICES.txt        the licenses of what the executable links and embeds
```

The AUR and RPM packages install it the same way:

| From the tarball | Installed as |
| --- | --- |
| `aria-fm` | `/usr/bin/aria-fm`, plus `/usr/bin/aria` → `aria-fm` |
| `aria-fm.desktop` | `/usr/share/applications/aria-fm.desktop` |
| `aria-fm.png` | `/usr/share/icons/hicolor/512x512/apps/aria-fm.png` |
| `fm.aria.Client.metainfo.xml` | `/usr/share/metainfo/fm.aria.Client.metainfo.xml` |
| `LICENSE`, `THIRD-PARTY-NOTICES.txt` | the package's license directory |

`/usr/bin/aria` is the command the Electron packages installed, kept as a
symlink so scripts and muscle memory that ran `aria` still work. The flatpak
installs the executable as `/app/bin/aria-fm` and uses its own desktop entry
(see "Flatpak specifics").

Every package also writes `/usr/share/aria-fm/install-source`, one line
naming the manager and the package (`aur aria-fm-bin`, `copr aria-fm`).
Preferences reads it to show a package-managed install the command that moves
it to the beta package and back, in place of the Stable / Beta control a
self-updating install gets (aria.fm-pekr.8). The deb needs no marker: dpkg's
own `/var/lib/dpkg/info/aria-fm.list` identifies it.

## The AUR beta package

`aur-beta/PKGBUILD` is `aria-fm-bin` for release candidates (aria.fm-pekr.9).
`_tag` is the tag as cut (`v0.9.0-rc1`); `pkgver` is the same version as
pacman spells it, `0.9.0rc1`, which `vercmp` sorts below `0.9.0`, so a final
release reaches beta users as an upgrade. The two packages provide and conflict
with each other (through the virtual `aria.fm`), so one install is the whole
switch, in either direction: `yay -S aria-fm-beta-bin` asks to remove
`aria-fm-bin`, and `yay -S aria-fm-bin` asks the reverse.

`scripts/bump-aur.sh` and `scripts/publish-aur.sh` take the tag and choose the
package from it: a tag with a pre-release suffix goes to `aur-beta`, any other
to `aur`. Its hashes are zeros until the first candidate is published, so it
does not build before then, by design.

## AppStream metadata

There is one metainfo file and it lives at `flatpak/fm.aria.Client.metainfo.xml`.
The flatpak installs it directly; `scripts/package-native.sh` stages a copy
into the tarball, which the AUR and RPM packages install. The deb does not
carry it.

Exactly one line legitimately differs between the two copies. The flatpak
installs `fm.aria.Client.desktop`; the AUR and RPM packages install
`aria-fm.desktop`. So the packaging script rewrites the `<launchable>` on its
way into the tarball, and *checks the rewrite landed*: a `sed` matching nothing
is not an error under `set -e`, and the breakage it would cause is silent and
remote — a metainfo naming a desktop file the package never installs, which
software centers answer by offering no launch button at all.

The component `<id>` is deliberately `fm.aria.Client` in all of them. It
identifies the app, not the package, so AppStream merges them: someone with
Flathub and the COPR both enabled sees one application offered from two sources
rather than two applications. Do not give the RPM an id of its own.

Without this metadata a package appears in KDE Discover and GNOME Software as a
bare package hit in search rather than as an application with icon, summary and
description. It does not make the COPR *discoverable* — nothing short of Flathub
does that — it makes it present properly for someone who has enabled it.

**A package may only require a file the tarball it is built from actually
contains.** That is why the metainfo reached the tarball one release before the
AUR and RPM packages were taught to install it, and it is the rule for anything
added to the tarball later: land the producer, ship a release, then teach the
consumers to expect it. It is the same rule as the hash pinning below —
packaging follows what has actually been published, never what is about to be.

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
validates it without complaint. But the software center reading this file is
whatever the user's distro shipped, and older AppStream does not. PNG costs
about a megabyte across the three and is understood by every version that has
ever existed. Do not "optimize" these to WebP.

**They show the web UI, not the native app.** They come from the *site* repo
(`cmdly/aria.fm-site`), whose `tools/capture-mkt.ts` serves the web frontend
against the fixture data in `tools/mock-marketing.ts` and shoots it at
1360x850 with deviceScaleFactor 2 — a stand-in library, since a real one is
somebody's personal Spotify account. The native UI is a port of that frontend
(`internal/window/PARITY.md` lists where it deliberately differs), so the shots are
close but not exact. Replacing them with captures of the native app is open
work; until then, this is how the current ones were made:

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

Known wart: the sidebar in these shots reads v0.6.7, the version they were
captured at.

## Debian / Ubuntu

The `.deb` is **not** a repack of the tarball: `mygo build` writes it from
`mygo.json`, in the same `package-native.sh … linux` run that makes the
tarball and the AppImage. The script copies it out under the Debian-shaped
name `aria-fm_<ver>_<amd64|arm64>.deb` and then finishes it with
`cmd/finish-deb`, because mygo has no setting for four things the package
needs (aria.fm-i24e.25, aria.fm-i24e.33):

- **`packaging/deb/postinst`**, the package's one maintainer script. The
  0.8.x packages (the Electron app) registered `/usr/bin/aria-shell` as an
  alternative for `/opt/aria.fm/aria-shell`, and their `postrm` hands
  `update-alternatives --remove` the link instead of that path, so an upgrade
  left the link dangling with its record in `/var/lib/dpkg/alternatives`. The
  postinst removes exactly that once the old program is gone: through
  `update-alternatives` where the record exists, and the bare links where it
  doesn't. It goes by what is on disk, not by the version upgraded from, and
  leaves an `aria-shell` that is a file or points anywhere else.
- **The desktop entry's keys.** mygo writes the deb's entry separately from
  the one in its build directory, so the `Keywords` and `StartupWMClass` that
  `package-native.sh` appends for the tarball never reached it. `finish-deb
  -keys-from` gives the deb's entry every key the tarball's has and it lacks;
  its `Exec` stays its own path.
- **Two control fields.** mygo writes `Section: utils` for every app and no
  `Homepage`. `finish-deb -field` sets `Section: sound`, where the 0.8.x
  packages were and where a music player is looked for, and `Homepage:
  https://aria.fm`, the one the metainfo gives.
- **The copyright file**, `/usr/share/doc/aria-fm/copyright`, which Debian
  policy asks of every package and mygo does not write. `finish-deb -license
  LICENSE -notices THIRD-PARTY-NOTICES.txt` makes it at package time, in
  Debian's machine-readable format (copyright-format 1.0): one `Files: *`
  paragraph with LICENSE's holder and its text under the short name `Expat`,
  and the whole of the notices as that paragraph's `Comment`. It is made, not
  tracked, so it cannot fall behind either file; a LICENSE that is not the
  MIT text under its usual title is refused rather than labeled.

`finish-deb` rewrites the two archives inside the package and nothing else,
and keeps `md5sums` and `Installed-Size` true for what it changed and added.
What `lintian` still has to say about the control file is mygo's and left:
`Maintainer: Cmdly` carries no address (there is none for Cmdly to give), and
the extended description is mygo's one line.
Its tests build a package in mygo's shape; `internal/repocheck/deb_test.go` runs the postinst on a temp
root (dpkg's `DPKG_ROOT`) with a stand-in `update-alternatives`.

What it installs:

- `/opt/aria-fm/aria-fm`, with `/usr/bin/aria-fm` linking to it (from
  `linux.command` in `mygo.json`);
- `/usr/share/applications/aria-fm.desktop` (`Exec=/opt/aria-fm/aria-fm`) and
  the icon under `/usr/share/icons/hicolor/`;
- `/opt/aria-fm/LICENSE` and `/opt/aria-fm/THIRD-PARTY-NOTICES.txt`, which
  `package-native.sh` stages into `resources/` for mygo to ship beside the
  executable;
- `/usr/share/doc/aria-fm/copyright`, from `finish-deb` (above).

No `/usr/bin/aria` symlink and no metainfo. The package name is `aria-fm`,
the same as the Electron deb's, so `apt upgrade` replaces the Electron
install in place; the Electron deb's command was `aria-shell`, which goes
away with it.

**Dependencies.** mygo always writes `libgtk-3-0 | libgtk-3-0t64`;
`linux.depends` in `mygo.json` adds `libasound2t64 | libasound2`. Both are
written as alternatives because each was renamed in Debian's 64-bit-time
transition, so one package installs on bookworm and on trixie/noble alike
rather than one of them silently failing. Both libraries are `dlopen`ed, not
linked — see "Shared invariants".

### The apt repository

`scripts/publish-apt.sh` builds the static repo served at `https://aria.fm/apt`.
It runs **locally after a release is signed**, like `bump-aur.sh` and
`publish-copr.sh` and for the same reason — the signing key never reaches a
runner.

Why not a Launchpad PPA, which would be one command less for the user:
Launchpad builds from source in an **offline** builder, and this app's build
fetches the librespot-ffi cdylib and its Go modules from the network — the
same reason nothing here is a from-source package. Working around it means a
source package wrapping prebuilt binaries per arch per Ubuntu series, plus a
second signing key registered with Launchpad. And a PPA only reaches Ubuntu;
`add-apt-repository ppa:` does not work on Debian.

**The repo holds metadata only.** A conventional apt repo keeps the packages
under `pool/` beside the indexes, but the site's pages job pins
`artifacts: expire_in: never` so the legal pages cannot go dark — so a pool
would grow by two debs every release, forever. Instead the site carries one
rule in `_redirects`:

```
/apt/pool/main/a/aria-fm/*  https://gitlab.com/cmdly/aria.fm/-/releases/permalink/latest/downloads/:splat  302
```

apt follows redirects, so it cannot tell. The rule needs no per-release edit:
`permalink/latest/downloads/` resolves the *versioned* filename as well as the
aliases, and the script always writes a `Packages` naming the current version.

Publishing a release into it:

```sh
scripts/publish-apt.sh 0.9.0 --gpg-key <repo-signing-key-id>
# then copy dist/apt/dists, dist/apt/key.asc and dist/apt/aria-fm.sources
# into cmdly/aria.fm-site under apt/, commit, and let Pages deploy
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

Note that directory is **not** `~/.config/aria.fm`. That one is the app's own
config directory on Linux — `settings.json`, `ui.json`, the logs — and both
keys used to sit inside it, in a tree the app itself writes to and that
clearing app data or reinstalling could take with them.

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

A deb also installs on its own, just without updates — which is why the
manifest marks it `applyable=false`: the in-app updater will not fight dpkg, so
apt is the only update channel a deb install has.

```sh
sudo apt install ./aria-fm-amd64.deb   # from /-/releases/permalink/latest/downloads/
```

## Homebrew (macOS)

`homebrew/aria-fm.rb` repacks nothing. The dmgs are Developer ID signed,
notarized and stapled on the MacBook (`docs/RELEASING.md`, step 8), so Homebrew
only moves the bundle into place. Apple Silicon takes the arm64 dmg; Intel
takes the universal one, because there is no x86_64-only build.

The literals in the cask come from the artifact and the config that makes it:
the bundle is `aria.fm.app` (mygo names it after `name` in `mygo.json`),
`CFBundleIdentifier` is `fm.aria.desktop` (`identifier`), and
`LSMinimumSystemVersion` is 13.0 (`macos.minimumSystemVersion`), which is
where `depends_on macos: ">= :ventura"` comes from. The zap paths come from
`internal/settings`, `internal/cache` and MyGo's logs and preferences paths
rather than from the usual guesses; the cask comments each one. Re-read them
from the first native dmg's `Info.plist` when bumping to it.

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
V=0.9.0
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

## Third-party notices, and the Rust crates

`THIRD-PARTY-NOTICES.txt` at the repository's root is generated
(`go test . -run TestNoticesAreCurrent -update`) from the Go module graph of
the five shipped targets and from the license texts in `packaging/licenses/`
and `internal/window/fonts/`. It is embedded in the executable and shipped as a
file in every package.

**The Rust crates.** The librespot-ffi library the app loads is built from
287 Rust crates at v0.1.9 (373 packages in its `Cargo.lock`, the rest being
build scripts' and tests' dependencies and other platforms'), each under its
own license. This repository fetches the finished library
(`scripts/fetch-librespot-ffi.sh`) and never sees a crate, so their notices
are a tracked file, `librespot-ffi-crates.txt` in `packaging/licenses/`,
which the notices carry whole under "Rust crates in librespot-ffi"
(aria.fm-i24e.25). Its first line names the librespot-ffi version it was
made for, and `TestCrateNoticesAreThePinnedVersions` fails when that is not
the version `librespot-ffi.version` pins: a bump has to bring a new list.

It gets there one of two ways:

- **Made here**, which is how v0.1.9's was: `scripts/gen-crate-notices.sh`
  clones librespot-ffi at the pinned tag and runs
  [cargo-about](https://github.com/EmbarkStudios/cargo-about) 0.9.3 on it
  with `scripts/crate-notices/about.toml` and `about.hbs`. `--locked` keeps
  it to the crates `Cargo.lock` names; `--fail` stops on a crate whose
  license is unknown or not in the configuration's `accepted` list, instead
  of leaving it out. It covers the five targets a library is published for
  and leaves out build and dev dependencies. It needs the network and a Rust
  toolchain (`cargo install --locked --features cli cargo-about@0.9.3`), and
  builds nothing: only text comes out.
- **Published by librespot-ffi**, once its tag pipeline does it: a sixth
  file in the same generic package and version as the libraries,
  `librespot-ffi-THIRD-PARTY-NOTICES.txt`, made the same way.
  `scripts/pin-librespot-ffi.sh` then pins its sha256 in
  `librespot-ffi.sha256` with the libraries' and writes it over the tracked
  copy: the published one is the one to ship. For a version that publishes
  none the pin script keeps a copy made here for that version and removes
  one left from another.

**What the accepted list says about the app.** Almost everything is MIT,
Apache-2.0, ISC, BSD or Unicode-3.0. Two entries are worth knowing:

- **MPL-2.0**: the eight `symphonia` crates (the audio decoders) are
  MPL-2.0 only, and `priority-queue` (`LGPL-3.0-or-later OR MPL-2.0`) is
  taken under MPL-2.0. It is a file-level copyleft: the app may ship them
  under its own terms as long as their source stays available under the
  MPL, and it does, since they are linked unmodified from crates.io and the
  notices name each with its version. A patch to one of those crates would
  have to be published.
- **CDLA-Permissive-2.0**: `webpki-roots`, Mozilla's root certificates as
  data.

`webpki` 0.22.4 has no license field and a license file a text matcher
misreads; `about.toml` clarifies it as ISC against that file's checksum.

## Launcher pins

A launcher pinned to a dock or panel is stored as a desktop id (GNOME's
favorites, Plasma's `applications:<id>` launchers), and a pin whose id no
installed entry has is dropped. The ids changed with the native release:

| Package | Electron (up to 0.8.2) | Native | A pin made on 0.8.x |
| --- | --- | --- | --- |
| deb | `aria-shell.desktop`, `StartupWMClass=aria.fm` | `aria-fm.desktop`, `StartupWMClass=aria-fm` | dropped at the upgrade |
| tarball, AUR, RPM | `aria.desktop`, no `StartupWMClass` | `aria-fm.desktop`, `StartupWMClass=aria-fm` | dropped at the upgrade |
| Flatpak | `fm.aria.Client.desktop`, `StartupWMClass=aria-fm` | the same | stays |
| AppImage | none installed (an integration tool makes its own, from the file name) | the same | the tool's business |
| macOS | bundle `fm.aria.desktop` at `/Applications/aria.fm.app` | the same | stays |
| Windows | a shortcut to `aria.fm.exe` under Program Files | a shortcut to `aria.fm.exe` under `%LOCALAPPDATA%\Programs` | starts the old install while it is there (aria.fm-i24e.11) |

**The decision (aria.fm-i24e.25): the old pin goes, and the release notes say
to pin again.** Each package installs exactly one desktop entry,
`aria-fm.desktop`; `TestEveryPackageInstallsOneDesktopEntry` holds the
recipes to it. Two ways to carry a pin over were weighed and turned down:

- **The old id itself.** There are two old ids, and one program cannot answer
  to both: the window's app id, the program name and the MPRIS `DesktopEntry`
  are all `aria-fm` (aria.fm-i24e.19.51), and a Wayland shell or a portal
  looks for the entry named after that id. Renaming the native entry back
  per package would undo that and leave three ids.
- **A second, hidden entry under the old id** (`NoDisplay=true`, the same
  `Exec` and icon). The old pin would stay and open the app, but the running
  window belongs to `aria-fm.desktop`, so while the app runs a dock would
  show it as a second icon beside the dead pin until the user pinned that one
  and removed the other. That is two steps and a confusing dock instead of
  one step, for an upgrade that happens once.

## Identifiers

There are four, they are not the same, and that is correct. Aligning them was
considered and rejected; this section is the reason, so it is not reopened by
accident.

| Identifier | Value | Set by | Scope |
| --- | --- | --- | --- |
| Flatpak app ID | `fm.aria.Client` | `flatpak/fm.aria.Client.yml` | Flathub, and the AppStream component `<id>` everywhere |
| App identifier | `fm.aria.desktop` | `identifier` in `mygo.json` | macOS `CFBundleIdentifier`, Windows uninstall key name |
| Desktop file | `aria-fm.desktop` | mygo, from `slug` in `mygo.json` | tarball, AUR, RPM and deb; the flatpak installs `fm.aria.Client.desktop` instead. The Electron packages' ids are gone ("Launcher pins") |
| MPRIS bus name | `org.mpris.MediaPlayer2.aria` | `internal/mpris` | the session bus |

**Why the first two are not merged.** `fm.aria.desktop` was the Electron
releases' `appId`, and `mygo.json` keeps it on purpose. `CFBundleIdentifier`
is how macOS decides two builds are the same application: a new one means new
preferences, new keychain ACLs and a fresh LaunchServices registration — a
one-time discontinuity for every existing macOS install, in exchange for
tidiness. (It would not break the update chain: `internal/updater/apply_darwin.go`
pins the Developer ID requirement to the *team* identifier, `subject.OU`, not
to the bundle.) On Windows the key name is kept too, but the first native
installer is per-user (HKCU) where Electron's was per-machine (HKLM), so it
does not upgrade the old entry either way — `aria.fm-i24e.11`; see "Windows:
the per-machine Electron install" below.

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
`fm.aria.Client` in every package, including the AUR and RPM ones that install
`aria-fm.desktop`. It names the application, not the package, so AppStream
merges the entries and someone with Flathub and the COPR both enabled sees one
app from two sources. The desktop file each package actually installs is
declared through `<launchable>` instead.

The running window's class is `aria-fm` (`WM_CLASS`, measured under XWayland),
which is what the flatpak's desktop entry names in `StartupWMClass`.

## Windows: the per-machine Electron install

The 0.8.x installer was electron-builder's NSIS one with `perMachine: true`;
the native one is mygo's, per user. So the upgrade installs beside the old
app and removes nothing of it (aria.fm-i24e.11):

| | Electron (up to 0.8.2) | Native |
| --- | --- | --- |
| Folder | `C:\Program Files\aria.fm` (the installer let it be changed) | `%LOCALAPPDATA%\Programs\aria.fm` |
| Uninstall entry | `HKLM\Software\Microsoft\Windows\CurrentVersion\Uninstall\788db0e7-d915-59cd-8f13-b900c46771d2`, 64-bit view | `HKCU\…\Uninstall\fm.aria.desktop` |
| Uninstaller | `Uninstall aria.fm.exe` in the folder; `UninstallString` is `"…\Uninstall aria.fm.exe" /allusers`, `QuietUninstallString` the same with `/S` | `Uninstall.exe` |
| Shortcuts | `aria.fm.lnk` in the all-users Start menu and desktop | `aria.fm.lnk` in the user's |
| Elevation | yes, a UAC prompt | none |

The key's name is not written anywhere in the 0.8.x sources: electron-builder
derives it, a version 5 UUID of the `appId` (`fm.aria.desktop`) in its own
namespace `50e065bc-3134-11e6-9bab-38c9862bdaf3`, with no braces
(`TestTheElectronUninstallKeyIsDerivedFromTheAppID` computes it; the same
came out of electron-builder 26.8.1's own `UUID.v5`, the version 0.8.2 was
built with). Its install folder is also recorded at
`HKLM\Software\788db0e7-d915-59cd-8f13-b900c46771d2`, value `InstallLocation`.

**What ships: the app says so, once.** On Windows the native app reads that
uninstall entry at startup (`internal/window/oldinstall.go`; it opens the key to
query three values and nothing else) and, if it is there, shows one notice:
"The old aria.fm (version 0.8.2) is still installed beside this one, with its
own Start menu entry. To remove it, open Windows Settings ▸ Apps and
uninstall the aria.fm entry that says 0.8.2." Both entries in Settings are
named aria.fm, so the version is what tells them apart. `ui.json` remembers
that it was said (`oldInstallNoticed`). The registry read has never run on
Windows; the test is below.

**What does not ship: an installer hook that removes it.** mygo's
`windows.installerInclude` would let the native installer run the old
uninstaller from a `customInstall` macro. `mygo.json` sets no include, and a
test holds it to that, because the hook cannot be shown safe without running
it, and nothing here can run an installer:

- The old uninstaller ends the running app by force. With PowerShell
  available it stops every process whose path is under its own folder; where
  PowerShell is missing or restricted by policy it falls back to the image
  name, `aria.fm.exe`, which is the native app's name too (electron-builder
  26.8.1, `CHECK_APP_RUNNING`). During an update the old app is still open
  (it started the installer), so the hook would kill it where the native app
  asks it to close (aria.fm-i24e.25).
- It deletes shortcuts named exactly as the ones the native installer has
  just made, `aria.fm.lnk`. They should be the all-users copies; that has
  not been seen.
- Elevation from an installer that declares itself per-user means a UAC
  prompt in the middle of an update, for `Uninstall aria.fm.exe`, a program
  the user did not start.
- NSIS uninstallers copy themselves to a temp folder and return at once
  unless given `_?=<folder>`, so whether the installer's wait covers the
  uninstall depends on a switch nobody has tried here.

A draft, for whoever is at a Windows machine. **It has never been compiled
or run.** It asks before it does anything, does nothing in a silent install,
and runs only the uninstaller the old installer registered, in the folder it
registered, if that folder still holds the old app's sidecar:

```nsis
; Draft, never run: remove the per-machine 0.8.x install (aria.fm-i24e.11).
!macro customInstall
  Push $0
  IfSilent electron_done
  SetRegView 64
  ReadRegStr $0 HKLM "Software\788db0e7-d915-59cd-8f13-b900c46771d2" "InstallLocation"
  SetRegView lastused
  StrCmp $0 "" electron_done
  IfFileExists "$0\Uninstall aria.fm.exe" 0 electron_done
  IfFileExists "$0\resources\aria-server.exe" 0 electron_done
  MessageBox MB_YESNO|MB_ICONQUESTION "The previous aria.fm is still installed in $0. Remove it now? Windows will ask for permission." IDNO electron_done
  ; The runas verb raises the UAC prompt; declining it leaves everything as it was.
  ExecShellWait "runas" "$0\Uninstall aria.fm.exe" "/allusers /S _?=$0"
  electron_done:
  Pop $0
!macroend
```

To try it: save it as a file in the repo, name that file in `mygo.json` as
`"windows": {"installerInclude": "<path>"}`, build the installer on Windows,
and run the second test below on a machine with 0.8.2 installed. Only a run
that passes every step is a reason to ship it, and the notice stays either
way (a declined prompt leaves the old install in place).

Removing it by hand needs no hook: Settings ▸ Apps, or from an elevated
prompt `"C:\Program Files\aria.fm\Uninstall aria.fm.exe" /allusers /S`.

**Test 1, the notice** (Windows 10 or 11, 0.8.2 installed for all users):

1. Install the native build with its installer and start it. Expect the
   notice quoted above, top right, within a few seconds of the window, with
   the version Settings ▸ Apps shows for the old entry. It stays until the
   pointer is over it or a modifier key is pressed, then eight seconds more,
   or until its × is clicked.
2. `type "%APPDATA%\aria.fm\ui.json"` holds `"oldInstallNoticed":true`.
3. Quit and start again: no notice. Change the zoom (Ctrl +), restart: still
   none, and the zoom is kept.
4. Settings ▸ Apps: uninstall the aria.fm entry that says 0.8.2, with the
   native app open. Record whether the old uninstaller asks to close
   aria.fm and whether the native window survives (the image-name fallback
   above). Afterwards `C:\Program Files\aria.fm` is gone, one aria.fm is
   left in the Start menu, and the native app still starts.
5. On a machine that never had 0.8.x: no notice, and no
   `oldInstallNoticed` in `ui.json`.

**Test 2, the draft hook** (only if someone means to ship it):

1. With 0.8.2 installed and open, start the native installer from the old
   app's own update. Expect the question, then a UAC prompt naming
   `Uninstall aria.fm.exe`. Accept.
2. The installer waits until the old uninstall is over, then finishes.
   `C:\Program Files\aria.fm` and the `HKLM` key are gone; the user's Start
   menu and desktop still have `aria.fm.lnk`, pointing into
   `%LOCALAPPDATA%\Programs\aria.fm`; the native app starts from the finish
   page and `%APPDATA%\aria.fm\settings.json` is as it was.
3. Again from a fresh 0.8.2, answering No to the question, and again
   declining the UAC prompt: the native install completes and the old one is
   untouched both times.
4. `setup.exe /S` on a machine with 0.8.2: no question, no prompt, the old
   install untouched.
5. With the native app already installed and running, run the installer
   again (a reinstall): the running native app is closed by mygo's own
   step and by nothing else.

## Shared invariants

These hold for the AUR, RPM and flatpak packages, and the deb's `Depends`
follow from the same facts. They are the things most likely to be got wrong:

- **Nothing native is linked; everything is `dlopen`ed.** The executable is
  cgo-free and reaches native libraries through purego, so `objdump -p aria-fm`
  lists only `libc.so.6`, `libdl.so.2` and `libpthread.so.0` as `NEEDED` —
  glibc, which is all rpm's generator can find. Everything else is
  hand-maintained, and the AUR PKGBUILD and RPM spec must agree:
  - **GTK 3** — MyGo's Linux backend uses it for windows, menus and input, and
    draws the UI with OpenGL through GTK's libepoxy. Its text engine is Pango
    (with cairo, HarfBuzz and fontconfig), all of which GTK 3 already pulls in.
    `mygo.json` sets `"webview": false`, so no WebKitGTK is ever opened.
  - **alsa-lib** — the audio backend opens `libasound.so.2` and PCM
    `"default"` (`internal/audio/backend_alsa_linux.go`). PipeWire and
    PulseAudio users need it too; their ALSA plugins sit behind it.
  - **hicolor-icon-theme** — owns the icon directory the packages install
    into.

  To re-derive the list after a MyGo bump, grep the sonames the code can
  open, then drop the ones behind features aria.fm does not use (the webview,
  tray indicator, layer shell):

  ```sh
  grep -rhoE '"lib[a-zA-Z0-9_+.-]+\.so(\.[0-9]+)*"' --include=*.go \
    app internal cmd "$(go env GOMODCACHE)/github.com/egoist/mygo@<version>" | sort -u
  ```

- **openssl/libssl is not a dependency.** librespot-ffi is rustls, not
  native-tls. The cdylib's only `NEEDED` entries are `libgcc_s.so.1`,
  `libm.so.6`, `libc.so.6` and the loader. Trust roots come from the system
  store. Re-confirm with `objdump -p <cdylib> | grep NEEDED` after any TLS
  change rather than trusting this paragraph.

- **Do not strip.** The executable is built stripped (`-s -w`), and a Go
  binary has none of the debug info the distro tooling expects to split out.
  AUR uses `options=('!strip')`; the spec uses `%global __os_install_post %{nil}`
  plus `%global debug_package %{nil}`; the flatpak manifest sets
  `build-options: { strip: false, no-debuginfo: true }`.

## RPM specifics

Build and inspect (both arch tarballs must be in `~/rpmbuild/SOURCES` — see
below for why):

```sh
rpmbuild -bb packaging/rpm/aria-fm.spec
rpm -qp --requires  <built.rpm>   # expect gtk3, alsa-lib, hicolor-icon-theme plus rpmlib entries
rpm -qpl            <built.rpm>   # expect /usr/bin/aria-fm, /usr/bin/aria, the desktop file, icon and metainfo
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

The cost is an SRPM carrying both tarballs, which every chroot downloads whole.
That is deliberate.

### COPR

The COPR package is an **SCM source**: COPR clones the repo, rpkg builds the
SRPM from `rpm/aria-fm.spec` (spectool-fetching Source0/Source1 by
`%{version}`), and that one SRPM builds in every enabled chroot — the same
dual-arch SRPM described above. `.copr/Makefile` is a manual equivalent for
`make -f .copr/Makefile srpm outdir=<dir>`; COPR itself is driven by
`scripts/publish-copr.sh`, not the Makefile.

`scripts/publish-copr.sh <version>` is the one-shot release flow:

1. verifies both arch tarballs are published for `<version>` and that every
   published asset's signature verifies,
2. bumps `rpm/aria-fm.spec` + `fm.aria.Client.metainfo.xml` to `<version>`
   in one commit pushed to `main` without CI (skipped when already bumped),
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

The manifest builds on `org.gnome.Platform//51` because that runtime carries
GTK 3, which the app `dlopen`s for its windows, menus and input; everything
else it needs is in the freedesktop base the GNOME runtime extends. There is no
BaseApp and no wrapper: the module unpacks the tarball into `aria-app/` and
installs

- `aria-app/aria-fm` as `/app/bin/aria-fm` — the manifest's `command`;
- `fm.aria.Client.desktop` from this directory (`Exec=aria-fm`,
  `Icon=fm.aria.Client`, `StartupWMClass=aria-fm`), not the tarball's
  `aria-fm.desktop`, because a flatpak's exported desktop file and icon must be
  named after the app ID;
- `aria-app/aria-fm.png` as `/app/share/icons/hicolor/512x512/apps/fm.aria.Client.png`;
- `fm.aria.Client.metainfo.xml` from this directory, and the license.

`--share=ipc`, `--socket=wayland`, `--socket=fallback-x11` and `--device=dri`
are the display: the UI draws with OpenGL, so it needs the GPU. Three more
permissions are load-bearing and non-obvious:

- **`--talk-name=org.freedesktop.secrets` is required to stay signed in.**
  The sign-in tokens are persisted through `github.com/zalando/go-keyring`
  (`internal/secretstore/keyring.go`, for the provider module's
  `auth/store.go`), which on Linux is the Secret Service D-Bus API. Without
  the permission the app starts signed out, logs that no keyring is
  available, and a sign-in fails when it tries to save, naming the keyring.

  It used to be worse: an unreachable secret service failed `auth.New` and
  took startup down with it
  (`auth: load persisted token: org.freedesktop.DBus.Error.ServiceUnknown`),
  which presented as a broken build. That was observed in a sandboxed run of
  the Electron build, whose backend was the same Go code, before the
  permission was added. The same holds outside flatpak: a Linux session
  without a running gnome-keyring/kwallet starts signed out and cannot keep a
  sign-in.

- **`--share=network` is required for sign-in, not just for streaming.** The
  app binds its OAuth callback listeners on `127.0.0.1:8888` and
  `127.0.0.1:5588` (the provider module's `auth/defaults.go`,
  `aria.fm/provider/spotify`) and opens the user's browser via `xdg-open`,
  which the portal routes to a browser on the *host*. `--share=network` puts the
  sandbox in the host network namespace so both ends see the same loopback.
  Without it, sign-in fails at the callback — after credentials are entered.

- **`--socket=pulseaudio` works despite the app speaking ALSA**, because the
  freedesktop runtime ships `libasound_module_conf_pulse.so` and
  `libasound_module_pcm_pulse.so`, so ALSA's `"default"` PCM resolves through
  the pulse plugin. Verified present in `org.freedesktop.Platform//25.08`, not
  yet re-checked under GNOME 51. If a runtime drops alsa-plugins, audio fails
  at `snd_pcm_open` and this is the first thing to check.

MPRIS needs `--own-name` for both `org.mpris.MediaPlayer2.aria` and
`org.mpris.MediaPlayer2.aria.*` — `internal/mpris` falls back to an
`.instance<pid>` suffix when the primary name is taken. This is also what makes
hardware media keys work; nothing in the app registers a global shortcut.

The embedded cdylib's extraction is a non-issue under flatpak:
`os.UserCacheDir()` honors `XDG_CACHE_HOME`, which flatpak redirects to
`~/.var/app/fm.aria.Client/cache`, and flatpak does not mount that `noexec`. A
sandboxed run of the Electron build — same loader — extracted it to
`~/.var/app/fm.aria.Client/cache/aria/lib/librespot_ffi-<hash>.so` and
`dlopen`ed it.

### Verified

**The native manifest has not been recorded as built and run.** What was
verified, on Fedora Asahi (aarch64), was the Electron-era manifest: sandbox
startup, cdylib extraction and `dlopen`, and MPRIS registration on the session
bus via `xdg-dbus-proxy`. The parts that came from the shared Go code — the
secrets, network and audio permissions, the cache path, MPRIS — carry over; the
runtime, the window and the GPU path are new and unproven. Not verified for
either build: actual audio output, sign-in, and playback, which need a Spotify
Premium login.

### Bumping it per release

No script touches the manifest. `publish-copr.sh` bumps the metainfo's
`<release>`; the two tarball URLs and sha256s here are edited by hand, from the
**published** tarballs:

```sh
V=0.9.0
for a in x86_64 aarch64; do
  printf '%-8s ' "$a"
  curl -sL "https://gitlab.com/api/v4/projects/cmdly%2Faria.fm/packages/generic/aria-fm/v$V/aria-fm-v$V-linux-$a.tar.gz" \
    | sha256sum | cut -d' ' -f1
done
```

These are the same bytes, and so the same hashes, that `bump-aur.sh` writes
into the PKGBUILD.

### Before submitting to Flathub

All three of the original prerequisites are met; this list is kept as the
pre-flight check rather than as a list of blockers (aria.fm-u96r.1).

- **Screenshots are required, and are shipped.** `fm.aria.Client.metainfo.xml`
  carries three `<screenshot>` entries served over GitLab's raw endpoint; all
  three return `200 image/png` anonymously. They show the web UI — see
  "Screenshots" above — which a reviewer comparing them against the app will
  notice.
- The app ID `fm.aria.Client` requires control of `aria.fm` to be demonstrable.
  The metainfo `homepage` is `https://aria.fm`, which is the reverse-DNS of the
  ID and returns 200 — that is the pairing a reviewer checks (aria.fm-u96r.3).
- The app ID divergence is deliberate and settled — see "Identifiers" above.
- **The manifest's tarball URLs must match the newest `<release>` in the
  metainfo.** They drifted once already: the manifest sat on v0.6.5 while the
  metainfo advertised 0.8.0 (aria.fm-u96r.14). Bumping a release means bumping
  both, and re-hashing the published tarballs rather than copying the sha256
  the GitLab API reports for them.
- The native manifest needs a verified build and run first (above).

## aarch64 release artifacts

**Both arches ship as of v0.6.5.** `.gitlab-ci.yml`'s `build:linux-arm64`
cross-builds on the existing x86 runner (no arm64 runner needed — the app is
cgo-free, so `TARGET_ARCH=aarch64` to `package-native.sh` sets `GOARCH`, the
cdylib fetch and the AppImage's arm64 runtime), uploads
`aria-fm-v<ver>-linux-aarch64.tar.gz`, `aria.fm-<ver>-arm64.AppImage` and
`aria-fm_<ver>_arm64.deb`, and is a blocking `needs` of `release` with
matching `--assets-link` entries.

The lane was first verified on Fedora Asahi against the *published* v0.6.5
tarball rather than a local build: the embedded cdylib extracted and
`dlopen`ed (`librespot event: connect:initialized`, which only appears after a
successful FFI call), `org.mpris.MediaPlayer2.aria` registered on the session
bus, and a real Spotify account authenticated and negotiated a playback format.

Getting there took two independent fixes. The second is the one worth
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

The AUR PKGBUILD, the flatpak manifest and the Homebrew cask all pin sha256s
computed from the **published** artifacts, never from a local build — the
release build is not byte-reproducible against one. `scripts/bump-aur.sh <ver>`
fetches both arches, rewrites both `sha256sums_<arch>` fields and regenerates
`.SRCINFO`; it aborts with the PKGBUILD untouched if either tarball is missing.
The flatpak and cask hashes are computed by hand with the commands above. The
RPM spec pins no hash; spectool fetches its sources by version.

Note that the package registry accepts duplicate uploads under one name and
serves the newest. Re-running a release pipeline on the same tag therefore
*changes* the published bytes, and any hash pinned beforehand goes stale.
Compute hashes after the pipeline you intend to ship, not while it is running.
