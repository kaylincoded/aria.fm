# What this harness proves, and what it does not

Three tiers, each with a different blind spot. Read the boundaries before
citing a green run as evidence of anything.

| tier | runs | proves | cannot prove |
|---|---|---|---|
| unit (`src/**/*.test.ts`, vitest) | `bun run test:unit` | pure logic, against the repo's real vite alias resolution | anything about rendering, the backend, or the shell |
| browser (`e2e/`, Playwright) | `bun run test:e2e` | the **built bundle** rendering and behaving, against fixture `/api` and `/ws` | that the Go side ever sends those frames |
| shell (`e2e-shell/`, Playwright + Electron) | `bun run test:shell` | the real Electron shell: sidecar spawn, loadURL, preload bridge, shutdown | the packaged build's health gate (see below) |

## Desktop Chromium only. This harness makes no mobile claim.

Every spec here runs in **desktop Chromium at a desktop viewport**. Nothing in
this directory says anything about how aria.fm renders on a phone, a tablet, or
in Safari — and a green pipeline must never be read as saying so.

That is not pedantry about coverage. It is a recorded failure on this project:
Chromium's mobile emulation has already produced a **false pass** here, for
layout that was broken on real iOS. There is no WebKit on the machine this is
developed on. A device descriptor is a viewport size and a user-agent string;
it is not a device, not a rendering engine, and not a touch stack.

So the only real mobile check on this project is a human opening the app on a
real phone, and the only honest place for that result is a note on an issue
written by the person who held the phone.

`scripts/check-frontend-contract.sh` fails if a spec sets a mobile viewport or
a device descriptor, because the failure mode here is quiet and one line long:
Playwright makes `test.use({ ...devices['iPhone 15'] })` trivial to add, and
from then on the suite claims device coverage it cannot support. If you have a
genuine reason to emulate a narrow viewport — a responsive *layout* assertion
that does not pretend to be a device — say so explicitly in the spec and expect
to justify it in review.

## What the shell tier cannot assert

The unpackaged shell is deliberately permissive: when `/health` never answers
it waits out the timeout and loads anyway, because a dev build has to tolerate
a hand-started server. Deleting `/health` from the fixture sidecar leaves the
whole shell suite **green**, 15 seconds slower and otherwise identical — this
was measured, not assumed.

The health gate is real for **packaged** builds, where `decideLoad` refuses to
load a listener it does not own. That refusal is covered by
`electron/shell-guard.test.js`, not here.

## The browser tier tests `dist/`, not `src/`

`vite preview` serves `frontend/dist`. **A source edit is invisible to this
tier until `bun run build` runs**, and nothing warns you: the suite goes green
against the previous bundle at full speed.

This is not hypothetical. While red-proving a new spec in this directory, a
mutation that reintroduced the exact bug the spec guards was reported as
**3 passed** — the mutated `App.tsx` had never been built. Rebuilt, the same
mutation failed exactly one test. So a green run against unbuilt source is
worse than no run: it is a false green that reads as proof.

It bites hardest when RED-PROVING. `bun run build` runs `tsc && vite build`, so
a mutation that does not type-check leaves `dist/` untouched and the suite
passes — which reads as "the test does not catch this" when the truth is "the
test never saw it". Watch the build output rather than discarding it, and
prefer a mutation that compiles: `xs.slice(0, 0).map(...)` over
`{false && xs.length ? ...}`.

Always `bun run build` before citing a browser-tier result, and be suspicious
of a suite that passes immediately after a change you expected it to catch.
`scripts/verify-served-bundle.sh` answers the same question for a running
server (`docs/verification/served-bundle-hash.md`).

CI is not exposed to this: `.gitlab-ci.yml` builds the frontend immediately
before `test:e2e`, and `frontend/dist` is gitignored, so the runner can only
ever test what it just built. The trap is local-only, which is also why it is
easy to miss — it fails on the machine where you are looking, not in the
pipeline.

## Fixtures are shaped after `pkg/types`, deliberately

A fixture with invented field names does not fail — it renders zeroes, or an
error state, and reads as a working app with nothing in it. Two real examples
from this repo: `GetSettings` without its `cache` key made the Preferences
Cache panel throw rather than render, and a `GetCacheStats` with guessed field
names showed an empty cache that looked entirely plausible.

When adding a handler, copy the shape from `pkg/types` or `frontend/src/types`,
not from what the spec happens to need.

## The mutation sentinel

`scripts/mutation-sentinel.sh` breaks one line of source per tier and records
which spec notices. A surviving mutation is a finding, not a script failure —
but it is not automatically a coverage hole either: some mutations are
*equivalent* and cannot change observable behaviour. The script documents one
such case it rejected. Run it deliberately, read the transcript, and do not
weaken a mutation until it is caught.
