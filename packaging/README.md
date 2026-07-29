# Packaging

Three distro packages, all repacking the same published release tarball rather
than building from source:

| Path                  | Target                     | Artifact consumed                          |
| --------------------- | -------------------------- | ------------------------------------------ |
| `aur/PKGBUILD`        | Arch (AUR, `aria-fm-bin`)  | `aria-fm-v<ver>-linux-x86_64.tar.gz`       |
| `rpm/aria-fm.spec`    | Fedora / COPR              | `aria-fm-v<ver>-linux-<arch>.tar.gz`       |
| `flatpak/fm.aria.Client.yml` | Flatpak / Flathub   | `aria-fm-v<ver>-linux-<arch>.tar.gz`       |

None of them build from source. The tarball produced by
`scripts/package-electron.sh` already contains the Electron shell, its bundled
Chromium runtime, and the Go sidecar with the librespot cdylib `go:embed`ed
into it. Fedora proper would reject a bundled Chromium outright, so the RPM
targets COPR and self-hosted repos — the same audience as the AUR package.

## Shared invariants

These hold for all three and are the things most likely to be got wrong:

- **`alsa-lib` is a runtime dependency only.** No `BuildRequires`, no
  `pkg-config`, no headers. It is reached two ways: `aria-shell` carries a hard
  `NEEDED` on `libasound.so.2`, and the cgo-free Go sidecar `dlopen`s the same
  soname through purego (`internal/audio/backend_alsa_linux.go`, opening PCM
  `"default"`).

  Note the AUR PKGBUILD's comment says alsa is a dependency "even though nothing
  links it at build time". That is not accurate — Chromium links it directly, as
  `objdump -p aria-shell | grep NEEDED` shows. The conclusion is unaffected.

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

Build and inspect:

```sh
rpmbuild -bb packaging/rpm/aria-fm.spec
rpm -qp --requires  <built.rpm>   # expect the hand-written list, no libffmpeg.so
rpm -qp --provides  <built.rpm>   # expect no bundled .so names
rpm -qp --dump      <built.rpm> | grep chrome-sandbox   # expect mode 0104755
```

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
honours `XDG_CACHE_HOME`, which flatpak redirects to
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

- **Screenshots are required.** `fm.aria.Client.metainfo.xml` deliberately ships
  no `<screenshots>` block rather than referencing URLs that do not exist.
- The app ID `fm.aria.Client` requires control of `aria.fm` to be demonstrable.
- Note `electron/package.json` sets electron-builder's `appId` to
  `fm.aria.desktop`, which does not match the flatpak app ID. That is legal —
  they are separate namespaces — but worth reconciling deliberately rather than
  by accident.

## Open gap: no aarch64 release artifact

`scripts/package-electron.sh` fully supports aarch64 and produces a correct
tarball (verified by building one natively on Fedora Asahi and running it — the
Electron shell, the sidecar, the cdylib `dlopen`, and MPRIS all came up). But
the release CI never invokes that lane: `.gitlab-ci.yml`'s `build` job runs
`package-electron.sh` once on the x86 runner and uploads only
`dist/aria-fm-*-linux-x86_64.tar.gz`.

Both the spec (`ExclusiveArch: x86_64 aarch64`) and the manifest
(`only-arches: [aarch64]`) are written for two arches, but the aarch64 source
URL currently 404s and its `sha256` in the manifest is a placeholder. An
aarch64 build fails at fetch, deliberately, rather than silently installing an
x86_64 bundle.

The CI side is now in place: `.gitlab-ci.yml` has a `build:linux-arm64` job that
cross-builds on the existing x86 runner (no arm64 runner needed — the sidecar is
cgo-free, so `GOOS`/`GOARCH` suffice and electron-builder fetches the arm64
Electron), uploads the tarball and arm64 AppImage, and is a blocking `needs` of
`release` with matching `--assets-link` entries.

**It is still blocked upstream, and this ordering matters.** The pinned
librespot-ffi release (`v0.1.3`) predates the linux-aarch64 build lane, so
`scripts/fetch-librespot-ffi.sh linux aarch64` fails with
`fetch failed: ...linux-aarch64.so`. Because `build:linux-arm64` is blocking,
tagging aria.fm before that is resolved will **fail the release**. The sequence
is:

1. Tag librespot-ffi at a commit that includes the linux-aarch64 lane
   (`5aa50f4` or later), and confirm its release published
   `liblibrespot_ffi-linux-aarch64.so`.
2. Bump `librespot-ffi.version` to that tag.
3. Fill in the real `sha256` for the aarch64 source in
   `flatpak/fm.aria.Client.yml` (currently a `000…` placeholder) once the first
   aarch64 tarball exists.
4. Then tag aria.fm.

Until step 1, local aarch64 builds need
`LIBRESPOT_FFI_LIB=/path/to/liblibrespot_ffi-linux-aarch64.so`.
