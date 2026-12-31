# Search through the session (aria.fm-q0ea, stages 1 and 2)

**Status: built and unit-tested, NOT YET VERIFIED live.** The work is
aria.fm-q0ea.1 (stages 1 and 2 of the epic aria.fm-q0ea), held open by gate
aria.fm-mg1o until the morning run below has been done
(`bd gate resolve aria.fm-mg1o`, then close aria.fm-q0ea.1 with `Verified:`).

## What was built

- **librespot-ffi `feat/authed-request`** (`30d8a9e`, on top of
  `feat/queue-edit-crossfade`): `lrs_authed_request(method, url, headers,
  body, …, out_status, out_retry_after)`. One signed request (login5 bearer
  and client-token added by the shim) of GET, POST, PUT or DELETE. The status,
  body and Retry-After come back whatever the status is, so a 412 or a 429 is
  an answer, not "internal error". https to the service's own hosts only
  (`api-partner`, `spclient.wg`, `<ap>-spclient`); the shim's own headers
  cannot be replaced. No 429 is waited out inside the shim.
- **aria.fm `feat/session-search`**: `Session.AuthedRequest` (bound
  optionally, so a released cdylib still loads and simply searches the Web API
  as before), and `app/session_search.go`: pathfinder's search queries
  (`searchDesktop` for several kinds, `searchTracks`/`searchAlbums`/… for one
  kind), hashes newest first, the working one remembered, a 412 moving on to
  the next one, a 429's Retry-After honored, and a 200 that is not a search
  result refused.

## Policy: session first, Web API behind it

One session request answers every kind. A Personal-tier Client ID needs one
Web API request per ten results (aria.fm-gq6v) and is refused or rate limited
on more and more of the Web API. The Web API still answers whenever the session
can't: an older engine, no session yet, every hash retired, the session rate
limited, or an answer that is not a search result. Only when both fail does the
listener see "Search is unavailable right now. Try again later." (or the wait,
when the service named one), as a toast. A failed search never shows up as an
empty list.

`ARIA_SEARCH=session` asks the session alone, and `ARIA_SEARCH=webapi` the Web
API alone.

## Proof so far (unit level, all run 2026-12-31)

ffi (`cargo test --lib --test not_initialized`, pinned 1.100.1, local fork
patch): 35 + 4 pass. Red: with `allowed_host` forced true,
`every_other_url_is_refused` fails. `nm -D` of the cdylib lists
`lrs_authed_request` alongside `lrs_set_queue`, `lrs_queued_tracks` and
`lrs_register_pcm_mark_callback`, and `scripts/check-isa.sh` passes it (no
AVX-512).

Go: `go test ./internal/librespot -run AuthedRequest` and `go test ./app -run
'SessionSearch|SearchTerm'` pass. Red runs, each from mutating the
implementation:

| Mutation | Tests that failed |
|---|---|
| `App.Search` asks only the Web API (the code before this change) | AllRetiredSaysUnavailable, AloneAllRetiredSaysUnavailable, AnswersWhileTheWebAPIRefuses, RateLimitedWithTheWebAPIRefusingSaysUnavailable |
| a 412 is an error, with no next hash | MovesPastARetiredHash, ReadsPersistedQueryNotFoundAsRetired, AllRetiredSaysUnavailable, AloneAllRetiredSaysUnavailable, KindQueryRetiredFallsBackToDesktop |
| a 200 without `searchV2` maps to empty results | RefusesAnAnswerThatIsNotASearch |
| Retry-After not remembered | HonorsRetryAfter |
| binding: status forced to 200, no buffer regrow | KeepsStatusBodyAndRetryAfter, GrowsTheBufferOnce |

The mapping fixtures are hand-built from the GraphQL shape (a searchV2
answer with one result of each kind and the RestrictedContent / NotFound
wrappers, read from MIT references). No real answer has been captured yet.
**That is the biggest unproven assumption.**

## The morning test (needs the owner's session; an agent cannot run it)

The cdylib: `/tmp/claude-1000/-home-kaylin-Projects-aria-fm/374af7be-05f1-45b4-91bd-b24d81373d57/scratchpad/stream-d/librespot_ffi.so`,
sha256 `ae6e835cc170a26c2ce8ff991fd0ec6141a4c925ad0c1ff7ea0672951d124624`
(copy it somewhere durable first; the scratchpad can be cleared).

1. Quit the running aria.fm. From the branch (or the epic once merged):
   `go build -o build/bin/aria.fm ./cmd/aria.fm`
2. `ARIA_LIBRESPOT_FFI=<path to librespot_ffi.so> build/bin/aria.fm`
3. Wait for the session to connect (playback works), then search for three
   things: a song, an artist, a podcast (for example "iris", "radiohead",
   "huberman"). Open each tab (Songs, Albums, Artists, Playlists, Podcasts,
   Episodes) and scroll one tab past its first page. Open the palette
   (Ctrl+K) and type one of them.
4. `grep 'search' ~/.config/aria.fm/logs/aria.log | tail -40`. Each search
   should log `search answered  by=session op=searchDesktop` (one kind read
   on: `op=searchTracks` and so on). Check for `hash retired`, `not a search
   result` and `rate limited`.
5. Look at the results: do the song rows have album names and art, do albums
   have years, do playlists name their owner, do episodes have dates? Compare
   one query with `ARIA_SEARCH=webapi` (same binary, same cdylib).
6. Session alone (the Web API cannot answer):
   `ARIA_SEARCH=session ARIA_LIBRESPOT_FFI=… build/bin/aria.fm`, search
   again: results, and the log says `by=session` with no Web API line.
7. Fallback: start without `ARIA_LIBRESPOT_FFI` (the embedded cdylib has no
   `lrs_authed_request`). Searches log `by=webapi` and behave as today.

Pass when step 4 shows `by=session` for all three searches, step 5's rows look
complete, and step 6 answers. If `searchDesktop` answers 412 on every hash,
the hashes are stale: take the current ones from the web player bundle
(`"searchDesktop","query","<hash>"`) into `app/session_search.go`.
