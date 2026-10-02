# aria.fm-kpfi — the librespot-ffi download must match a pinned sha256

## What was claimed

`scripts/fetch-librespot-ffi.sh` pinned only a version. It hashed the
download for its cache stamp but compared that hash with nothing, so whatever
the registry served under v0.1.8 was embedded into every build. Now:

- `librespot-ffi.sha256` pins the sha256 of every artifact at the version it
  names (`# version: v0.1.8`).
- The script refuses a download that doesn't match. The refused file is
  removed before the ISA gate or the stamp can see it.
- A cache hit also needs the staged bytes to match the pin, so a stamp
  rewritten to match changed bytes doesn't keep them.
- A missing pin, or a pin file written for another version, fails closed.
- `scripts/pin-librespot-ffi.sh` regenerates the pin file when the version is
  bumped. RELEASING.md and the development guide now say so.

Local staging through `LIBRESPOT_FFI_LIB` is unchanged and unpinned, as
before. It exists to stage a build that has no registry identity.

## How it was checked

`scripts/fetch-librespot-ffi.test.sh` runs the real script in scratch copies
of the repo layout. It downloads from a `file://` registry through the new
`LIBRESPOT_FFI_BASE_URL`, and the registry holds the real staged linux
cdylib, so the ISA gate sees a real ELF. The table has six cases and runs in
CI's `check` job after the cdylib is staged.

## What happened

Red first. The first red run proved too little: the original script ignored
the file:// registry, so every case failed for that reason alone. So the
base-URL override went in by itself first, and the table was run again:

```
ok   pinned bytes are staged
ok   a second run is a cache hit
FAIL a changed download is refused and removed: exit 0, staged: …/librespot_ffi.so
FAIL a forged stamp doesn't keep changed bytes: exit 0, staged 499eaefd…
FAIL an artifact with no pin is refused: exit 0
FAIL a pin file for another version is refused: exit 0
2 passed, 4 failed
```

With the pin check:

```
6 passed, 0 failed
```

Against the real registry, every target's download matched its pin (stamps
cleared first, so each one downloaded):

| Target | Result |
|---|---|
| linux x86_64 | pin OK, ISA OK |
| linux aarch64 | pin OK; ISA gate skipped, as before, with no cross objdump here |
| windows | pin OK, ISA OK |
| darwin arm64 | pin OK, ISA OK |
| darwin x86_64 | pin OK, ISA OK |

On the MacBook (BSD sed and awk), the script passed with the real pin. With
one pin changed it failed with `sha256 mismatch … got f22b3b35…, pinned
000000…` and exited 1, leaving nothing staged.

`scripts/pin-librespot-ffi.sh` regenerated a pin file byte-identical to the
hand-written one. Those hashes came from a separate download during the
aria.fm-lf48.15 spike.

## What this does not prove

- **The pins trust the registry once.** Whatever v0.1.8 served when the pins
  were taken is what's pinned. The linux x86_64 hash matches the library
  embedded before this change, and the spike loaded all five artifacts on
  their platforms. Nothing independently verifies the other four against
  librespot-ffi's own CI output.
- **This is temporary.** M6 (aria.fm-lf48.7) moves the pin into the provider
  module, where `go.sum` covers it. Then this file and the fetch script go
  away.
