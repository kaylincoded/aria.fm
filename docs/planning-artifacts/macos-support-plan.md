# macOS Support — Implementation & Test Plan (aria.fm-tkl)

Architecture: Winston · Test strategy: Murat · Grounded in repo state at `d62a9eb` (0.5.6).
Test environment: macOS Sequoia 15.7 x86_64 VM (QEMU/KVM on the Linux host, 8 CPU / 8 GB, software rendering, virtual HDA audio, ssh `:2222`, guest toolchain: Go 1.26.3 / Node 22 / bun 1.3 / rustup stable). No Apple Developer ID. No Apple Silicon hardware.

## 1. Where darwin stands today

- **Loader:** `internal/librespot/loader_other.go` (build tag `!linux && !windows`) is override-only — `ARIA_LIBRESPOT_FFI` or error. `libFileName()` already maps darwin → `liblibrespot_ffi.dylib` (`loader.go:76-87`); the dlopen path (`loader_dlopen_unix.go`, purego) works on darwin as-is. purego is Tier 1 on darwin amd64+arm64 with `CGO_ENABLED=0` — the entire Go sidecar cross-compiles from Linux.
- **Supply chain:** librespot-ffi publishes only `.so`/`.dll`; `fetch-librespot-ffi.sh` rejects darwin; `Taskfile.yml darwin:build` omits `librespot:stage`, so it compiles but ships no cdylib.
- **Audio:** no work needed. librespot-ffi has no OS audio backend (custom `CallbackSink` → raw PCM through the C callback); Go's oto/v3 provides CoreAudio. The Rust crate is OS-agnostic; `native-tls` resolves to Secure Transport on darwin (no OpenSSL dep).
- **MPRIS mis-tag:** `internal/mpris/server.go` is `//go:build linux || darwin`, but macOS has no session D-Bus — darwin compiles a server it can never connect, degrading to `mpris: disabled` (`app/app.go:339`).
- **Electron:** mac conventions partially present (`hiddenInset`, activate/reopen, `window-all-closed` stays alive, darwin drag strip in `preload.js`). `Menu.setApplicationMenu(null)` (`main.js:294`) kills the standard mac app menu — no Cmd-Q/copy/paste accelerators. electron-builder `mac` block is minimal (dmg + `aria-server` extraResource; `electron/build/icon.icns` exists); no signing config (none possible yet).
- **Packaging/CI:** `package-electron.sh mac` fetches the *linux* `.so` and skips `check-asar.sh` — the 0.5.5 regression class (aria.fm-14z) is ungated on mac. `.gitlab-ci.yml` has no macOS job; `sign-release.sh` is minisign/Windows-only.
- **Updater:** no darwin release asset; the "swap" method can't update a `.app`. Must be a quiet no-op.

## 2. Architecture decisions

**D1 — dylib delivery: go:embed, mirroring linux (not exe-adjacent).**
`loader_darwin.go` embeds `embedded/librespot_ffi.dylib` and extracts to `os.UserCacheDir()` (`~/Library/Caches/aria/lib`). This is the *lower-risk* option on darwin, not just the symmetrical one: bytes written by our own process carry no `com.apple.quarantine` xattr, so dlopen of the extracted dylib sidesteps Gatekeeper library validation entirely. An extraResource dylib inside the .app would inherit the app's quarantine and become a signing/translocation liability. Trade-off: darwin builds gain a staged-dylib compile-time dependency (same as linux today); CI compile gates stage an empty placeholder file (the loader already hard-errors on empty embed at runtime, `loader_linux.go:49` pattern).

**D2 — dylib supply chain, two stages.**
Interim (now): build `liblibrespot_ffi.dylib` in the VM with the rustup-pinned toolchain (`rust-toolchain.toml`; never a distro std — aria.fm-783) and stage via `LIBRESPOT_FFI_LIB`. Target (later bead): librespot-ffi CI grows darwin build/publish jobs (needs a mac runner) publishing per-arch dylibs; until then `fetch-librespot-ffi.sh darwin` exists and fails with the stage-a-local-build hint it already prints today.

**D3 — Mach-O ISA gate.** Port the AVX-512 check to Mach-O: `objdump`/ELF grep doesn't parse Mach-O. Use `llvm-objdump`/`otool -tv` + same `zmm` grep in `fetch-librespot-ffi.sh`'s darwin branch and (later) librespot-ffi CI. x86_64-only concern; the arm64 gate becomes baseline-arm when that lane opens.

**D4 — MPRIS: retag darwin to the stub.** Remove `darwin` from `server.go`'s build tag, add it to `server_stub.go`. Honest no-op beats a D-Bus server that can't connect. `MPNowPlayingInfoCenter` now-playing is a separate feature bead, not this epic.

**D5 — Electron: real mac app menu.** On darwin build a minimal `Menu.buildFromTemplate` (app menu with Quit/Hide, Edit with clipboard accelerators, Window) instead of `setApplicationMenu(null)`. Other platforms keep null.

**D6 — Packaging fixes.** `Taskfile darwin:build` gains `librespot:stage` (darwin). `package-electron.sh`: darwin `FETCH_TARGET`, and the mac asar check runs against `dist/electron/mac/aria.fm.app/Contents/Resources/app.asar` (closes the aria.fm-14z gap). electron-builder mac block stays dmg-only, unsigned; `codesign -dv`/`spctl` expectations are *recorded as unsigned/reject* so the day signing lands, the assertion flips loudly.

**D7 — CI: linux merge gates now, mac runner deferred.**
Add to the existing `check` job: `GOOS=darwin GOARCH=amd64` and `GOARCH=arm64` `CGO_ENABLED=0 go build -tags production` (placeholder-staged embed), plus `cd electron && npm test` (shell-guard — cross-platform, currently not in CI at all). librespot-ffi repo: `cargo check --target {x86_64,aarch64}-apple-darwin` (check doesn't link — no osxcross needed). Actual mac packaging stays a scripted manual release gate against the VM until a mac runner exists.

**D8 — Updater:** darwin `CheckForUpdate` must quietly find nothing (no error dialog). One integration assertion; a real .app update strategy is out of scope until there's a mac release asset.

**D9 — Distribution reality (documented, not engineered around):** Sequoia removed right-click→Open; unsigned quarantined apps need Settings → Privacy & Security → "Open Anyway". Ship x86_64-only labeled Intel/Rosetta. curl/scp don't set quarantine — the test harness simulates it with `xattr -w` explicitly.

## 3. Workstreams

| WS | Scope | Files |
|----|-------|-------|
| A | darwin loader: `loader_darwin.go` (embed+extract, no-quarantine-xattr), retag `loader_other.go`, `loader_darwin_test.go` (override honored, no dev-tree pickup — aria.fm-aib port, extract idempotence, xattr assertion), darwin dirs test | `internal/librespot/`, `internal/settings` test |
| B | mpris retag darwin → stub (D4) | `internal/mpris/server.go`, `server_stub.go` |
| C | scripts + build: `fetch-librespot-ffi.sh` darwin case + Mach-O ISA gate, `package-electron.sh` darwin fetch + mac asar check, `Taskfile.yml` darwin:build stage fix, `.gitlab-ci.yml` merge gates (D7) | `scripts/`, `Taskfile.yml`, `.gitlab-ci.yml` |
| D | Electron: darwin app menu (D5), electron-builder mac block review | `electron/main.js`, `electron/package.json` |
| E | `cmd/ffi-smoke`: locate → dlopen → all 14 `lrs_*` symbols → `lrs_version` == pin; `-play` flag for the credentialed PCM-callback variant | `cmd/ffi-smoke/` |
| F | VM harness `scripts/vm-mac-test.sh`: sync artifact → unlock keychain → run P0 set → pull results | `scripts/` |
| G | librespot-ffi repo: two `cargo check --target *-apple-darwin` CI jobs | `../librespot-ffi/.gitlab-ci.yml` |
| H | VM execution (not code): build dylib (blocked on CLT install), build sidecar, package dmg, run P0/P1 | VM via ssh |

## 4. Test strategy (Murat)

### 4.1 Risk ranking (L×I, engineering attention order)

| # | Risk | Score | Disposition |
|---|------|-------|-------------|
| R1 | No darwin cdylib / loader release path | 25 | WS A+C — gates everything below |
| R2 | Gatekeeper on unsigned dmg (Sequoia: no right-click bypass; App Translocation on dmg-run) | 20 | D9 docs + P1-4 quarantine matrix; verify sidecar resolves translocated |
| R3 | Keychain under automation (locked over ssh; ad-hoc identity changes per rebuild → prompts) | 16 | harness unlocks a dedicated test keychain; `cmd/auth-smoke` probe; single-item invariant (keyring memo) |
| R5 | Electron packaging never exercised on mac; asar gate skipped | 12 | WS C+F; P0-6 |
| R4 | oto/CoreAudio on virtual HDA (AudioQueue least-exercised combo) | 12 | `cmd/audio-smoke` P0-7; VM pass = "API path works", never "audio quality OK" |
| R11 | ISA-poisoned hand-built dylib (aria.fm-783 class) | 8 | D3 Mach-O gate, structurally unskippable in fetch/stage |
| R7 | x86_64-only vs Apple Silicon market (Rosetta runs unsigned x86_64; native arm64 unsigned is killed) | 9 | arm64 compile gates; label Intel/Rosetta; recruit one arm64 tester before announcing; residual risk accepted in writing |
| R8 | dirs conventions (`~/Library/Application Support`, `~/Library/Caches`) | 6 | one darwin-gated assertion test |
| R9 | mpris on darwin | 4 | D4 retag; verify honest no-op once |
| R10 | updater on darwin | 4 | D8 assertion |
| R6 | software-rendering perf/visuals | 10 | **scoped out**, not tested — perf is validated on linux; VM jank is noise |

### 4.2 P0 — smoke, every darwin build (all automatable in VM, target <10 min)

| ID | Case | Pass criteria |
|----|------|---------------|
| P0-1 | Linux CI cross-compile gates: darwin amd64+arm64 go build; ffi cargo check both apple targets | exit 0 |
| P0-2 | `go test ./...` in the VM (incl. new darwin-gated tests) | all pass, darwin tests not skipped |
| P0-3 | `ffi-smoke`: locate → dlopen → 14 symbols → `lrs_version` | version == `librespot-ffi.version` pin |
| P0-4 | Production `aria-server` boot → `/health` 200 | 200 ≤ 15 s; log has `mpris: disabled` (until D4 lands: stub silence); no panic |
| P0-5 | Playwright `_electron.launch()` with `--disable-gpu`: window → UI served from `:34115` → quit | decideLoad allowed; DOM renders; 0 orphan `aria-server` after quit |
| P0-6 | dmg mounts; mac check-asar passes; `Contents/Resources/aria-server` executable; ISA gate on dylib | all green |
| P0-7 | `cmd/audio-smoke` | exit 0, no oto error, hang guard duration+2 s |

E2E note: Playwright drives the real main process (sidecar spawn, shell-guard, health poll). Requires a WindowServer session — enable auto-login on the VM; ssh-only sessions cannot create windows. Keep E2E ≤ 5 scenarios; anything more has poor ROI under SwiftShader.

### 4.3 P1 — per-release (tag), against the actual tagged artifact

| ID | Case |
|----|------|
| P1-1 | `ffi-smoke -play`: `lrs_start_with_token` → first PCM callback ≤ 10 s, ≥ 5 s non-silent PCM |
| P1-2 | Playback controls: play/pause/next/seek/volume through the FFI, events reflect state |
| P1-3 | Keyring roundtrip ×2 processes + `-logout`; exactly one `aria.fm`/`spotify` keychain item |
| P1-4 | Quarantine matrix: (a) `xattr -w com.apple.quarantine` on dmg → "Open Anyway" path works as docs describe; (b) translocated run from mounted dmg → healthy; (c) `xattr -cr` power-user path |
| P1-5 | Updater darwin no-op (no error surfaced) |
| P1-6 | darwin window lifecycle: close → app alive → reactivate → window returns; Cmd-Q → full teardown, no orphan sidecar |
| P1-7 | Fresh-user first run (VM snapshot rollback): sign-in reachable, dirs created per R8 |
| P1-8 | codesign/spctl expectation check: unsigned/ad-hoc + spctl reject — drift fails loudly |

### 4.4 P2 — periodic / on-hardware

30-min playback soak (fd/memory trend) · real-hardware confirmation pass when hardware exists (arm64 under Rosetta, real-output listen, Retina, virgin-machine Gatekeeper) · screenshot artifact human-reviewed per release · P0 re-run on oto/purego/electron bumps and macOS point-release updates.

### 4.5 Gates

**Merge (every MR, linux CI only):** existing `check` + P0-1 compile gates + `electron npm test` + ffi repo cargo-check apple targets. This is the only darwin protection possible at merge time; it catches build-tag drift, ABI signature changes, and cargo target rot at the moment they happen.
**Release (tag):** full P0 + P1 in the VM via `scripts/vm-mac-test.sh <dmg>` — a boolean in the release checklist, mirroring how check-asar turned the 0.5.5 class from postmortem into build failure. Explicitly non-blocking: VM perf/visuals (R6), real audio quality, arm64-native anything — accepted gaps, in writing, so releases never silently absorb them.

**Standing invariants:** (1) aria.fm-aib no implicit dev-tree pickup — ported into `loader_darwin_test.go`; (2) aria.fm-14z asar completeness incl. mac path; (3) aria.fm-783 ISA baseline — Mach-O variant; (4) extracted dylib carries no quarantine xattr — the property that makes D1 safe; assert it so a future refactor to extraResource delivery can't silently reintroduce Gatekeeper dlopen failures.

## 5. Accepted gaps (sign-off list)

1. **No Apple Silicon coverage** — compile gates only; x86_64 artifact labeled Intel/Rosetta; one arm64 human tester before public announcement.
2. **Unsigned distribution** — "Open Anyway" friction documented on the site; signing/notarization is a future bead (needs Apple Developer Program).
3. **VM perf/audio fidelity** — VM validates correctness, not experience.
4. **No mac CI runner** — release gate is scripted-manual against the VM; librespot-ffi darwin publish deferred until a runner exists.
