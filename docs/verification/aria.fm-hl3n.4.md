# aria.fm-hl3n.4 — Sanitize provider content and URLs

**Date:** 2026-10-02

## Acceptance

> Hostile mock content (javascript: URLs, HTML/script in every string field,
> artwork on private or rebinding hosts) is rendered inert and refused by the
> proxy (tests shown failing first).

Two parts: the SDK host (what a provider's responses and fetches may
contain) and aria.fm's Electron shell (what links may do).

## Part A — SDK (cmdly/aria.fm-sdk `a05146b`)

- **Every URL field declares its kind** (`url_kind` field option):
  - artwork and sign-in: https on a declared domain;
  - link: https;
  - host: written by the host, never accepted from a provider.

  `TestEveryURLFieldDeclaresItsKind` fails on any `url` / `*_url` string
  field without one.
- **`host.SanitizeResponse`** clears URLs that break their kind's rules and
  reports their field paths:
  - non-https, credentials in the URL, IP literals, localhost,
    scheme-relative, `javascript:`, `data:`, `file:`, and undeclared hosts
    for artwork and sign-in;
  - a cleared URL renders as nothing, and the rest of the response is kept.

  It also strips control and bidirectional-override characters from text.
  Markup stays literal text: the UI renders text, never HTML (audited: no
  `dangerouslySetInnerHTML` or `innerHTML` sinks in `frontend/src`, and a
  strict CSP).
  - Every URL field in every message type: all round-trip fixtures' URLs
    are cleared (`TestSanitizeReachesEveryURLField`).
- **`host.NewSafeTransport`**, for everything the host fetches on a
  provider's behalf:
  - https only, to declared domains, re-checked on every request including
    redirect hops;
  - every resolved address must be public (`CheckIP`: loopback, private,
    link-local, carrier-grade NAT, unspecified, multicast, reserved,
    benchmarking and IPv4-mapped forms all refused);
  - it connects to the exact address checked, so a name can't resolve
    differently between check and connect;
  - environment proxies are ignored.

**Shown failing:**
- **Against stubs:** all seven tests failed.
- **Four injected bugs, each caught by assertion:**
  - a URL field losing its kind: an `http:` link survived;
  - private ranges allowed: "10.0.0.1 should be refused";
  - dialing the name instead of the checked address: "want one dial to the
    checked address 151.101.1.1:443, got [cdn.example.org:443]";
  - only the first resolved address checked: the mixed public/private host
    got through.
- **One invalid attempt discarded:** the first dial-by-name injection failed
  to *compile* (an unused variable). That is not evidence, so it was redone
  so it compiled.

## Part B — aria.fm Electron shell

**The gap.** The shell had no window-open or navigation handler:
- The UI renders `target="_blank"` links (Preferences: releases, repo,
  privacy; What's New: a changelog URL from release metadata).
- Electron's default turns those into new **app windows that inherit the
  preload bridge**.
- In-window navigation could replace the UI with a remote page.

**The fix** (`electron/navigation.js`, wired in `main.js` for every web
contents via `web-contents-created`):
- A new-window request never creates a window: https (no credentials, not
  localhost, not an IP literal) goes to the system browser, and anything else
  is refused and logged.
- `will-navigate` and `will-redirect` cancel anything off the sidecar's
  origin, handing an https target to the system browser instead.

**Shown failing first**, in the real Electron shell under Xvfb (new spec
"links never open app windows or navigate the app away";
`shell.openExternal` is replaced with a recorder so no browser opens):
- **Before the fix:** "a link opened an app window — Expected: 1, Received:
  3". Three `window.open` calls created two new app windows.
- **The navigation guard alone removed:** "the app window navigated away from
  aria.fm — Received: https://example.org".
- **With the fix:** all 6 shell specs pass, and only the https link reached
  the system browser.

Electron unit tests (`navigation.test.js`): 56/56 across the shell suite.

## What this doesn't cover yet

aria.fm's own image proxy still uses its hard-coded allowlist until the
Providers SDK migration replaces it with `host.NewSafeTransport` and the
manifest's declared domains (aria.fm-lf48.3, M2). That is noted on M2.
