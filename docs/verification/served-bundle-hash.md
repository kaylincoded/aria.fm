# Served-bundle hash verification — the two runs

> **Retired.** `scripts/verify-served-bundle.sh` went with the web bundle (aria.fm-i24e.4). The native app has no bundle to serve: its UI is Go code in the same binary, so the binary is the build, and aria.log and Preferences ▸ About carry its version. Nothing replaces this check (aria.fm-i24e.12).

`scripts/verify-served-bundle.sh` answers one question: **is the server
serving the bundle that is on disk?** A green `bun run build` does not settle
it. A production binary `go:embed`s its own copy of `frontend/dist`, so an
older binary keeps serving an older bundle quite happily, and the build log
looks identical either way.

A check that has only ever passed cannot be told apart from `exit 0`, so both
runs are below (aria.fm-aca8, w6-proof-enforcement-10).

## Run 1 — matching

Frontend built, staged into `internal/webui/dist`, production binary built from
it, started on a scratch port.

```
$ scripts/verify-served-bundle.sh http://127.0.0.1:34771
origin:  http://127.0.0.1:34771
on disk: frontend/dist/assets

ok    index-Bwo8LfNG.js
ok    index-lwJnXafd.css

2 served asset(s) all present on disk — the served bundle is this build.
exit=0
```

## Run 2 — stale binary, and this is the one that matters

Same running binary, untouched. The frontend was rebuilt behind it, so
`frontend/dist` moved on and the embedded copy did not.

```
$ scripts/verify-served-bundle.sh http://127.0.0.1:34771
origin:  http://127.0.0.1:34771
on disk: frontend/dist/assets

FAIL  index-Bwo8LfNG.js  served, but not in frontend/dist/assets
ok    index-lwJnXafd.css

The running server is serving a bundle that is not the one on disk.
...
exit=1
```

It names the stale asset, says what that means for a production binary, and
gives the rebuild order. `index-Bwo8LfNG.js` → `index-B_z6iBOj.js`.

### A detail worth keeping

The first attempt at run 2 changed a **comment** in `frontend/src` and
rebuilt — and the hash did not move, because minification strips comments and
Vite hashes content. The check correctly reported a match. Producing a real
mismatch needed a change that reaches the emitted bundle (a string literal).
That is the build behaving properly, and it is also a reminder that "I changed
a file" and "the bundle changed" are different claims.

## Where this check is worth running, and where it is not

Against a server **someone else started**: `task dev`, a packaged install, the
app already on `:34115`. That is the situation the check exists for — the one
where a stale embed is possible.

**Not** inside `scripts/probe-surface.sh.** That script re-stages
`internal/webui/dist` from `frontend/dist` immediately before building, so its
binary is fresh by construction. It was wired in there, then proven useless:
with the frontend deliberately rebuilt behind a stale embed, the probe still
reported `28 passed`. The wiring was removed and the reason left in a comment,
because a check placed where it cannot fail is decoration that reads like
rigour.
