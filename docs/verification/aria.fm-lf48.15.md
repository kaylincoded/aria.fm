# aria.fm-lf48.15 — the provider module delivers the native library

Spike for plan decision D6. The library loads and its functions bind on
every platform. Audio was moved to M6 (lf48.7) by narrowing the acceptance.

## What was claimed

A provider in its own Go module can supply the librespot-ffi library even
though the module can't contain it. Go module zips carry only what's in git,
and Go modules have no LFS.

Option (b) works. The provider module pins each platform's download URL and
sha256 in Go code (`native.Assets`). The host's build stages the bytes, and
refuses any whose hash doesn't match. The host then embeds the bytes, extracts
them at run time to a content-hash path in the user cache dir, and passes that
path to the provider, which loads it.

Code: branch `spike/native-asset` of cmdly/aria.fm-provider-spotify, commit
`71f8a5e`.

- `native/asset.go`: the pinned table for v0.1.8.
- `native/load.go`: `LibraryVersion(path)` dlopens the file and calls
  `lrs_version`.
- `native/internal/spikehost`: the host half, behind the `spike` build tag.

## How it was checked

The pinned hashes came from downloading all five v0.1.8 artifacts from the
librespot-ffi package registry. The linux x86_64 hash matches the library
aria.fm embeds today (`6dcfa553…`).

For each target, the host binary was built from staged bytes and run on that
platform:

| Target | Where it ran | Result |
|---|---|---|
| linux/amd64 | this desktop | `lrs_version="0.1.8"` |
| linux/arm64 | `debian:stable-slim --platform linux/arm64` (qemu) | `lrs_version="0.1.8"` |
| windows/amd64 | wine on this desktop | `lrs_version="0.1.8"` |
| darwin/arm64 | the MacBook, macOS 26.5.2, native | `lrs_version="0.1.8"` |
| darwin/amd64 | the MacBook, under Rosetta | `lrs_version="0.1.8"` |

On the MacBook the extracted dylibs carry no extended attributes, so there is
no `com.apple.quarantine`. The macOS support plan's D1 still holds.

## Failing first

Each case was checked to fail by assertion, not by a crash:

- **Tampered download** (one byte changed): the stage step refused it with
  `sha256 mismatch for linux/amd64: got 499eaefd…, the provider pins 6dcfa553…`
  and exited 1.
- **Another platform's bytes** (the aarch64 build staged for amd64): refused
  the same way.
- **Tampered cached copy** (one byte changed in the extracted `.so`): the next
  launch printed `cached library changed on disk; replacing it`, rewrote the
  file, and loaded the correct bytes (`6dcfa553…` on disk afterwards).

## Rejected options

- **(a) Commit each platform's library to the provider repo.** That would
  work, since module zips include tracked files. But it puts about 56 MB of
  binaries into git for every librespot-ffi release, and every one of them
  stays in history forever. Every `go mod download` of the provider pulls all
  five platforms. Go caps a module zip at 500 MB, so this approach has a
  ceiling of roughly eight more releases before the module can't be fetched.
- **(c) Ship the official provider as a prebuilt sidecar process.** This
  contradicts the signed-off decision that official providers run in-process.
  It also adds a second binary to sign and notarize on macOS, and puts an IPC
  hop in the audio path, which the perf baselines (lf48.13/14) would have to
  absorb. It solves nothing that (b) doesn't.

## Found along the way

- **Nothing pins the hash today.** `scripts/fetch-librespot-ffi.sh` checks the
  version, but it hashes the download only to write its cache stamp. Whatever
  the registry serves under v0.1.8 gets embedded. Option (b) fixes this
  because the pin lives in the provider module, and `go.sum` covers that
  module.
- **Today's loaders reuse a cached copy without checking it.**
  `loader_linux.go` and `loader_darwin.go` skip extraction if the content-hash
  filename exists (`os.Stat`), so a modified file at that path is dlopened.
  The spike reads the file back and compares it first. It costs one read of
  about 10 MB at startup.
- **Windows can embed now.** Every target has a published artifact at v0.1.8,
  so the reason `loader_windows.go` gives for not embedding (no published
  windows artifact) no longer applies. Extracting to `%LocalAppData%` worked
  under wine. On real Windows, an unsigned DLL written there may draw
  attention from Defender. That is untested.

## What carries into M6 (lf48.7)

- The asset type (`GOOS`, `GOARCH`, `URL`, `SHA256`) is generic, with nothing
  provider-specific in it. It can move to the SDK as an optional
  in-process-provider declaration, alongside the manifest.
- Staging becomes a host build step that reads the provider's table. It
  replaces `fetch-librespot-ffi.sh` and `librespot-ffi.version`, and the
  provider's module version becomes the pin.
- The ELF ISA (AVX-512) gate in the fetch script stays a host build check on
  the staged bytes.
- `ARIA_LIBRESPOT_FFI` stays as the host's explicit override, and it bypasses
  the hash check by design.

## What this does not prove

- **No audio.** The acceptance asks for audio playing from the delivered
  library on each platform. The spike proves delivery: the right bytes reach
  disk on every target, and the library loads and binds. It does not
  initialize a session or open an audio output. Those steps don't depend on
  how the file arrived, and M6 proves them when playback moves into the
  provider.
- **Windows ran under wine, not Windows.** linux/arm64 ran under qemu.
- **Download URLs came from the registry, and a re-tag would break the build.**
  If librespot-ffi republished v0.1.8 with different bytes, staging would fail
  closed with a hash mismatch. That is intended, but it means an old provider
  version can stop building.
