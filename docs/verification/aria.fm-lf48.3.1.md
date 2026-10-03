# aria.fm-lf48.3.1 — M2a: image hosts and MPRIS schemes from providers

The first M2 sub-phase. The user split M2 into sub-phases, each merged on its
own, with protojson and generated TS for the type clusters that follow.

## What was claimed

- **The image proxy fetches only from the providers' declared domains.**
  - The domains come from the network domains the registered providers
    declare (`providers.declaredDomains()`). That is the same rule the SDK
    applies to every artwork URL a provider returns.
  - Before, the proxy used two hosts hard-coded for one service.
- **Fetches go through `host.NewSafeTransport`** (hl3n.4): https only,
  declared domains only, public addresses only, and the connection is made
  to the checked address with no proxies.
- **The CSP's `img-src` takes the proxy's own sources**
  (`imgproxy.Service.CSPSources`), so the two still can't drift
  (aria.fm-9mnj).
  - The served policy now names every declared Spotify domain:
    `https://api.spotify.com https://accounts.spotify.com https://spotify.com
    https://*.spotify.com https://scdn.co https://*.scdn.co
    https://spotifycdn.com https://*.spotifycdn.com`.
  - That is wider than before, which named the two CDNs only. It is the
    SDK's artwork rule, for images only.
- **MPRIS advertises no URI schemes.** `OpenUri` has no callback wired, so
  advertising `spotify` promised something aria.fm doesn't do.
- **Share links moved to the type clusters.** They arrive as `ShareLink` on
  SDK entities, and `spotifyURL.ts` retires with the last cluster
  (lf48.3.5).

## Phase gate

**(1) Endpoint golden: unchanged.**

**(2) Probe parity: matches M0d row for row.** All 33 rows match at
`087876b`.

**(3) Test suites: all pass.**

- `go test ./...` passes.
- `bun run typecheck` is clean, and `bun run test:unit` passes 237/237.
- The frontend contract check passes.
- Coverage passes (16 floored packages).

**(4) Boundary count: 1689 → 1669, floor lowered.** Counted on the committed
tree.

**(5) Perf gate: passed, on the evidence below.**

1. **7 samples per side: INCONCLUSIVE.** Cold first audio was +11.4%
   (p 0.45) and warm library +12.1% (p 0.13).
2. **15 samples: REGRESSION on warm search**, +14.1% (p 0.013). Everything
   else was ok, including the two that had been inconclusive.
3. **15 samples again: warm search +11.6% (p 0.004), reproduced.** Cold
   first audio was inconclusive. This run also needed 13 stale-device
   retries (aria.fm-kb8g).
4. **Splitting each call into Spotify's time and ours.**
   `aria.fm-lf48.3.1-search-ab.py` ran 6 alternating rounds of 10 warm
   searches per build. It read each call's Spotify request time from the
   server's own `webapi:` log line and subtracted it from the client time.

| 60 warm searches | total | Spotify's time | aria.fm's own overhead |
|---|---:|---:|---:|
| develop `77b8e18` | 603.9 ms | 592.0 ms | 11.2 ms |
| M2a `087876b` | 618.5 ms | 607.0 ms | 11.5 ms |

M2a adds 0.3 ms on the search path. The flagged difference is Spotify's
response time, which interleaving didn't cancel in those two runs. Nothing
in M2a is on the search path: the image proxy, MPRIS, and a CSP string built
per request.

With the user, gate 5 was passed on this evidence. The gate itself is being
fixed before M2b (aria.fm-lf48.17):

- it should measure aria.fm's own overhead, which is what D12 is about,
  rather than round trips that are about 98% upstream;
- it should correct for testing six metrics at p < 0.05 each.

**(6) Human verification: passed.** The user checked the epic build on
their real account on 2026-10-02:

- cover art loads on Library (all tabs), Search, album, artist and playlist
  pages;
- the now-playing frost backdrop shows;
- the desktop media controls show the track and its art, and play, pause
  and next work from them;
- no `csp-report:` lines appeared in the server output after browsing. The
  server logs every violation the browser reports there, since devtools
  aren't reachable in the shell.

## Failing first, by assertion

- **Plain HTTP client in `imgproxy.New`:** `TestNewFetchesOnlyThroughTheSafeTransport`
  failed. An http URL, an undeclared host and an IP literal all went to DNS
  or a connect, instead of being refused.
- **A scheme advertised again:** `TestNoURISchemesAdvertised` failed with
  `SupportedUriSchemes = [legacy], want none`.

## What this does not prove

- **Whether every host Spotify serves artwork from is declared.** Any image
  on an undeclared host is redirected to load directly, and the CSP then
  blocks it, as it did before for any other host.
