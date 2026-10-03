# aria.fm-lf48.3.2 — M2b: search on the Providers SDK's types

## What was claimed

The first M2 cluster that changes the wire format. With the user, two
decisions came first:

- **Components consume SDK types directly**, with a temporary legacy
  adapter. The alternative, view models, was rejected for long-term DX: one
  schema end to end, and renderer packages (D8) written against the same
  types the core uses.
- **`@aria-fm/sdk` comes from the SDK project's GitLab npm registry.**

**Server**

- `App.Search` returns the SDK's `SearchResponse`. The RPC handler sends any
  `proto.Message` result as protojson, and everything else as before.
- `internal/webapi/sdkmap.go` maps the Web API's decoded shapes to SDK
  messages. It is the provider's side of the contract, still in aria.fm
  until the client moves in M4.
  - A Spotify ref's id is its URI, opaque to the core and the frontend.
  - Share links are built from the id.
  - Release dates keep their stated precision (aria.fm-px0i).
- **Playlists say whether the listener owns them.** `Playlist.owned_by_listener`
  is new in SDK 0.1.0-alpha.2, so the menu no longer compares user ids. It
  uses only the cached user id: a search adds no request of its own.

**SDK (aria.fm-sdk)**

- `Playlist.owned_by_listener` (`6cc6e4e`).
- A tag-only `publish` job.
- 0.1.0-alpha.2 published to the project registry (pipeline 2908515499,
  on the desktop runner).

**Frontend**

- `backend.Search` parses with `fromJson(SearchResponseSchema)`, ignoring
  unknown fields. `lib/searchResults.ts` groups items by kind.
- **The shared track row, entity cards, four context menus and hint cache
  take SDK types.**
  - `lib/entity.ts` holds the provider-neutral readers.
  - `lib/legacy.ts` is the temporary bridge. It converts legacy objects to
    SDK objects, cached per object so memoized rows keep their identity. It
    hands legacy ids and URIs back to the machinery not yet migrated.
- The Search page and command palette consume the SDK response directly.
  Every other page wraps its legacy data.
- **The e2e fixture serves exactly the protojson the server sends**, built
  through the same converters.
- `.npmrc` scopes `@aria-fm` to the registry.

## Phase gate

**(1) Endpoint golden: unchanged.** It lists names, and `Search` is still
`Search`. `TestSDKResultsAreProtoJSON` pins the encoding: camelCase field
names, enums by name, a nil message sent as `null`, and plain results
unchanged.

**(2) Probe parity: matches M0d row for row**, 33/33 at `a99c30f`.

**(3) Test suites: all pass.**

- `go test ./...` passes.
- `bun run typecheck` is clean. `bun run test:unit` passes 251/251, with
  new tests for the bridge, the entity readers, grouping and menu
  ownership.
- `bun run test:e2e` passes 81/81: Search and the palette on the new wire
  format, and every other surface through the bridge.
- The frontend contract check and coverage pass.
- `bun install --frozen-lockfile` from a clean `node_modules` resolves the
  registry package.

**(4) Boundary count: 1669 → 1677, raised with the user's agreement as
reviewer** (`a99c30f`).

- M2b added 34 lines at first. Neutral test data, plus moving the
  clipboard helper and `SearchKind` out of provider-named files, brought
  that down to 8.
- The 8 that remain are the bridge (`legacy.ts`) and the mapping
  (`sdkmap.go`). The bridge shrinks with each cluster and lf48.3.5 deletes
  it; the mapping leaves with the client in M4.
- Rewording comments to hide lines from the counter was considered and
  rejected as gaming the ratchet.

**(5) Perf gate: passed at 15 samples per side.**

- **7 samples:** cold first audio was INCONCLUSIVE at +20.8% (p 0.08).
- **15 samples:**

| metric | develop | M2b | change | p | |
|---|---:|---:|---:|---:|---|
| first_audio.cold | 2005.8 | 2023.7 | +0.9% | 0.566 | ok |
| first_audio.warm | 1159.6 | 1164.9 | +0.5% | 0.057 | ok |
| library.local | 4.6 | 4.6 | +0.5% | 0.582 | ok |
| search.cold.local | 0.6 | 1.3 | +0.7 ms | <0.001 | ok (budget 58.8 ms) |
| search.warm.local | 0.6 | 0.9 | +0.3 ms | <0.001 | ok (budget 57.3 ms) |

Search's own time rose by under a millisecond, a real and expected cost of
the mapping and the protojson encoding. Against the listener's ~600 ms wait,
the gate correctly calls it ok.

**(6) Human verification: passed.** The user tested the epic build on their
real account on 2026-10-02.

- **Search, palette and content pages work:** the Search page and command
  palette, and the album, artist and playlist pages.
- **Playback works through the bridge's URIs:**
  - a Library song (`uris=10` with an offset);
  - album rows (context plus offset, twice);
  - seek and pause.
- **One earlier failure was not M2b.** The first attempt failed after the
  session had sat idle about four minutes. librespot logged `Connection to
  server closed.` with no event to the app, so the next Play ran on a dead
  connection. Play itself went out correctly (`PUT /v1/me/player/play →
  204` with the right context and offset). M2b touches nothing in the
  session. Filed as aria.fm-0wfs.

## Failing first, by assertion

- **The playlist menu ignoring `ownedByListener`:** "offers edit and delete,
  and no save, on the listener's own playlist" failed.
- **The bridge without its identity cache:** "returns the same object for
  the same input" failed. That cache is what keeps memoized rows from
  re-rendering.
- **The SDK mapping:** a year-precision date checked as year-only; mapping
  checked against the host's `AcceptResponse` and `SanitizeResponse` with
  the Spotify manifest (nothing cleared); protojson round trip checked.

## What this does not prove

- **Ownership needs the cached user id.** It is fetched at session start.
  A search before that shows the public menu on your own playlists.
- **Pages other than Search are still legacy underneath.** They pass
  through the bridge; their own clusters follow (lf48.3.3, .4, .5).
