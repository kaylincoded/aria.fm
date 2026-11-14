# aria.fm-32re — a changed cached cdylib is replaced, not loaded

## What was claimed

On linux and darwin, the loader unpacks the embedded librespot-ffi library to
`<user cache dir>/aria/lib/librespot_ffi-<hash>.{so,dylib}` and reuses that
file on later launches. It used to reuse it if the file merely existed
(`os.Stat`), so a file changed after it was written was dlopened. Now the
loader reads the file back and compares it with the embedded bytes. A copy
that doesn't match is extracted again and replaced through the existing
temp-file-and-rename path.

The check is `cachedCopyMatches` in `internal/librespot/loader_dlopen_unix.go`, used by
`loader_linux.go` and `loader_darwin.go`. Windows doesn't embed the library
yet, so it has no cached copy to check.

## How it was checked

`TestExtractEmbeddedReplacesChangedCopy` extracts into a fresh cache dir, changes the copy on disk, extracts
again, and asserts the bytes on disk equal the embedded library. It covers
two changes: one byte overwritten in place, and the file truncated to half.
Like `TestExtractEmbedded`, it has a twin in each of `loader_linux_test.go` and
`loader_darwin_test.go`. A shared test file would have added a line to the
provider-boundary count, which can't grow.

```
$ go test ./internal/librespot/ -run ReplacesChangedCopy -count=1
```

## What happened

Red on linux, with the original loader:

```
--- FAIL: TestExtractEmbeddedReplacesChangedCopy/one_byte_changed_in_place
    the changed copy at …/aria/lib/librespot_ffi-6dcfa5530c682d63.so was reused, not replaced
--- FAIL: TestExtractEmbeddedReplacesChangedCopy/truncated
    the changed copy at …/aria/lib/librespot_ffi-6dcfa5530c682d63.so was reused, not replaced
```

Green on linux with the fix: `ok aria.fm/internal/librespot`, whole package.

On the MacBook (macOS 26.5.2, arm64, using the v0.1.8 arm64 dylib), the whole
package passed with the fix, including `TestExtractEmbeddedNoQuarantineXattr`.
With the original `loader.go` and `loader_darwin.go` restored, the new test
failed the same way:

```
--- FAIL: TestExtractEmbeddedReplacesChangedCopy/one_byte_changed_in_place
    the changed copy at …/Library/Caches/aria/lib/librespot_ffi-f22b3b3526055c7a.dylib was reused, not replaced
```

`go vet` passes for GOOS linux, darwin and windows.

## Cost

A warm launch (the copy already extracted) takes 4.7 ms on this desktop. That
is three runs of a throwaway benchmark of `extractEmbedded`, and it includes
the sha256 of the embedded bytes the loader already computed before this
change.

## What this does not prove

- **The file can still change after the check.** Something running as the
  same user could replace it between the compare and the dlopen. Closing that
  gap would mean loading from an open file descriptor, which dlopen doesn't
  offer portably. A process already running as the user has easier ways in,
  so this fix targets the stale or modified copy left lying around, not a
  live race.
- **Windows doesn't embed the library yet.** It loads the DLL next to the
  executable, as before.
