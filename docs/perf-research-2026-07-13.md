# aria.fm Performance Research Report & Implementation Plan

**Author:** Winston (BMAD System Architect) · **Date:** 2026-07-13
**Scope:** (1) Home page load time, (2) related artists / related albums latency on artist pages
**Repo:** `/home/kaylin/Projects/aria.fm`

> **Dated plan.** Written against the Electron build. Its backend findings
> (`app/`, `internal/`) are about code still here; its `frontend/src`
> findings are about the React frontend, which the native cut-over
> (aria.fm-i24e) replaced and which is at tag `v0.8.2`. `file:line`
> references are from the July 2026 tree.

---

## 1. Executive Summary

The two reported symptoms have distinct root causes, and both have large, low-risk fixes available. **Artist pages:** every section is gated behind a single `Promise.all` (`frontend/src/pages/ArtistPage.tsx:96-123`), so the SQLite-cached related-artists list (instant on warm visits) waits for the two calls with *zero* caching at any layer — top-tracks and the 50-item albums page (`app/app.go:1655-1668`) — while cold visits wait on the pathfinder GraphQL flight through the librespot FFI. Splitting the commit plus adding stale-while-revalidate caching for top-tracks/albums removes ~200-600ms from every warm revisit and lets each section paint at its own latency. **Home page:** the Library surface pays a render→RPC→render waterfall before its first fetch, then fires three whole-library fetches in the same tick as the visible Liked Songs page, ships megabytes of unused inline track data, and persists nothing across restarts — persisting the library collections in the existing SQLite store and deferring the warm burst yields the biggest wins (0.3-1s typical, multi-second for large libraries). The single structural blocker underneath several fixes is that the metaStore has no TTL/staleness mechanism (`internal/store/entities.go:30` never reads the `cached_at` it writes); adding stale-while-revalidate unlocks safe caching everywhere the code currently refuses to cache.

---

## 2. Ranked Opportunity Table

| # | Title | Area | Impact | Effort | Key files |
|---|-------|------|--------|--------|-----------|
| 1 | Split ArtistPage `Promise.all` into per-section commits | Artist | **High** — 100-500ms earlier paint per section; the direct fix for "related loads slowly" | Small (~1-2h) | `frontend/src/pages/ArtistPage.tsx:96-123, 174-191` |
| 2 | metaStore TTL / stale-while-revalidate mechanism | Both | Enabler (0ms alone; unlocks #3, #4) + fixes stale-forever cache rows | Medium (~½ day core) | `internal/store/entities.go:24-55`, `app/app.go:1488-1524`, `app/overview.go:178-184` |
| 3 | Cache artist top-tracks + albums (SWR, new metaStore kinds) | Artist | **High** — ~200-600ms off warm artist revisits | Small (after #2) | `app/app.go:1655-1668`, `internal/store/entities.go:12-15`, `migrations/` |
| 4 | Persist library collections cross-restart (SWR) | Home | **High** — 0.3-1s off Songs paint; 1-5s off tab readiness per launch | Medium (1-2 days) | `app/app.go:1323-1353`, `frontend/src/lib/userContext.ts:81-174`, `internal/store/` |
| 5 | Defer the three whole-library warm fetches off first paint | Home | Medium — 100-500ms typical, 1-2s tail; kills 429 risk on visible fetch | Small (~20 lines) | `frontend/src/pages/LibraryPage.tsx:215-227` |
| 6 | Persisted `signedIn` flag; kill the IsSignedIn→mount waterfall + SignInPrompt flash | Home | Medium — 50-200ms + launch-flash removal (perceived-quality win) | Small (~20 lines) | `frontend/src/App.tsx:59, 80-90, 656-676` |
| 7 | Strip inline `Tracks` from `GetSavedAlbumsAll` responses | Home | Medium — ~70-200ms (→~1s at 1000+ albums), MBs of heap | **Trivial** (2 lines) | `internal/webapi/client.go:616-629`, `pkg/types/spotify.go:46` |
| 8 | Warm user country/ID from the startup `/v1/me` calls already made | Artist | Medium — 100-300ms off *first* artist page per launch | **Trivial** (~5-15 lines) | `app/app.go:716-733, 515-517, 1115-1140, 1655-1661` |
| 9 | Remove 500ms Startup sleep + refetch related on `session:connected` | Artist | Medium — fixes silently-missing "Fans also like" in post-launch window; 500ms faster session readiness | Small | `cmd/aria-server/main.go:154-157`, `app/overview.go:161-189`, `frontend/src/pages/ArtistPage.tsx:88-128` |
| 10 | Short-TTL cache for artistOverview (monthly listeners + related) | Artist | Low-Med — removes 1 background pathfinder flight (~300-800ms) per warm visit; header pop-in fix | Small (~30 lines) | `app/overview.go:40-55, 146-152, 161-189` |
| 11 | Eager OAuth token warm at boot; keyring save outside `m.mu` | Home | Low-Med — 200-500ms on cold boots >1h since last run | Small | `internal/auth/auth.go:168-246`, `cmd/aria-server/main.go:154-157` |
| 12 | Hover/viewport-gate AlbumCard image+palette prefetch storm | Artist | Low-Med — visible covers paint 300ms-1.5s sooner cold; removes main-thread decode jank | Small (~5 lines) | `frontend/src/pages/ArtistPage.tsx:538-544`, `frontend/src/lib/imageCache.ts:69-81`, `frontend/src/lib/palette.ts:2` |
| 13 | Pass `market` to `GetArtistAlbums` | Artist | Low (correctness: full 50-item coverage, fewer dupes) | **Trivial** (1 param) | `internal/webapi/client.go:311-324`, `app/app.go:1666-1668` |
| 14 | Stream followed-artists pages + per-page notify | Home | Low (Artists tab only: ~1-2.5s → ~1 RTT) | Small-Med | `internal/webapi/client.go:689-704`, `frontend/src/lib/userContext.ts:120-140` |
| 15 | Virtualize Library Albums/Artists/Playlists grids (VirtuosoGrid) | Home | Low (tab-switch stall 100-400ms; enabler for #14) | Small | `frontend/src/components/LibraryGrids.tsx:86-224` |
| 16 | Hygiene bundle: batched SQLite writes, code-split detail pages, playback-tick memoization, from-offset saved-tracks, refreshTop guard, warm-path hydration bloat | Both | Low individually | Trivial-Small each | See §3.16 |

---

## 3. Opportunity Details

### 3.1 Split ArtistPage `Promise.all` into per-section commits

**Today:** `ArtistPage.tsx:96-116` runs `Promise.all([getArtistCached(id), GetArtistTopTracks, GetArtistAlbums(…50,0), GetArtistRelated])` with a **single** `.then` committing `setArtist/setTopTracks/setAlbums/setRelated` together; `setLoading(false)` only in `.finally` (`:121-123`). The full-page skeleton at `:174-191` gates on that combined resolution when there's no `peekArtist`/hint hit.

**Why slow:** Every section paints at max(4 latencies). On warm revisits, `GetArtistRelated` is a sub-ms SQLite hit (`app/overview.go:161-168`) and `getArtistCached` resolves synchronously from the JS LRU (`entityCache.ts:77-81`) — yet both wait for the two always-uncached Spotify REST calls. On cold visits, fast REST results wait for the 300-800ms pathfinder flight. This is the *direct* mechanism behind "related artists and albums load slowly."

**Fix:** Four independent `.then → setState` handlers (or `Promise.allSettled` with per-surface commits), keeping the `cancelled` guard per promise. Drive `loading`/error from the artist promise alone. The JSX already renders each section conditionally (`topTracks.length > 0` at `:257`, `groups.albums.length > 0` at `:312`, `RelatedArtistsSection` returns null when empty at `:415`) — no layout work.

**Risks:** `getArtistCached` has no `.catch` (its rejection drives the error EmptyState — keep that mapping); add `.catch(() => [])` on related's transport rejection. Sections streaming in cause minor below-fold layout shift (acceptable; sections append downward). Does not make the slowest call itself faster — that's #3 and #10.

### 3.2 metaStore TTL / stale-while-revalidate mechanism

**Today:** `PutEntity` writes `cached_at` (`internal/store/entities.go:48-51`) but `GetEntity`/`GetEntities` never read it (`entities.go:30` — `SELECT data … WHERE id = ?`, no freshness predicate). Reads are strictly cache-first (`app/app.go:1489-1496, 1518-1524`). The code's own comments cite the missing TTL as the reason top-tracks, albums, listeners, and empty related results are *not* cached (`app/overview.go:178-184`).

**Why it matters:** Zero direct latency, but it's the root blocker: it converts "can't cache this safely" into "cache everything, revalidate in background," and fixes stale-forever `artist_related` rows.

**Fix:** Return `cached_at` from reads; add a per-kind `maxAge` policy in the App layer: fresh → return; stale → return immediately + background refresh (with dedup so N stale hits don't spawn N flights); miss → fetch. Handle mixed fresh/stale on the batch `GetEntities` path (`app.go:1546, 1603`).

**Risks:** Background-refresh dedup needed (singleflight per key). ~½ day core + tests; the payoff arrives via #3/#4.

### 3.3 Cache artist top-tracks and albums

**Today:** `app/app.go:1666-1668` (`GetArtistAlbums`) and `:1655-1661` (`GetArtistTopTracks`) are pure pass-throughs to Spotify; the allowlist at `entities.go:12-15` has no kind for either; the frontend holds results only in per-mount component state (`ArtistPage.tsx:91-93` resets them every `[id]` effect run). Every artist-page push re-pays two full api.spotify.com round trips (~150-500ms each) — and per #3.1 those uncached calls currently gate paint of the *cached* related section too.

**Fix:** New metaStore kinds `artist_top_tracks` / `artist_albums` (migration + allowlist entries; `migrations/002_artist_related.sql` and `cacheEntity` are ready templates), served stale-while-revalidate via #2. Key top-tracks by market (`getSpotifyUserCountry`).

**Risks:** Must not be no-TTL (discographies change — that's why #2 comes first). ~40 lines Go + migration once #2 lands.

### 3.4 Persist library collections cross-restart

**Today:** Library lists live in module-level JS variables (`userContext.ts:81, 111, 144`); Go handlers are pass-throughs (`app.go:1323-1353`); no collection kind exists in SQLite — `migrations/001_init.sql:47-52` even defines an unreferenced `saved_tracks` table (persistence planned, never wired). Every launch refetches everything: saved-albums fan-out with heavy payloads, playlists fan-out, and a strictly serial followed-artists cursor walk (`client.go:689-704`), each notifying the UI exactly once at completion.

**Fix:** Persist the four collections (first N saved tracks + three tab lists) as JSON blobs + `cached_at`, keyed by **Spotify user ID**; serve the snapshot immediately on launch, revalidate in background, diff/notify on change. Optionally notify-per-page on cold first launch.

**Risks/tradeoffs:** The real cost is correctness plumbing — write-through/invalidation on every mutation path (save/remove album, follow/unfollow, playlist create/delete — mirror `addCreatedPlaylist`/`dropPlaylist` at `userContext.ts:248-263`); clear on sign-out or a re-login can paint another account's library; the Songs list is component-local paged state in LibraryPage, wired separately. Saved-album snapshots can be multi-MB (mitigated by #7 landing first). 1-2 focused days.

### 3.5 Defer the whole-library warm burst

**Today:** `LibraryPage.tsx:223-227` fires `ensureSavedAlbums/ensureFollowedArtists/ensureUserPlaylists` in the same mount commit as the visible `GetSavedTracks(50,0)` (`:215-217`). Albums+playlists each fan out at concurrency 4 (`client.go:31, 116` — per-errgroup), so a burst of ~9-10 Spotify requests shares the rate window, bandwidth, and (cold boot) the `refreshMu` token chain with the one request the user is looking at. 429 handling retries once after a fixed 500ms without honoring `Retry-After` (`client.go:1139-1144, 1248-1256`), so a 429 on the visible fetch is costly.

**Fix:** Chain the three `ensure*` calls off the first `loadMore` settle (or `requestIdleCallback`). Frontend-only, ~10-20 lines; the `ensure*` guards already dedupe, and `LibraryGrids.tsx:60/120/177` already re-ensure on tab mount so tabs stay lazy-safe.

**Risks:** Tabs are ~1-2s colder if clicked immediately after launch. Separately worth honoring `Retry-After` in `client.go` as hardening.

### 3.6 Persisted `signedIn` flag

**Today:** `App.tsx:59` initializes `signedIn=false`; the first committed frame for a signed-in user is SignInPrompt (`:656-657`); only after the mount-effect `IsSignedIn` RPC (`:82`) resolves does LibraryPage mount (`:676`) and issue the first Spotify request (`LibraryPage.tsx:215-217`). Two render commits + one local RPC sit serially ahead of home data, and the sign-in screen flashes on every launch.

**Fix:** Lazy `useState` initializer from a persisted `wasSignedIn` localStorage flag (written on IsSignedIn resolution and sign-in/out) so LibraryPage mounts on the first commit; the real `IsSignedIn` reconciles, and `connect:revoked` (`App.tsx:149-157`) already handles revocation.

**Risks:** Stale-true briefly mounts LibraryPage whose fetch 403s — LibraryPage already has inline retry/failure UI, so degradation is graceful. Raw ms win is modest (~30-100ms); the flash removal is the bigger perceived win.

### 3.7 Strip inline `Tracks` from `GetSavedAlbumsAll`

**Today:** `/v1/me/albums` returns full album objects including inline ~50-track pages; `client.go:616-618, 625-629` copy `it.Album` verbatim, and `types.Album.Tracks` (`spotify.go:46`) survives re-marshal — so every cold home load ships ~12-20KB of dead weight per album (Go decode → Iris re-marshal → renderer parse → session-long JS heap). **No consumer reads `.tracks` off a saved album** (grep-verified: LibraryGrids, CommandPalette, libraryFilter match name/artists only; AlbumPage refetches via GetAlbum).

**Fix:** `a.Tracks = nil` in both loops. Two lines, minutes of work. Optional follow-up: decode into a projection to also skip Go-side decode CPU. Also shrinks #4's snapshots. Note the Spotify→Go network leg can't shrink (no `fields` param).

### 3.8 Warm user country from the startup `/v1/me` calls

**Today:** The first `GetArtistTopTracks` per process blocks on `getSpotifyUserCountry` → `fetchAndCacheUser` → full `GET /v1/me` (`app.go:1655-1661, 1115-1140`), serialized inside the Promise.all that gates the whole page. Meanwhile the process **already fetches `/v1/me` twice at startup and discards ID/country both times**: `preflightAccount` (`app.go:716-733`, reads only `me.Product`) and `GetAccountProfile` (`app.go:515-517`, invoked at launch via `App.tsx:235`).

**Fix:** Have those two call sites populate `spotifyUserID`/`spotifyUserCountry` under `a.mu` (respecting sign-out clearing at `app.go:764`); optionally add singleflight to `fetchAndCacheUser`. Alternative one-liner: `market=from_token`. ~5-15 lines, no frontend changes.

**Risks:** None material. Fires once per process, and only on the launch→home→artist flow (playlist/library/search paths already warm it).

### 3.9 Remove the 500ms Startup sleep + refetch related on session connect

**Today:** `cmd/aria-server/main.go:154-157` sleeps a flat 500ms before `appInstance.Startup()`, delaying librespot session bring-up (token + `/v1/me` preflight + `StartWithToken`, `app.go:649-708`). `GetArtistRelated` fail-softs to `[]` on *any* error including no-session (`overview.go:170-172`, `41-42`), and ArtistPage never refetches on `session:state` (`ArtistPage.tsx` deps `[id, toast]` only) — so an artist page visited in the ~1.5-3.5s post-launch window (or during reconnects) shows no "Fans also like" until a full remount.

**Fix:** Delete/shrink the sleep (Startup is async-safe; one-liner). Distinguish "no session yet" from real-empty in `GetArtistRelated` (error or retryable marker), and refetch related+listeners on the `session:state → connected` transition when empty — `LibraryPage.tsx:281-293` is the in-repo precedent for exactly this pattern.

**Risks:** Signature/marker change touches Go + `backend.ts` + ArtistPage (~4-5 files). This is an availability fix for a narrow window, not a steady-state speedup — but if the complaint stems from testing right after launch, this is the observed bug.

### 3.10 Short-TTL cache for the artist overview (listeners + related)

**Today:** `GetArtistMonthlyListeners` is deliberately never cached (`overview.go:144-152`) and fires per visit (`ArtistPage.tsx:134-146`); on warm visits `GetArtistRelated` short-circuits from SQLite, so the singleflight (`overview.go:44`) has nothing to coalesce — every warm artist visit pays a full solo pathfinder GraphQL round trip through blocking FFI (`internal/librespot/session.go:180-196`, fresh 4MiB buffer) to extract one `int64`.

**Fix:** Mutex-guarded in-memory `map[id]{overview, fetchedAt}` with a 2-5 min TTL in `overview.go`, read by both getters; preserve the never-cache-empty-related rule. ~30 lines, no frontend changes.

**Tradeoffs:** The call never blocks any section, so this is rate-budget hygiene plus fixing the follower→listener count swap in the header; do not expect headline-metric movement. The "count stays live" design intent survives a minutes-scale TTL (Spotify updates it daily).

### 3.11 Eager OAuth warm + keyring save outside the lock

**Today:** Every API call starts with `GetAccessToken` (`client.go:1187`); an expired token serializes behind `refreshMu` → DBus keyring load → accounts.spotify.com POST (`auth.go:180-218`), and the commit holds `m.mu` across the keyring **write** (`auth.go:230-241`), blocking all readers. The nearest warm-up (`startSessionAsync`, `app.go:651`) is itself behind the 500ms sleep, so the home burst can lose the race on launches >1h since last run. (Note: relaunches within ~1h reuse the persisted access token — `store.go:26-28` — so this is the daily-cold-boot case.)

**Fix:** (a) `go auth.GetAccessToken(ctx)` at manager construction + the sleep removal from #9 — captures nearly all the win. (b) Optionally commit the in-memory token, unlock, then persist async — **careful**: save-under-lock deliberately prevents refresh resurrecting credentials after SignOut (`auth.go:154-156`); preserve the authGen guard and add a regression test. Recommend (a) only, initially.

### 3.12 Hover-gate the AlbumCard prefetch storm

**Today:** Every AlbumCard mount fires `prefetchAlbumCovers` (`ArtistPage.tsx:538-540`) → up to ~50 new 640px hero fetches + ~50 `node-vibrant` palette extractions on the **main thread** (`palette.ts:2` imports the browser build, not the worker build; `imageCache.ts:69-81`), speculatively warming AlbumPage heroes for cards mostly never clicked, while the page commits and visible thumbnails decode.

**Fix:** Move `prefetchAlbumCovers` into the existing `onMouseEnter` (which already calls `warmAlbum` at `:544`) and delete the effect — ~5 lines, matching the `RelatedArtistCard` pattern (`:465-468`). Optional: switch to node-vibrant's worker build (Vite worker config, ~1-2h) — largely unnecessary once hover-gated.

**Risks:** Album-open hero paint is one hover-latency later; acceptable.

### 3.13 `market` param on `GetArtistAlbums`

**Today:** `client.go:311-324` omits `market`; Spotify returns per-market duplicate releases that consume the 50-item window and are then discarded by `dedupeAlbums` (`ArtistPage.tsx:594-613`) — real releases beyond the window are silently truncated.

**Fix:** Resolve via the memoized `getSpotifyUserCountry()` in `app.GetArtistAlbums` and pass through. Keep dedupe as belt-and-suspenders. One param; a data-quality/completeness fix more than a latency one (the call runs in parallel with slower calls).

### 3.14 Stream followed-artists pages (+ optional persistence)

**Today:** `/v1/me/following` is cursor-paginated and genuinely cannot fan out; `GetFollowedArtistsAll` (`client.go:689-704`) walks it serially and returns all-or-nothing; `userContext.ts:120-140` notifies once at the end — 300 follows ≈ 6 serial RTTs of skeleton for the Artists tab. **Note:** albums/playlists already fan out concurrently; only artists is serial.

**Fix:** Expose the existing paged `GetFollowedArtists` through `app.go` + `backend.ts` and accumulate+notify per page (first 50 paint after 1 RTT). Persistence rides on #4. Watch for whatever flicker issue motivated removing the old notify-per-page (comment at `userContext.ts:124-125`). Off both stated goals — Artists-tab-only.

### 3.15 Virtualize the Library grids

**Today:** `LibraryGrids.tsx:86-107, 144-162, 201-224` render the entire collection in one commit (hundreds of cards + simultaneous `/img` requests) when a tab is opened; the Songs tab is already Virtuoso-virtualized (`LibraryPage.tsx:605-629`).

**Fix:** `VirtuosoGrid` with the existing `customScrollParent` — react-virtuoso is already a dependency. Off-goal for first paint (default tab is Songs), but caps tab-switch stalls and makes #14's per-page notify safe.

### 3.16 Hygiene bundle (do opportunistically)

- **Batched SQLite writes** — collapse the per-hit `accessed_at` UPDATE loop (`entities.go:33, 92-94`) into one `UPDATE … WHERE id IN (…)` and wrap miss-cache loops (`app.go:1554-1562, 1611-1618`) in a transaction; optionally a read-only second pool (WAL already permits it). ~1-10ms contended-case win.
- **Code-split detail pages** — `React.lazy` ArtistPage/AlbumPage/PlaylistPage/LyricsPage in `renderDetail` (`App.tsx:543-585`); dynamic-import node-vibrant in `palette.ts`. ~15-60ms cold-start parse tax off a 508KB single chunk (`vite.config.ts` has no build options). Watch Suspense fallback vs PageStack's slide transition.
- **Playback-tick memoization** — `React.memo` AlbumCard/RelatedArtistCard/AlbumSection + `useMemo(groupAlbums)` + stabilized closures (`ArtistPage.tsx:202, 447, 521`; tick source `app.go:1719`, `App.tsx:97-121`). Smoothness while playing, not load time. Defer the playback-store refactor.
- **From-offset saved-tracks fetch** — seed `ensureAllSavedTracks` (`userContext.ts:227-244`) from already-streamed pages; `collectPaged` already accepts `fromOffset` (template: `GetPlaylistTracksAll`, `app.go:1397`). Library-filter path only.
- **refreshTop min-interval** — ~5-line `lastRefreshedAt` guard (`LibraryPage.tsx:235-276`).
- **Warm-path hydration bloat** — batch `GetAlbums` duplicates the full parent album into every inline track (`client.go:331-337`); careful: AlbumPage *consumes* warmed tracks via `getAlbumCached` (`AlbumPage.tsx:87`), so stripping requires routing warm results through the hint path or refetch-on-missing-tracks. Skip gzip middleware (loopback; adds CPU for nothing).

---

## 4. Suggested Sequencing

**Phase 1 — Quick wins (1-2 days total; no dependencies, all independently shippable):**
1. **#1 Split the Promise.all** — the single highest-leverage change for goal 2.
2. **#8 Country warm** + **#13 market param** (trivial Go changes, same file region).
3. **#7 Strip saved-album Tracks** (2 lines; also shrinks Phase 2's snapshots).
4. **#6 signedIn flag** and **#5 defer warm burst** (frontend-only).
5. **#9 (sleep removal half)** + **#11a eager token warm** (one-liners in `main.go`/manager construction).
6. **#12 hover-gate prefetch** (~5 lines).

**Phase 2 — Structural (order matters):**
1. **#2 metaStore TTL/SWR mechanism** — prerequisite for the rest of this phase.
2. **#3 top-tracks/albums caching** (depends on #2) — with #1 already landed, warm artist pages become near-instant end to end.
3. **#4 library collection persistence** (depends on #2; benefits from #7) — the big home-page lever.
4. **#9 (retry half)**: session-aware `GetArtistRelated` + `session:connected` refetch.
5. **#10 overview TTL cache** (independent, small; slot anywhere).

**Phase 3 — Polish/hygiene:** #14 + #15 together (virtualized grids make per-page notify safe), then §3.16 items opportunistically. Also honor `Retry-After` in `client.go:1248-1256` as rate-limit hardening alongside any change that adds startup traffic.

**Dependency notes:** #3 and #4 both block on #2. #15 is a safety enabler for #14's per-page notify. #1 is independent of everything and should land first so all subsequent backend caching wins are actually visible per-section. Nothing in Phase 1 conflicts with Phase 2 designs.

---

## 5. Measurement Plan

**Ground rules:** Production builds only — `main.tsx:50` wraps the app in StrictMode, which double-invokes mount effects in dev and inflates artist-page network counts up to 2x (verified). Fix nothing based on `vite dev` timings. Take medians of ≥5 runs per scenario; test both cold boot (>1h since last run, so the OAuth refresh fires) and warm relaunch.

**Instrumentation (cheap, temporary):**
- **Frontend RPC timing:** wrap `rpc.ts:16-37` with `performance.now()` deltas per method, logged as `method,ms,ok`. This captures every number that matters on both surfaces from one choke point.
- **Section paint marks:** `performance.mark` in ArtistPage when each of `artist/topTracks/albums/related` commits, and in LibraryPage on first Songs rows rendered; `performance.measure` against navigation/mount start. Before #1, all four marks coincide — the after-diff is the headline artifact.
- **Go-side:** timestamped log lines already exist per request (`client.go:1210-1236`); add one line each for token-refresh start/end (`auth.go:180/241`), pathfinder flight start/end (`overview.go:44`), and `Startup()` invocation — enough to reconstruct the cold-boot serialization.

**Scenario matrix:**
| Scenario | Metric | Targets after Phase 1+2 |
|---|---|---|
| Cold launch → home | app start → first Songs rows painted | −0.5-1.5s (from #4/#5/#6/#11; scales with library size) |
| Warm relaunch → home | same | near-instant list from snapshot (#4) |
| Launch → immediately open artist | per-section paint marks; related present? | related no longer silently absent (#9); −100-300ms (#8) |
| Warm artist revisit | related/top-tracks/albums paint marks | related ~0ms after mount (#1); top-tracks/albums from cache (#3) |
| Cold artist visit | same + pathfinder flight duration | other sections stop waiting on the flight (#1); flight itself unchanged |
| Library size sensitivity | repeat home scenarios at ~100 / ~500 / 1000+ items | validates #4/#7 scaling claims |

Also record the request count reaching Spotify in the first 5s of launch (Go log grep) before/after #5 — the contention claim should show as fewer in-flight requests overlapping the visible fetch, and zero 429s.

---

## 6. Checked and Cleared (Refuted)

- **"Nothing refreshes the OAuth token during the boot window"** — refuted: `Startup()` (fired ~500ms after server start, during the Electron health-poll window) runs `startSessionAsync`, which calls `auth.GetAccessToken` on the shared manager (`app/app.go:265-282, 651`), so a background refresh does occur before the frontend's first call in the normal case; racing callers coalesce on `refreshMu` and reuse the in-flight result. The *mechanics* of serialized refresh are real and the residual race/edge cases are covered conservatively as opportunity #11 — but the "no eager refresh exists" framing was checked against the code and cleared.
