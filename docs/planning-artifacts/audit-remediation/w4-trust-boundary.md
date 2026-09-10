# w4-trust-boundary — the local HTTP surface

Workstream `w4-trust-boundary` of the aria.fm delivery-audit remediation
(`aria.fm-rop9`). Source of truth:
`docs/planning-artifacts/audit-remediation/00-audit-digest.md`. Contract: **C-6
— The local surface rejects everything it should (Agent-owned)**. Primary
findings: no Content-Security-Policy is served (`aria.fm-aku`, open, P2); the
same-origin policy and the image-proxy allowlist are proven only by in-process
unit tests.

## Scope

Everything the loopback listener at `127.0.0.1:34115` says to a client that did
not come from the packaged shell, and everything the served document is allowed
to do once it is loaded. Two halves. First, a Content-Security-Policy rollout on
the response headers the Go server writes — report-only against a deliberately
strict candidate policy, a violation sink to collect what that candidate breaks,
evidence-driven resolution of the two directives the bundle is known to strain
(`style-src`, `img-src`), then a flip to enforcing. Second, a probe suite that
proves the guards from outside: an external HTTP client against a real listener,
asserting the origin policy on `/api/*` and `/ws`, the image proxy's allowlist
(including that a disallowed host produces *no server-side fetch at all*), and
the exact CSP header string — with the served bundle hash recorded in the same
transcript so the proof names the build it describes. Out of scope: the Electron
shell's own hardening (audited and holding), the OAuth grants, the updater, and
front-end test coverage as a general problem (that is `w1-frontend-proof`).

## Current state

**No Content-Security-Policy is served, and no other security response header
either.** A grep for every common security header across the Go and Electron
trees returns nothing:

```
$ grep -rniE "content-security-policy|x-content-type-options|referrer-policy|permissions-policy|x-frame-options" \
    --include=*.go --include=*.js . | grep -v node_modules
(no output)
```

`frontend/dist/index.html` carries no `<meta http-equiv>` policy either — its
entire `<head>` is a charset meta, a viewport meta, a `<title>`, one module
`<script src>` and one stylesheet `<link>`. `electron/main.js` sets no
`onHeadersReceived` handler (`grep -n "onHeadersReceived" electron/main.js` →
no match). This matches `aria.fm-aku`'s description verbatim.

**The listener serves five surfaces from one Iris application.**
`cmd/aria-server/main.go:50` fixes `addr = "127.0.0.1:34115"` as a package
constant. `main.go:159-163` mounts the frontend at `/` — embedded via
`webui.Assets()` under `-tags production`, from `frontend/dist` on disk
otherwise. `main.go:167` mounts the image proxy at `/img` behind a 24h Iris
cache handler. `main.go:170-172` serves `/health`. `main.go:178-184` intercepts
`/ws` in a `WrapRouter` *above* the router, so the hub gets the raw
`http.ResponseWriter`. `main.go:190` reflectively wires `POST /api/<Method>`.

**The origin policy is mounted, and only on `/api` and `/ws`.**
`cmd/aria-server/main.go:297` applies `originGuard(addr)` to the `/api` party;
`internal/wshub/wshub.go:103` calls `localorigin.Allowed` before the upgrade,
with `websocket.AcceptOptions.OriginPatterns` pinned to the same list as
defence in depth. `/img`, `/health` and the static frontend are **not** behind
the guard — visible from `main.go:167-172`, which registers them on the root
application rather than inside the guarded party.

**`localorigin.Allowed` allows an absent `Origin` header.**
`internal/localorigin/localorigin.go:26-29`: an empty `Origin` returns `true`,
documented as "a non-browser client — curl, a health check, or the packaged
shell". A present origin must have a host matching an allowed host
case-insensitively (`:30-39`). This is a deliberate choice, not a defect, but it
means the probe suite must not treat "curl got a 200" as evidence the guard is
absent.

**Both guards are proven only in-process, by `httptest.ResponseRecorder`.**
`cmd/aria-server/main_test.go:46-51` drives `originGuard` with
`httptest.NewRequest` + `httptest.NewRecorder` against a hand-built party
(`:18-30`) rather than the real `registerAPI` wiring.
`internal/imgproxy/imgproxy_test.go:37-40` does the same for the proxy.
`internal/wshub/wshub_test.go` is 28 lines holding exactly one test
(`TestServeHTTPRejectsCrossOrigin`, `:14-27`), also recorder-based — so the
*accept* path, the 101 upgrade, has no test at all, consistent with the audit's
7.3% coverage figure for `internal/wshub`. None of these tests can catch an
unmounted guard, and none exercises a real socket.

**The image proxy's allowlist and its fallback behaviour.**
`internal/imgproxy/imgproxy.go:43` — `allowedHostSuffixes = []string{".scdn.co",
".spotifycdn.com"}`. `:80-87` requires a parseable `http(s)` URL with a non-empty
host, else 400 (the comment names `aria.fm-sh6`: a host-less target must not
reach the redirect and turn the proxy into an open redirect). `:88-93` — a
non-allowlisted host is **302-redirected to the original URL**, never fetched.
`:96-102` — an allowlisted host whose fetch fails is *also* 302-redirected. So
"refused" and "fetch failed" produce the same status line, and a probe that only
reads the status code cannot tell them apart. `:127-138` `hostAllowed` lowercases,
strips any port, and suffix-matches.

**The built bundle needs no `unsafe-eval` and no `unsafe-inline` for scripts.**
Against `frontend/dist/assets/index-meQX0wjt.js` (the bundle currently on disk,
built 2026-09-09):

```
$ grep -c "eval("        dist/assets/index-meQX0wjt.js   → 0
$ grep -c "new Function" dist/assets/index-meQX0wjt.js   → 0
$ grep -oE 'WebAssembly|new Worker|importScripts|createObjectURL|Blob\(' dist/assets/index-meQX0wjt.js | sort | uniq -c
(no output)
```

`frontend/dist/index.html` has no inline `<script>`; the entry is
`<script type="module" crossorigin src="/assets/index-meQX0wjt.js">`. All five
web fonts are self-hosted under `/assets/` — every `url()` in
`dist/assets/index-BjpPPaod.css` resolves to `/assets/*.woff2`, none to a remote
host. `script-src 'self'; font-src 'self'; worker-src 'none'` is therefore
satisfiable today with zero bundle changes.

**The bundle *does* create `<style>` elements at runtime — two sites.**

```
$ grep -oE 'createElement\(`style`\)' dist/assets/index-meQX0wjt.js | wc -l  → 2
```

Site one is React 19's style-resource machinery (`case 'stylesheet'` nearby),
reachable only when the app renders `<style>`/`<link>` with a `precedence` prop —
`grep -rn "precedence" frontend/src/` returns nothing, so it is dead at runtime
today. Site two is `react-style-singleton`, pulled in through
`@radix-ui/react-dialog` → `react-remove-scroll`; all three are present in
`frontend/node_modules`. Its source in the bundle reads
`if(typeof __webpack_nonce__<'u')return __webpack_nonce__` and, when that global
is undefined, appends an un-nonced `<style>` to the head. Vite defines no
`__webpack_nonce__`. **`style-src 'self'` will block that injection**, and it
fires on every dialog open (scroll-lock). This is the single largest obstacle to
a strict enforcing policy.

**Nothing else in the front end takes a CSP-relevant liberty.**
`grep -rnE "createObjectURL|new Worker|new Function|eval\(|dangerouslySetInnerHTML|innerHTML|WebAssembly|import\("` over `frontend/src`
returns one hit: a comment at `frontend/src/pages/PlaylistPage.tsx:327` noting
that the description "carries no injection risk, unlike assigning to innerHTML".
No `<iframe>`, `<audio>`, `<video>` or `new Audio(` anywhere in `frontend/src`
(audio is native, through librespot/oto). No runtime `<style>` injection, no
`insertRule`, no `adoptedStyleSheets` in the source.

**The only two network destinations the front end reaches are same-origin.**
`frontend/src/lib/rpc.ts:11` — `BASE` defaults to `""`, so `fetch` at `:33`
targets `/api/<method>` on the page origin. `frontend/src/lib/wsEvents.ts:63-71`
derives the socket URL from `window.location.host` when `BASE` is empty.
`connect-src 'self'` plus the explicit socket URL covers both. The four
`https://open.spotify.com` literals in `frontend/src` are link targets, not
fetches.

**Every image goes through `/img`, and the palette depends on it *not*
redirecting.** `frontend/src/lib/imageCache.ts:13-20` builds
`/img?u=<encoded cdn url>` for every cover; `:26-29` adds `&frost=1` for the
blurred hero. `frontend/src/lib/palette.ts:9-12` states the reason it works:
"Covers come from the same-origin Go image proxy (/img?u=...), so the canvas
node-vibrant draws into is NOT tainted — pixel reads succeed without any CORS
dance." So when `/img` falls back to a 302 (`imgproxy.go:91` or `:100`) the
image still paints but the palette extraction silently fails — a pre-existing
behaviour, independent of CSP, that `img-src` policy work must not be blamed for.

**Iris `UseRouter` is the correct mount point for a blanket header.**
`github.com/kataras/iris/v12 v12.2.11` (`go.mod:11`). Its doc comment at
`core/router/api_builder.go:1241-1252` (module cache) reads: "upserts one or
more handlers that will be fired right before the main router's request
handler … they will be executed ALWAYS against ALL children incoming requests …
It's one level higher than the `WrapRouter`." Registered on the root
application, it therefore covers `HandleDir`, `/img`, `/health`, `/api` and
404s. It does **not** cover `/ws`, which `main.go:178-184` diverts in a
`WrapRouter` before the router runs — correct, since CSP governs documents and
workers, not socket upgrades.

**The server tolerates a headless, credential-free environment.**
`internal/auth/auth.go:80-91` — an unavailable keyring is logged and the manager
starts signed out rather than failing (`log.Fatalf` fires only on an unexpected
load error, `:92-93`). `cmd/aria-server/main.go:121-131` nil-guards a failed
`librespot.Open` and a failed `audio.New`; `:140-144` nil-guards
`settings.NewStore`. A probe run in CI should therefore reach a listening
`/health`, though `go appInstance.Startup()` at `:196` is unbounded and
unverified in that environment (see *Could not verify*).

**CI gates compilation only.** `.gitlab-ci.yml:40-68` — the `check` job fetches
the cdylib, runs `bun install --frozen-lockfile && bun run build`,
`go test ./...`, two darwin cross-compiles, and `npm test` in `electron/`.
Nothing starts the server; nothing issues an HTTP request against it.

## Target state

Done looks like this, and each clause is meant to be disagreed with rather than
nodded at:

1. **The Go server is the single source of CSP truth.** The policy is written by
   one middleware in `cmd/aria-server`, derived from the same bind address the
   origin allowlist uses, and observable by any external client as a response
   header on `GET /`. The Electron shell adds no second policy and
   `frontend/index.html` gains no `<meta>` policy — two policies intersect
   rather than override, which turns any future violation into an archaeology
   problem, and a `<meta>` policy silently drops `frame-ancestors` and
   `report-uri`, the two directives most worth having here.

2. **Enforcing policy, no `unsafe-eval`, no `unsafe-inline` for scripts.** The
   shipped header is at least:
   `default-src 'none'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'none'; script-src 'self'; font-src 'self'; media-src 'none'; worker-src 'none'; connect-src 'self' ws://127.0.0.1:34115`.
   The evidence above says every one of those clauses is satisfiable by the
   current bundle without touching it.

3. **`style-src` reaches `'self'` plus at most a per-response nonce — never
   `'unsafe-inline'`.** The one runtime `<style>` injection has a named cause
   (`react-style-singleton` behind Radix's dialog scroll-lock) and two honest
   fixes: feed it a nonce, or stop using the scroll-lock that pulls it in.
   Shipping `'unsafe-inline'` instead is the relaxation C-6 explicitly forbids.

4. **`img-src` is as narrow as the measured redirect set allows, and the
   redirect behaviour that forces any widening is written down next to the
   directive.** Whatever it ends up as, it is chosen from a violation report,
   not from a guess about which avatar CDNs Spotify uses.

5. **A violation sink exists and is quiet.** `POST /csp-report` accepts a
   bounded body, logs it, and returns 204. In the enforcing steady state it
   should receive nothing; a report arriving after the flip is a regression
   signal, not noise.

6. **`scripts/probe-surface.sh` builds the server, starts it on a scratch
   loopback port, drives `cmd/surface-probe` against it, tears it down, and
   writes a transcript.** The transcript has one row per case — request line,
   `Origin` sent, status returned, expectation, PASS/FAIL — *including the cases
   expected to succeed*, plus the commit SHA, the server binary's sha256, and
   the sha256 of the served `index.html` and of every asset it references.

7. **`cmd/surface-probe` imports no `aria.fm` package.** It is a separate
   process speaking `net/http` to a socket. It never calls `localorigin.Allowed`
   or `imgproxy.hostAllowed`; that is what the existing unit tests already do,
   and it is precisely what would pass with the guard unmounted.

8. **The image-proxy allowlist is proven by absence of a fetch, not by a status
   code.** The probe stands up its own listener on a random port, asks the proxy
   to fetch it, and asserts both the 302 *and* that its listener recorded zero
   requests. A 302 alone proves nothing — the fetch-failure fallback at
   `imgproxy.go:100` emits the identical status.

9. **The probe fails the CI `check` job.** Not a script someone remembers to
   run. A non-zero exit that stops the pipeline, with the transcript kept as a
   job artifact.

10. **The enforcing-stage proof is taken against a `-tags production` binary.**
    Dev builds serve `frontend/dist` from the working directory; the shipped
    thing serves an embedded copy. The transcript records the served bundle hash
    so "we built it" is never mistaken for "it is being served".

## Work items

| ID | Title | Size | Owner | Depends on | Proof artifact | Verification method |
|---|---|---|---|---|---|---|
| w4-trust-boundary-01 | `cmd/surface-probe`: external live-listener probe, zero `aria.fm` imports | M | agent | — | `probe-surface.json` + rendered table, one row per case | Read the probe's import block: any `aria.fm/...` import fails review. Run it against a server with `originGuard` deliberately unmounted and confirm the origin cases go red. |
| w4-trust-boundary-02 | Loopback-only bind override (`ARIA_SERVER_ADDR`), allowlist derived from it | S | agent | — | Go test table for `resolveAddr`; probe transcript header showing the scratch port | Unit test rejects `0.0.0.0:34115`, `[::]:0`, `example.com:80`; accepts `127.0.0.1:0`, `[::1]:34199`. Probe run on the scratch port shows 403 for an `Origin` naming the *default* port. |
| w4-trust-boundary-03 | `scripts/probe-surface.sh`: build → start → wait `/health` → probe → tear down → write transcript | M | agent | 01, 02 | `artifacts/probe-surface-<sha>.{txt,json}` + sidecar log | Run twice back-to-back; second run must not find a stale listener. Kill the script mid-run (SIGINT) and confirm no orphaned `aria-server` remains. |
| w4-trust-boundary-04 | CSP violation sink: `POST /csp-report`, bounded body, 204, outside `/api` | S | agent | 02 | Handler unit test + a probe row POSTing a synthetic report | `curl` a 1 MiB body and confirm it is truncated, not buffered whole; confirm a `GET` to the route is refused; confirm the route is reachable with no `Origin` header (browsers send reports without one). |
| w4-trust-boundary-05 | Ship the strict candidate policy as `Content-Security-Policy-Report-Only` + `X-Content-Type-Options`, `Referrer-Policy` | M | agent | 04 | Probe rows asserting the exact header string on `/`, `/health`, `/api/*` and a 404 | External `curl -sI http://127.0.0.1:<port>/` shows the header verbatim. Probe asserts string equality, not substring. |
| w4-trust-boundary-06 | Violation-collection run: headless-Chromium route sweep + a signed-in session pass | M | agent (needs the user's go-ahead to launch) | 05 | `csp-violations-<date>.jsonl` from the sink, with the route walked per entry | Two independent passes must agree on the directive set. Any directive that appears in only one pass is reported as such, never merged silently. Requires the app to be launched — see *Risks*. |
| w4-trust-boundary-07 | Resolve `style-src` without relaxing it: nonce plumbing, or drop the scroll-lock that injects | M | agent | 06 | Before/after violation counts for `style-src`, plus a dialog-open recording | Open the command palette and the preferences modal with the policy enforcing; zero `style-src` reports and the scroll-lock still works. A green report with a broken dialog is a fail. |
| w4-trust-boundary-08 | Resolve `img-src` against the `/img` 302 fallback; document the redirect semantics next to the directive | S | agent | 06 | The measured host set from 06, and the final directive with its justification comment citing `aria.fm-aku` | Load an album page, an artist page and the account avatar with the policy enforcing; no `img-src` reports and no missing artwork. Confirm the shader backdrop still gets a palette (proxied bytes, not a redirect). |
| w4-trust-boundary-09 | Flip to enforcing; probe asserts the enforcing header on a `-tags production` binary | S | agent | 03, 07, 08 | Probe transcript from the production binary: enforcing header + served bundle hash | The transcript's bundle hash must equal `sha256` of `frontend/dist/index.html` from the same build. Re-run against a stale binary and confirm the hash mismatch is loud. |
| w4-trust-boundary-10 | Wire the probe suite into the CI `check` stage as a failing gate | M | agent | 03, 09 | A red pipeline on a deliberately broken guard; a green one on `main` | Push a branch with `api.Use(originGuard(addr))` commented out and confirm `check` fails on the origin rows, not on a compile error. Keep the transcript as a job artifact. |

No item in this workstream is human-owned. C-6 is agent-owned in the audit and
nothing here needs a signing key, a second machine, real mobile hardware, or
interactive OAuth consent. Item 06 needs the app running with a session that is
already signed in — that is a launch, not a grant, and the constraint on it is
the project rule that agents do not start aria.fm on their own initiative.

## Detail

### w4-trust-boundary-01 — `cmd/surface-probe`

**What changes.** A new `cmd/surface-probe` binary. It takes `-base
http://127.0.0.1:34199`, optional `-online` and `-out probe.json`, runs a fixed
case table against the live listener, prints a row per case, writes JSON, and
exits non-zero if any case fails.

The case table, grouped:

*Origin policy on `/api`* — `POST /api/GetVersion` with, in turn: no `Origin`
(expect 200), the server's own origin (200), `http://evil.example` (403),
`https://evil.example` (403), `http://127.0.0.1:9999` (403),
`http://localhost:<port>` (403 — the alias is deliberately not allowlisted, see
`localorigin_test.go:69`), the literal string `null` (403), and the malformed
`http://[::1` (403).

*Origin policy on `/ws`* — a real upgrade request (`Connection: Upgrade`,
`Upgrade: websocket`, `Sec-WebSocket-Version: 13`, a fresh random
`Sec-WebSocket-Key`) with no `Origin` (expect 101), the server's origin (101),
`http://evil.example` (403), `http://127.0.0.1:9999` (403). Go's `http.Client`
returns a 101 with `resp.Body` as an `io.ReadWriteCloser`, so this needs no
WebSocket library at all.

*Image-proxy allowlist* — `GET /img` with no `u` (400); `u=/etc/passwd` (400, no
scheme/host); `u=file:///etc/passwd` (400); `u=http://127.0.0.1:<probe-sink>/x.jpg`
(302 to that URL **and zero hits on the sink**); `u=https://i.scdn.co@127.0.0.1:<probe-sink>/x.jpg`
(userinfo trick — the real host is the sink; 302 and zero hits);
`u=https://i.scdn.co.evil.example/x.jpg` (suffix-match bypass attempt; 302 and,
since it never resolves, no fetch); `u=http://127.0.0.1:<server-port>/api/GetVersion`
(the proxy must not be usable to reach the server's own API; 302, not 200 JSON).
Under `-online` only: one real `https://i.scdn.co/...` URL expected to return
`200 image/*`.

*Headers* — the exact CSP header string on `GET /`, `GET /health`,
`POST /api/GetVersion` and `GET /does-not-exist`, plus `X-Content-Type-Options`
and `Referrer-Policy`.

*Bundle identity* — `GET /`, sha256 the body, parse out every `src`/`href` under
`/assets/`, `GET` each and sha256 it. Recorded, not asserted (the harness
compares against the build tree).

**Why.** C-6's verification clause is explicit: "Driven by an external HTTP
client, never by the app's own fetch layer — which sends the correct origin by
construction and would pass regardless." The existing tests
(`main_test.go:46-51`, `imgproxy_test.go:37-40`, `wshub_test.go:14-27`) are all
`httptest.ResponseRecorder` calls into a hand-assembled handler; they would pass
unchanged if `main.go:297` were deleted.

**Sharp edges.**

- `http.Client` follows redirects by default and **rewrites `Origin` on a
  cross-origin redirect**. Every request must go through a client with
  `CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }`,
  or the `/img` cases silently become tests of `evil.example`.
- A 302 from `/img` is ambiguous: `imgproxy.go:91` (host refused) and
  `imgproxy.go:100` (fetch failed) emit the same status and the same `Location`.
  Only the zero-hits assertion on the probe's own sink separates them. This is
  the single most important design choice in the probe.
- `POST /api/GetVersion` is chosen because it is read-only and needs no session.
  It must exist — confirm against `app.App`'s exported method set before
  hard-coding it, and fall back to any zero-argument getter if it does not.
- The probe must not import `aria.fm/...`. Enforce it in review, and consider a
  one-line grep assertion inside `scripts/probe-surface.sh` so the rule survives
  a future refactor that "helpfully" reuses `localorigin`.
- `Sec-WebSocket-Key` must be fresh per request; Go will not add it for a manual
  upgrade.

### w4-trust-boundary-02 — loopback-only bind override

**What changes.** `addr` becomes a package `var` initialised from
`ARIA_SERVER_ADDR`, defaulting to the current constant. A `resolveAddr` helper
validates that the host half is a loopback IP (or the literal `localhost`) and
refuses anything else with a fatal error.

**Why.** The probe harness must be able to bring up a server without fighting a
running aria.fm for `:34115`, and CI wants a port it can choose. Deriving the
origin allowlist from the same variable also means the probe's "wrong port"
case is a genuine negative rather than an accident of the default.

**Sharp edges.**

- `addr` is referenced by `cmd/aria-server/main_test.go:22` and `:38`. Keeping
  the identifier (`var addr = defaultAddr`, assigned in `main()`) keeps those
  tests compiling untouched — which matters, because standing constraint 4 says
  a test may never be adjusted to make a change pass.
- The validation is the point, not the override. An env var that accepts
  `0.0.0.0:34115` would convert the entire same-origin design into decoration,
  since `localorigin.Allowed` lets an `Origin`-less request through by design
  (`localorigin.go:26-29`) — remote clients would simply not send one.
- The Electron shell keeps its own `SERVER_PORT`/`SERVER_ORIGIN` constants
  (`electron/main.js:63`) and needs no change, because the default is unchanged.
  If the override is ever plumbed through the shell, `shell-guard.js`'s
  port-ownership check has to move with it — out of scope here, worth a note in
  the diff.

### w4-trust-boundary-03 — `scripts/probe-surface.sh`

**What changes.** A script that: records `git rev-parse HEAD`; builds the
frontend (`cd frontend && bun run build`) unless `--skip-frontend`; builds the
server (`go build` — with `-tags production` when `--production` is passed,
after staging `frontend/dist` into `internal/webui/dist` the way
`.gitlab-ci.yml:62` does); sha256s the binary; starts it with
`ARIA_SERVER_ADDR=127.0.0.1:34199`, stdout and stderr to a log; polls `/health`
with a deadline; runs `cmd/surface-probe`; captures the exit code; kills the
server in a `trap`; writes `artifacts/probe-surface-<sha>.txt` and `.json`;
exits with the probe's code.

**Why.** The transcript is the C-6 proof artifact, and a proof artifact that
requires someone to remember six commands is a proof artifact that will not
exist in three months.

**Sharp edges.**

- `trap 'kill ...' EXIT INT TERM` and a `wait`, or an interrupted run leaves a
  sidecar holding the port and the next run fails for the wrong reason.
- The watchdog at `main.go:71-82` is env-guarded on `watchdogEnv` and stays off
  here, so the server will *not* die when the script exits — the trap is the
  only thing stopping it.
- The `/health` poll must have a deadline and must dump the sidecar log on
  timeout. A silent hang here would be exactly the class of failure standing
  constraint 5 names.
- Production mode must `rm -rf internal/webui/dist && cp -r frontend/dist
  internal/webui/dist` before building, mirroring `.gitlab-ci.yml:62`, or the
  `go:embed all:dist` at `internal/webui/webui_embed.go:16` fails or — worse —
  embeds a stale copy.
- Choose one fixed scratch port (34199) rather than hunting for a free one: the
  `golang:1.26-trixie` CI image has no Python and no `nc` guaranteed, and a
  container has no competition for the port anyway.

### w4-trust-boundary-04 — the violation sink

**What changes.** `POST /csp-report` on the root application: read at most 64 KiB
via `io.LimitReader`, log one line, return 204. Registered outside `/api`.

**Why.** `report-uri` is the only way to learn what a candidate policy breaks
without breaking it. Report-only with no sink is a policy nobody reads.

**Sharp edges.**

- It must be outside `/api`. Browsers send CSP reports with no `Origin` header
  (or `Origin: null` in some cases) and with
  `Content-Type: application/csp-report`; putting it behind `originGuard` would
  work by accident today (absent `Origin` passes) and break the moment the guard
  is tightened.
- Report bodies contain document and blocked URIs. No aria.fm URL carries a
  token — `rpc.ts:33` puts arguments in the POST body, never the path — but the
  handler should log the report as-is and nothing more, so it never grows into a
  place credentials could land.
- `report-uri` is deprecated in favour of `Reporting-Endpoints` + `report-to`.
  Chromium — which is what Electron runs — still honours `report-uri`, and
  honours `report-to` in preference when both are present. Ship `report-uri`
  alone for the report-only stage; revisit only if reports fail to arrive.
- Drop `report-uri` entirely at the enforcing stage, or keep it and accept that
  a steady trickle means something is still wrong. Recommendation: keep it. A
  silent enforcing policy that is quietly breaking a rarely-used view is the
  failure mode this whole audit is about.

### w4-trust-boundary-05 — the report-only candidate policy

**What changes.** `cmd/aria-server/csp.go` holding `cspPolicy(host string)` and
a `securityHeaders(policy string, reportOnly bool)` Iris handler, registered
with `irisApp.UseRouter(...)` before the routes.

The candidate is deliberately stricter than the bundle is known to satisfy —
`style-src 'self'` and `img-src 'self'` are both expected to report. That is the
experiment, and report-only cannot break a page, so the strictest defensible
policy is the one that yields the most information.

**Why.** `aria.fm-aku` asks for report-only first. Doing it with a policy
pre-relaxed to whatever we guess the bundle needs would produce an empty report
and prove nothing.

**Sharp edges.**

- `UseRouter`, not `Use`. `Use` on the root party does not reliably cover
  `HandleDir` routes or 404s; `UseRouter` runs before routing
  (`api_builder.go:1241-1252`) and covers both. The probe asserting the header
  on `GET /does-not-exist` is what makes this claim testable rather than
  asserted.
- `/ws` never reaches it — `main.go:178-184` diverts before the router. Correct,
  and worth a comment so nobody "fixes" it later.
- `default-src 'none'` makes `worker-src`/`manifest-src` redundant. Keep them
  explicit anyway: the probe asserts the header by exact string, and an explicit
  list is easier to diff in a review than a fallback chain to reason about.
- `connect-src` names the socket explicitly (`ws://<host>`) as well as `'self'`.
  CSP3 says `'self'` matches `ws:` on the same host, but naming it removes a
  browser-version variable from a probe that has to be trusted.
- Build the policy from the resolved bind address, not from a literal. A
  hard-coded `ws://127.0.0.1:34115` would break every probe run on the scratch
  port and teach the next person that the socket rule is decorative.

### w4-trust-boundary-06 — the violation-collection run

**What changes.** No code. Two passes with report-only live, collecting from the
sink into `csp-violations-<date>.jsonl`:

*Pass A, breadth.* Headless Chromium against the server-served bundle, walking
every route the router defines, resizing, opening the command palette and the
preferences modal. Cheap, repeatable, and — for CSP specifically — a valid
signal, because Electron's renderer *is* Chromium. (The project's false-pass
history with desktop emulation is about mobile *rendering*; it does not transfer
to header enforcement, which is engine behaviour, not viewport behaviour. It
does still mean a headless pass is not a substitute for the session pass below.)

*Pass B, depth.* The packaged shell with a signed-in session: play a track, open
an album, an artist, a playlist, the lyrics view, the queue, preferences, and
the account avatar. These reach code paths and image hosts the headless pass
cannot.

**Why.** Every relaxation that survives into the enforcing policy has to point
at a line in this file.

**Sharp edges.**

- **This requires launching aria.fm.** Project rule: agents do not start it on
  their own initiative. This item is scheduled work that begins with the user
  saying go, not an agent deciding the moment has come.
- Directives that appear in only one pass must be reported as single-pass
  findings, not merged into the total. Two passes that disagree is information.
- The residual risk is honest and should be written into the item's close
  reason: code paths neither pass reaches will not report until a user hits
  them. That is what keeping `report-uri` after the flip buys.
- Do not treat a quiet report as a finished policy. A quiet report on a bundle
  hash that is not the one being shipped is worth nothing — record the served
  hash alongside the violation file.

### w4-trust-boundary-07 — resolving `style-src`

**What changes.** One of two, chosen on the evidence from 06.

*Option A — nonce.* Serve `index.html` through a small handler instead of
letting `HandleDir` serve it: generate 16 random bytes per response, substitute
a `__ARIA_CSP_NONCE__` placeholder in the HTML, emit `style-src 'self'
'nonce-<n>'`, and set `Cache-Control: no-store` on that one document. A nonced
inline `<script>` in `index.html` sets `window.__webpack_nonce__` before the
module entry loads, which is the global `react-style-singleton` already reads
(verified in the bundle: `if(typeof __webpack_nonce__<'u')return __webpack_nonce__`).

*Option B — remove the injector.* Replace or configure away Radix's scroll-lock
so `react-remove-scroll` is not pulled in, eliminating the `<style>` write
entirely and leaving `style-src 'self'` clean with no per-response machinery.

**Why.** C-6: "CSP must not be relaxed to make the existing bundle load — fix
the bundle." `'unsafe-inline'` in `style-src` is the relaxation that clause
exists to prevent.

**Sharp edges.**

- Option A adds a per-request HTML rewrite in front of a static-file route. The
  document is 392 bytes, so the cost is nothing, but the *routing* is fiddly:
  `HandleDir("/")` at `main.go:160-162` registers a wildcard, and a separate
  `Get("/")` will collide with it. Intercept in the `UseRouter` handler for
  exactly `/` and `/index.html` instead of adding a route.
- Option A also means the served `index.html` differs byte-for-byte per
  response, so the probe's bundle-hash check must hash the *asset* files (which
  are stable and content-addressed) rather than the document. Say this out loud
  in the probe, or the hash check becomes a permanent false failure.
- `__webpack_nonce__` is a `webpack` idiom being fed by a Vite build. It works
  because `react-style-singleton` reads a bare global, but it is a load-order
  dependency on a third-party implementation detail — pin the dependency and add
  a probe row (or a front-end test, once `w1-frontend-proof` lands a harness)
  that opens a dialog under the enforcing policy.
- Option B is the cleaner end state and the riskier change: scroll-lock is
  user-visible behaviour, and removing it to satisfy a header would be exactly
  the wrong trade. Only take B if the dialog behaves identically without it.
- React 19's own `<style precedence>` path is dead today (`grep -rn precedence
  frontend/src` → nothing) but would come back live the moment someone renders a
  `<style>` element. Note it next to the directive.
- `electron/preload.js:49-57` sets `strip.style.cssText` on a darwin-only drag
  strip. That is a CSSOM write, not a style attribute, and CSP does not govern
  it — but it is the kind of thing that looks like a violation in a report and
  is worth ruling out before chasing it.

### w4-trust-boundary-08 — resolving `img-src`

**What changes.** Set `img-src` to the measured set. The starting hypothesis is
`'self'` plus `https://*.scdn.co https://*.spotifycdn.com`, with the open
question being whether the CSP check applies to the *target* of the 302 that
`imgproxy.go:91`/`:100` issues.

**Why.** Every cover in the app is `<img src="/img?u=...">`
(`imageCache.ts:13-20`), which is `'self'`. The whole question is the redirect,
and it can only be answered by watching the report — which is why this item
depends on 06 rather than guessing now.

**Sharp edges.**

- If redirect targets *are* checked, non-Spotify avatars (which
  `imgproxy.go:89-92` explicitly redirects) will report, and the choice is
  between widening to `https:` for images or letting those avatars break. Prefer
  widening: with `script-src 'self'` holding and no `innerHTML` anywhere in
  `frontend/src`, a permissive `img-src` is a small lever.
- Do not "fix" this by making the proxy stop redirecting. The comment at
  `imgproxy.go:7-10` — "it never makes an image fail that would otherwise have
  loaded" — is a deliberate property, and trading it for a tidier header is a
  regression dressed as hardening.
- `palette.ts:9-12` depends on the proxy serving bytes rather than redirecting.
  A `img-src` change cannot break the palette (it was already broken on the
  redirect path) but the two get confused easily; the acceptance check for this
  item should look at the shader backdrop specifically.
- `/img` is an open redirector for any `http(s)` URL with a host
  (`imgproxy.go:88-93`). Not SSRF — nothing is fetched — but it is a genuine
  loose end on this surface. See *Risks and open questions*; it is deliberately
  not folded into this item.

### w4-trust-boundary-09 — the flip

**What changes.** `Content-Security-Policy-Report-Only` becomes
`Content-Security-Policy`. The probe's expected header string changes with it.
The proof run is taken against a `-tags production` binary.

**Sharp edges.**

- The probe must assert the header **name**, not just the value. A flip that
  edits the value and forgets the name is exactly the silent no-op standing
  constraint 5 is about, and it is one character away from being invisible.
- Production only. A dev build serves `frontend/dist` from the working directory
  (`webui_disk.go:20-23`); the shipped artifact serves an embedded copy
  (`webui_embed.go:16-29`). The transcript's asset hashes are what tie the
  result to a build.
- Keep the report sink after the flip. A post-flip report is the first sign a
  view nobody walked in item 06 is now broken.

### w4-trust-boundary-10 — the CI gate

**What changes.** `.gitlab-ci.yml` `check` job gains a probe step after
`go test ./...` and the frontend build, plus an `artifacts:` block keeping the
transcript on both success and failure.

**Sharp edges.**

- Run it **before** the darwin cross-compile block at `.gitlab-ci.yml:62-65`,
  which overwrites `internal/webui/dist` and touches a placeholder dylib. Probing
  after that stages a build the job has deliberately corrupted for cross-compile
  purposes.
- `go appInstance.Startup()` (`main.go:196`) runs in CI with no keyring and no
  session. `internal/auth/auth.go:80-91` says an unavailable keyring is survivable,
  and `main.go:121-144` nil-guards librespot, audio and settings — but whether
  `Startup` completes quietly in that environment is unverified. Mitigation, in
  order of preference: bounded `/health` wait with the sidecar log dumped on
  timeout; if that proves flaky, an env-gated skip of `Startup` for probe runs,
  which is itself a change that needs justifying rather than sneaking in.
- Use `-online=false` in CI. The one real-CDN case is not the security-relevant
  one, and making the pipeline depend on `i.scdn.co` trades a real gate for a
  flaky one.
- Fail the job, do not warn. A probe suite that prints red and exits 0 is the
  43%-bare-"Closed" pattern in a new costume.

## Proposed diffs

All four are untested sketches — no file in this repository was modified for
this plan. Line context is from `main @ 50be837`.

### 1. `cmd/aria-server/csp.go` (new)

```diff
--- /dev/null
+++ b/cmd/aria-server/csp.go
@@
+// Content-Security-Policy and the other trust-boundary response headers for
+// the local surface (aria.fm-aku).
+//
+// The policy lives here, in the process that serves the document, rather than
+// in the Electron shell: one source of truth, observable as a response header
+// by an external probe, and identical for the packaged shell and for a browser
+// pointed at the same port. A <meta> policy cannot carry frame-ancestors or
+// report-uri; a second policy set by the shell would intersect with this one,
+// leaving two policies both enforced and neither obvious.
+package main
+
+import (
+	"io"
+	"log"
+	"net/http"
+	"strings"
+
+	"github.com/kataras/iris/v12"
+)
+
+// cspReportRoute is where the browser POSTs violation reports during the
+// report-only stage. Deliberately outside /api: it is not an App method, it
+// changes no state, and browsers send reports with no Origin for originGuard
+// to match.
+const cspReportRoute = "/csp-report"
+
+// maxCSPReportBytes caps one violation report body.
+const maxCSPReportBytes = 64 << 10
+
+// cspPolicy builds the policy for a server bound to host (host:port).
+//
+// Stage 1 of aria.fm-aku ships this verbatim in report-only, and it is
+// deliberately stricter than the current bundle is known to satisfy:
+// report-only cannot break a page, so the strictest defensible policy is the
+// one that produces the most informative report. style-src and img-src are
+// both expected to report; every relaxation that survives to the enforcing
+// stage must be justified by a report, not by a guess.
+func cspPolicy(host string) string {
+	return strings.Join([]string{
+		"default-src 'none'",
+		"base-uri 'none'",
+		"object-src 'none'",
+		"frame-ancestors 'none'",
+		"form-action 'none'",
+		"script-src 'self'",
+		"style-src 'self'",
+		"img-src 'self'",
+		"font-src 'self'",
+		"media-src 'none'",
+		"worker-src 'none'",
+		"manifest-src 'none'",
+		// 'self' matches ws: on the same host under CSP3, but naming the
+		// socket explicitly removes a browser-version variable from a probe
+		// that has to be trusted. Derived from the bind address so a probe run
+		// on a scratch port still describes its own socket.
+		"connect-src 'self' ws://" + host,
+		"report-uri " + cspReportRoute,
+	}, "; ")
+}
+
+// securityHeaders writes the trust-boundary headers on every response.
+//
+// Registered with UseRouter (not Use) so it runs before routing and therefore
+// covers the embedded frontend, /img, /health, /api and 404s alike. /ws is
+// diverted by WrapRouter above the router and never reaches here — correct,
+// since CSP governs documents and workers, not socket upgrades.
+func securityHeaders(policy string, reportOnly bool) iris.Handler {
+	name := "Content-Security-Policy"
+	if reportOnly {
+		name = "Content-Security-Policy-Report-Only"
+	}
+	return func(ctx iris.Context) {
+		h := ctx.ResponseWriter().Header()
+		h.Set(name, policy)
+		h.Set("X-Content-Type-Options", "nosniff")
+		h.Set("Referrer-Policy", "no-referrer")
+		ctx.Next()
+	}
+}
+
+// cspReportHandler accepts a violation report and does nothing but log it.
+// Bounded: a report is a few hundred bytes, and an unbounded read here would
+// be a trivial way for a local page to make the sidecar eat memory.
+func cspReportHandler(ctx iris.Context) {
+	if ctx.Method() != http.MethodPost {
+		ctx.StatusCode(iris.StatusMethodNotAllowed)
+		return
+	}
+	body, err := io.ReadAll(io.LimitReader(ctx.Request().Body, maxCSPReportBytes))
+	if err != nil {
+		ctx.StatusCode(iris.StatusBadRequest)
+		return
+	}
+	log.Printf("csp-report: %s", strings.TrimSpace(string(body)))
+	ctx.StatusCode(iris.StatusNoContent)
+}
```

### 2. `cmd/aria-server/main.go` — bind override and header wiring

```diff
@@
-// addr is the fixed loopback bind address. The Electron shell will load
-// http://127.0.0.1:34115.
-const addr = "127.0.0.1:34115"
+// defaultAddr is the loopback bind address the Electron shell loads
+// (electron/main.js SERVER_ORIGIN).
+const defaultAddr = "127.0.0.1:34115"
+
+// addrEnv lets a probe run bring the server up on a scratch port instead of
+// fighting a running aria.fm for :34115 (aria.fm-aku). Loopback only: the
+// same-origin policy assumes no remote client can reach the listener at all —
+// localorigin.Allowed lets an Origin-less request through by design, and a
+// remote client simply would not send one — so a non-loopback host is refused
+// rather than honoured.
+const addrEnv = "ARIA_SERVER_ADDR"
+
+// addr is the resolved bind address. A var, not a const, so a probe can move
+// it; the origin allowlist and the CSP socket rule are both derived from it,
+// so they cannot drift apart.
+var addr = defaultAddr
+
+// resolveAddr validates an ARIA_SERVER_ADDR override. An empty value keeps the
+// default.
+func resolveAddr(v string) (string, error) {
+	if v == "" {
+		return defaultAddr, nil
+	}
+	host, port, err := net.SplitHostPort(v)
+	if err != nil {
+		return "", fmt.Errorf("%s=%q: %w", addrEnv, v, err)
+	}
+	if host == "localhost" {
+		return net.JoinHostPort(host, port), nil
+	}
+	ip := net.ParseIP(host)
+	if ip == nil || !ip.IsLoopback() {
+		return "", fmt.Errorf("%s=%q: host must be loopback", addrEnv, v)
+	}
+	return net.JoinHostPort(host, port), nil
+}
@@ func main() {
 	setupLogging()
 
 	startedAt := time.Now()
+
+	if a, err := resolveAddr(os.Getenv(addrEnv)); err != nil {
+		log.Fatalf("aria-server: %v", err)
+	} else {
+		addr = a
+	}
@@
 	// --- Iris app + routes. ---
 	irisApp := iris.New()
 
+	// Trust-boundary response headers (aria.fm-aku). UseRouter runs before the
+	// router, so this covers the frontend, /img, /health, /api and 404s.
+	// Report-only for now — flip the flag once the violation report from a
+	// full session walk is clean.
+	irisApp.UseRouter(securityHeaders(cspPolicy(addr), true))
+	irisApp.Post(cspReportRoute, cspReportHandler)
+
 	// Frontend at "/". Production builds serve the dist embedded into the
```

`net` and `fmt` join the import block. `addr` stays a package-level identifier,
so `cmd/aria-server/main_test.go:22` and `:38` keep compiling unchanged.

### 3. `scripts/probe-surface.sh` (new)

```diff
--- /dev/null
+++ b/scripts/probe-surface.sh
@@
+#!/usr/bin/env bash
+# Local-surface probe run (aria.fm-aku, contract C-6).
+#
+# Builds the server, starts it on a scratch loopback port, drives
+# cmd/surface-probe against the live listener from a separate process, tears it
+# down, and writes a transcript. The transcript — not this script's exit line —
+# is the proof artifact.
+#
+#   scripts/probe-surface.sh [--production] [--skip-frontend] [--online]
+set -euo pipefail
+
+ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
+cd "$ROOT"
+
+PORT="${PROBE_PORT:-34199}"
+BASE="http://127.0.0.1:${PORT}"
+SHA="$(git rev-parse --short HEAD)"
+OUT="$ROOT/artifacts"; mkdir -p "$OUT"
+LOG="$OUT/probe-surface-$SHA.server.log"
+PROD=0; SKIP_FE=0; ONLINE=0
+for a in "$@"; do case "$a" in
+  --production) PROD=1 ;; --skip-frontend) SKIP_FE=1 ;; --online) ONLINE=1 ;;
+  *) echo "unknown flag: $a" >&2; exit 2 ;;
+esac; done
+
+# The probe must prove the guards from outside. Importing the packages under
+# test would re-run what the unit tests already cover and would pass with the
+# guard unmounted, which is the exact failure C-6 exists to catch.
+if grep -q 'aria\.fm/' cmd/surface-probe/*.go; then
+  echo "surface-probe imports an aria.fm package — it must not" >&2; exit 2
+fi
+
+[ "$SKIP_FE" = 1 ] || (cd frontend && bun run build)
+
+BIN="$ROOT/build/bin/aria-server-probe"
+if [ "$PROD" = 1 ]; then
+  rm -rf internal/webui/dist && cp -rf frontend/dist internal/webui/dist
+  go build -tags production -o "$BIN" ./cmd/aria-server
+else
+  go build -o "$BIN" ./cmd/aria-server
+fi
+
+cleanup() { [ -n "${PID:-}" ] && kill "$PID" 2>/dev/null || true; }
+trap cleanup EXIT INT TERM
+
+ARIA_SERVER_ADDR="127.0.0.1:${PORT}" "$BIN" >"$LOG" 2>&1 &
+PID=$!
+
+for _ in $(seq 1 60); do
+  curl -fsS "$BASE/health" >/dev/null 2>&1 && break
+  sleep 0.5
+done
+if ! curl -fsS "$BASE/health" >/dev/null 2>&1; then
+  echo "server never became healthy on $BASE — log follows" >&2
+  cat "$LOG" >&2
+  exit 1
+fi
+
+go run ./cmd/surface-probe \
+  -base "$BASE" \
+  -online="$([ "$ONLINE" = 1 ] && echo true || echo false)" \
+  -out "$OUT/probe-surface-$SHA.json" \
+  | tee "$OUT/probe-surface-$SHA.txt"
+exit "${PIPESTATUS[0]}"
```

### 4. `.gitlab-ci.yml` — the gate

```diff
@@ check:
     - go test ./...
+    # Local-surface probe (aria.fm-aku, contract C-6): starts the server and
+    # drives it from a separate process. -online=false — the one real-CDN case
+    # is not the security-relevant one, and depending on i.scdn.co would trade
+    # a gate for a flake. Runs BEFORE the darwin block below, which overwrites
+    # internal/webui/dist and stages a placeholder dylib.
+    - scripts/probe-surface.sh --skip-frontend
     # darwin compile gates (aria.fm-tkl): purego is cgo-free, so both mac
@@
     - (cd electron && npm ci && npm test)
+  artifacts:
+    when: always
+    paths:
+      - artifacts/probe-surface-*.txt
+      - artifacts/probe-surface-*.json
+      - artifacts/probe-surface-*.server.log
```

`cmd/surface-probe/main.go` is not sketched here — its case table is specified
in *Detail* above, and a half-written probe in a planning document is more
likely to be copied than read.

## Risks and open questions

**Whether CSP checks the target of the `/img` 302 is the pivot of this whole
workstream, and I did not resolve it.** CSP3 skips *path* matching after a
redirect; whether host matching still applies to the redirect target for
`img-src` determines whether `img-src 'self'` is sufficient or whether the
policy has to widen to cover every host `imgproxy.go:91` can bounce to. I did
not run a browser to settle it, and I am not willing to assert it from memory.
This is exactly what the report-only stage is for, and item 08 depends on item
06 for that reason.

**`'unsafe-inline'` in `style-src` is the path of least resistance and would
quietly void the contract.** The moment item 07 gets hard — and it will, because
`react-style-singleton` sits three dependencies deep behind a UI component
nobody wants to change — the tempting move is one extra token in a header
string. C-6 forbids it in as many words. If it ends up being the right call
anyway, it needs to be an explicit, argued waiver on the bead, not a diff that
slips through as a fix.

**`/img` is an open redirector.** `imgproxy.go:88-93` will 302 any parseable
`http(s)` URL with a host, including back into the server's own API surface. It
is not SSRF (nothing is fetched) and the property it buys is deliberate
(`imgproxy.go:7-10`), so I have not proposed changing it — but it is a real loose
end on this exact surface, and the probe will document the behaviour whether or
not anyone acts on it. Worth its own bead rather than being folded into a CSP
item.

**The probe's port choice can collide with a real instance.** Item 02 exists to
prevent that, but if the override is rejected for widening the bind surface,
the probe has to run against `:34115` — which means it cannot run while the app
is open, and it will occasionally produce confusing results on a developer
machine. The loopback validation is what makes the override defensible; drop the
validation and the objection becomes correct.

**Whether `go appInstance.Startup()` is quiet in CI is unverified.** It runs
unbounded on a goroutine (`main.go:196`) against no keyring and no session. The
surrounding nil-guards suggest it will not fatal, but "suggests" is the word the
audit exists to delete. Item 10 carries a bounded wait and a log dump for
exactly this.

**Report-only completeness is bounded by what someone walks.** Items 06's two
passes will not reach every view. Keeping `report-uri` after the flip is the
mitigation, and the honest framing is: the enforcing policy is proven for the
paths that were walked and provisional for the rest.

**Chromium is the only engine this is proven against.** The renderer is Electron
(`electron/main.js:687` loads `SERVER_ORIGIN` into a `BrowserWindow`), so
Chromium is the engine that matters — but `internal/webui`'s comments and
`imageCache.ts:33-34`'s WebKitGTK fallback show the codebase still remembers a
WebKit path. If a Wails/WebKit renderer ever comes back, `connect-src 'self'`
covering `ws:` is the first thing to re-check.

**Open question for the user: keep `report-uri` in the enforcing policy?** It
costs a route and a log line and buys a regression signal. My recommendation is
keep it. It is a decision worth making deliberately rather than inheriting.

## Could not verify

- **Whether an `img-src` source list is matched against the target of a 302.**
  Asserted nowhere in this plan; it is the open question above and the reason
  items 07 and 08 depend on a measured report.
- **Whether `connect-src 'self'` covers `ws://` in the Chromium version Electron
  ships here.** I did not check the Electron version or test it. The proposed
  policy names the socket explicitly so the answer does not matter, but I have
  not proven the explicit form is unnecessary either.
- **Whether Chromium still honours `report-uri` in the version in use.** Stated
  from general knowledge of the deprecation, not from a version check or a live
  report. If reports do not arrive during item 06, this is the first thing to
  suspect.
- **Whether `POST /api/GetVersion` exists and takes zero arguments.** I inferred
  it from `main.go:17-18` naming `getVersion` as a wired proof endpoint and from
  the reflective registration at `main.go:292-307`; I did not enumerate `app.App`'s
  exported methods. The probe must confirm before hard-coding it.
- **Whether Iris's `icache.Handler` on `/img` (`main.go:167`) replays or
  suppresses headers set by a `UseRouter` handler.** Irrelevant for CSP — the
  browser ignores CSP on an image response — but it would affect
  `X-Content-Type-Options` on that route, and I did not read the cache
  middleware.
- **Whether `HandleDir` sets its own `Cache-Control` that would fight the
  `no-store` that Option A of item 07 needs on `index.html`.** Not read.
- **Whether the server starts cleanly in the `golang:1.26-trixie` CI container.**
  Reasoned from the nil-guards at `main.go:121-144` and the keyring branch at
  `internal/auth/auth.go:80-91`. Never executed — I did not launch the server,
  per the instruction for this planning pass.
- **Whether `react-style-singleton`'s `__webpack_nonce__` read happens after a
  global set by an inline script in `index.html`.** The read is in the bundle
  and the global is a plain lookup, so the ordering ought to hold, but I did not
  trace the module-evaluation order.
- **Everything about the runtime behaviour of the proposed diffs.** None were
  applied, none were compiled, none were run. They are sketches with the sharp
  edges named, not patches ready to land.
- **The current bundle hashes are from `frontend/dist` as it sits on disk
  (`index-meQX0wjt.js`, built 2026-09-09), not from a fresh build.** Every
  bundle-content claim in *Current state* describes that artifact. A rebuild
  will change the filenames; it should not change the conclusions, but it has
  not been re-run.
