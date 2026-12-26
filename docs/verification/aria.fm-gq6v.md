# aria.fm-gq6v: what a newly registered Client ID can do

Run 2026-12-26 with `cmd/client-id-probe`: one Premium account, aria.fm's own
Client ID ("ours") against one registered that day ("given"). `*` marks a
different status. Writes were sent without their ids, so 400 means the call
exists. This records Spotify's behavior; nothing in aria.fm supports a
listener's own Client ID yet.

What aria.fm calls today that the new Client ID is refused:

| Today | Refused with | Works instead |
|---|---|---|
| `/me/{tracks,albums,following}/contains` | 403 | `/me/library/contains?uris=` (tracks tried) |
| `PUT`, `DELETE /me/tracks`; `PUT /me/albums`, `/me/following` | 403 | `/me/library` (exists; a real write not tried) |
| `/playlists/{id}/tracks`, read and add | 403 | `/playlists/{id}/items` (add exists; a real one not tried) |
| `POST /users/{id}/playlists` | 403 | `POST /me/playlists` (exists; a real one not tried) |
| `/artists/{id}/top-tracks` | 403 | none found in the Web API |
| `/artists/{id}/albums` | 429, Retry-After about 24 hours | unknown: the Client ID had only been used by one other app that day |
| `/search` at limit 50 | 400 Invalid limit | limit 10 |

`/me` no longer says `product` or `country`. `preflightAccount`
(app/session.go) reads a missing product as not Premium, so as it stands
every listener with their own Client ID would be told to buy Premium.

Not tried: playback commands, `/playlists/{id}/followers`, removing
followed artists and albums, renaming a playlist.

## Output

```text
ours  given  call
200   200    GET /v1/me
              fields only ours gets: country, email, explicit_content, followers, product
200   200    GET /v1/tracks/{track}
              fields only ours gets: popularity, preview_url
              fields only the given id gets: album.is_playable, is_playable
200   200    GET /v1/tracks?ids={track}
              fields only ours gets: tracks.popularity, tracks.preview_url
200   200    GET /v1/albums/{album}
              fields only ours gets: genres, popularity, tracks.items.preview_url
200   200    GET /v1/albums?ids={album}
              fields only ours gets: albums.genres, albums.popularity, albums.tracks.items.preview_url
200   200    GET /v1/albums/{album}/tracks?limit=50
              fields only ours gets: items.preview_url
200   200    GET /v1/artists/{artist}
              fields only ours gets: followers, genres, popularity
200   200    GET /v1/artists?ids={artist}
              fields only ours gets: artists.followers, artists.genres, artists.popularity
200   403  * GET /v1/artists/{artist}/top-tracks?market=US
              given: Forbidden
200   429  * GET /v1/artists/{artist}/albums?limit=50
              given: Retry-After 85940
200   429  * GET /v1/artists/{artist}/albums?limit=10
              given: Retry-After 85939
200   400  * GET /v1/search?q=iris&type=track,artist,album,playlist&limit=50
              given: Invalid limit
200   200    GET /v1/search?q=iris&type=track,artist,album,playlist&limit=10
              fields only ours gets: artists.items.followers, artists.items.genres, artists.items.popularity, playlists.items.tracks, tracks.items.popularity, tracks.items.preview_url
200   200    GET /v1/me/tracks?limit=50
              fields only ours gets: items.track.popularity, items.track.preview_url
200   200    GET /v1/me/albums?limit=50
              fields only ours gets: items.album.genres, items.album.popularity, items.album.tracks.items.linked_from, items.album.tracks.items.preview_url
200   200    GET /v1/me/following?type=artist&limit=50
              fields only ours gets: artists.items.followers, artists.items.genres, artists.items.popularity
200   200    GET /v1/me/playlists?limit=50
              fields only ours gets: items.tracks
204   204    GET /v1/me/player
200   200    GET /v1/me/player/devices
204   204    GET /v1/me/player/currently-playing
200   200    GET /v1/me/player/queue
200   403  * GET /v1/me/tracks/contains?ids={track}
              given: Forbidden
200   403  * GET /v1/me/albums/contains?ids={album}
              given: Forbidden
200   403  * GET /v1/me/following/contains?type=artist&ids={artist}
              given: Forbidden
200   200    GET /v1/me/library/contains?uris=spotify:track:{track}
400   403  * PUT /v1/me/tracks
              given: Forbidden
400   403  * DELETE /v1/me/tracks
              given: Forbidden
400   403  * PUT /v1/me/albums
              given: Forbidden
400   403  * PUT /v1/me/following?type=artist
              given: Forbidden
400   400    PUT /v1/me/library
400   400    DELETE /v1/me/library
400   400    POST /v1/me/player/queue
400   403  * POST /v1/users/{me}/playlists
              given: Forbidden
400   400    POST /v1/me/playlists
200   200    GET /v1/playlists/{owned}
              fields only ours gets: items.items.item.popularity, items.items.item.preview_url, items.items.track, tracks
              fields only the given id gets: items.items.item.album.is_playable, items.items.item.is_playable
200   403  * GET /v1/playlists/{owned}/tracks?limit=100
              given: Forbidden
200   200    GET /v1/playlists/{owned}/items?limit=50
              fields only ours gets: items.item.popularity, items.item.preview_url, items.track
              fields only the given id gets: items.item.album.is_playable, items.item.is_playable
400   403  * POST /v1/playlists/{owned}/tracks
              given: Forbidden
400   400    POST /v1/playlists/{owned}/items
200   200    GET /v1/playlists/{followed}
              fields only ours gets: items.items.item.popularity, items.items.item.preview_url, items.items.track, tracks
              fields only the given id gets: items.items.item.album.is_playable, items.items.item.is_playable
200   403  * GET /v1/playlists/{followed}/tracks?limit=100
              given: Forbidden
200   200    GET /v1/playlists/{followed}/items?limit=50
              fields only ours gets: items.item.popularity, items.item.preview_url, items.track
              fields only the given id gets: items.item.album.is_playable, items.item.is_playable
```
