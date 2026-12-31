# Sign-in without a Client ID: what spotatui does, and what applies to aria.fm

Research for aria.fm-gq6v and aria.fm-kw5t, 2026-12-31. Read from spotatui's source
(LargeModGames/spotatui, MIT, HEAD 5a25396, 2026-12-26) and its librespot fork
(`spotatui-librespot-core` 0.8.12 on crates.io, MIT). Nothing here was run against
aria.fm's account yet; every route below needs a live run before it is relied on.

## The short answer

spotatui signs in **once**, with librespot's own first-party client id (the "keymaster"
id aria.fm already uses for its playback session), through the OAuth device-code flow
(the listener confirms a short code on Spotify's pairing page; no local port). It keeps
only librespot's stored access-point credential. Every read and write then goes to
Spotify's internal services with the session's login5 bearer and client-token, never to
`api.spotify.com`. An in-process router answers the same `/v1/...` paths the app used to
call and returns Web-API-shaped JSON, so the rest of the app did not change.

That is why it needs no developer app: the per-app limits of Spotify's February 2026
rules (five users per Client ID, Premium to register, removed endpoints) never apply.
spotatui switched in v0.44.0 (2026-10-12) after the shared ncspot id it used was
rate-limited.

## How each of aria.fm's calls maps

| aria.fm today (Web API) | Internal replacement spotatui uses | Body | Coverage |
|---|---|---|---|
| `/v1/me` | access-point username and country + `user-profile-view/v3/profile/{user}` | JSON | enough (no email) |
| `/me/tracks`, `/me/albums`, `/me/following`, `/me/shows` lists | `collection/v2/paging`, sets `collection`, `artist`, `show` | protobuf | full (artists only for follows) |
| `…/contains` | `collection/v2/contains`; playlists checked against the rootlist | protobuf | full |
| save / remove / follow | `collection/v2/write` (`is_removed`, `added_at`) | protobuf | full |
| `/me/playlists` | `playlist/v2/user/{u}/rootlist?decorate=…` | protobuf | full, incl. Spotify-made playlists |
| playlist read and items | `playlist/v2/playlist/{id}?decorate=…&from&length` | protobuf | full, incl. playlists you don't own (the Web API 403s those since Feb 2026) |
| playlist create / add / remove / delete | `playlist/v2/playlist/{id}/changes` and rootlist changes (revision-based ops) | protobuf | full; edit details not wired but the op exists |
| tracks, albums, artists, shows, episodes (by id and batched) | `extended-metadata/v0/extended-metadata` (TRACK_V4, ALBUM_V4, ARTIST_V4, SHOW_V4, EPISODE_V4) | protobuf | full; spotatui maps album dates to year only |
| artist top tracks and albums | from ARTIST_V4 | protobuf | full |
| search | pathfinder persisted queries (`searchTracks`…, fallback `searchDesktop`) | JSON GraphQL | full for five types |
| player state, devices, queue read | a hidden observer Connect device + dealer cluster pushes | protobuf/websocket | full |
| play, pause, next, previous, seek, shuffle, repeat, add to queue, transfer | `connect-state/v1/player/command`, `…/connect/transfer` | JSON | full |
| volume | `connect-state/v1/connect/volume` (`SetVolumeCommand`) | protobuf | full |

Not covered by either side through these routes: audiobooks, a saved-episodes list,
following users, and Spotify's recently-played (spotatui substitutes local history,
which aria.fm already keeps).

## What aria.fm already has

- The keymaster-id session grant (`provider/spotify/auth`, `SessionClientID`).
- `lrs_authed_get` (`internal/librespot` `AuthedGet`): signed GETs with the login5 bearer
  and client-token.
- Pathfinder over GET v1 with hard-coded hashes already in production
  (`queryArtistOverview`, `queryArtistDiscographyAll`, the Now playing artist query), as
  the fallback when a listener's own Client ID is refused (aria.fm-gq6v).

## What it would take

1. **One new FFI primitive**: `lrs_authed_request(method, url, headers, body) -> (status,
   body)`. Today's FFI is GET-only and reports only 404 distinctly, so a 412 (a retired
   query hash) or a 429 cannot be told apart from anything else. Most of the table is POST.
2. **Go protobufs** generated from librespot-protocol's `.proto` files (MIT):
   extended_metadata, metadata, collection2v2, playlist4_external, connect.
3. **Routes** behind the existing provider seam, one family at a time, each proven live:
   reads first (catalog via extended metadata, library via collection, playlists), then
   writes, then player state from the session's own cluster pushes.
4. **Sign-in becomes one grant.** The Web API grant (own Client ID, the `:8888` flow, the
   `spotify` keyring entry) goes away. The session grant can stay PKCE on `:5588` or move
   to device-code, which needs no port and suits the phone path.

## Risks, plainly

- **Query-hash rotation.** Spotify retires pathfinder hashes every few months and answers
  a retired one with 412. spotatui keeps newest-first lists and remembers the last that
  worked; when all are retired it says search is unavailable. aria.fm would need the same,
  visibly (standing constraint 5), and ideally a way to refresh hashes without a release.
- **A pinned desktop version.** librespot sends desktop version 1.2.52 (late 2024) in the
  client-token and pathfinder headers. If Spotify stops accepting it, every internal call
  fails at once, outside aria.fm's control.
- **Rate limits** are undocumented for this traffic, and librespot does not pass
  `Retry-After` through.
- **Policy.** This is undocumented internal API traffic, Premium only. aria.fm already
  depends on it for playback, lyrics, credits and artist pages; this widens the
  dependency to everything.

## Recommendation

Do it in stages behind the provider seam, keeping the Web API path as a fallback until
each route family has a live proof: the FFI request primitive and search first (the most
used read, and the one that shows hash handling), then library and playlists, then
player state. Keep the "bring your own Client ID" setup (aria.fm-gq6v) shipping
meanwhile; it is the fallback if Spotify closes the internal route.
