# Performance Analysis — aria.fm

**Generated:** 2026-05-26 · **Scan level:** exhaustive · **Scope:** Go backend (`app/`, `internal/`), Rust FFI (`librespot-ffi/`), React/TS frontend (`frontend/src/`)

> **Historical snapshot.** Written against the Wails v3 build (pre-0.3.0). Since
> then: the app moved to an Electron shell over a local Iris HTTP/WS server
> (the "Wails bridge" below is now `POST /api/<Method>` + `/ws`, and the
> [Wails v3 runtime section](#wails-v3-runtime--capabilities-the-sweep-under-used)
> no longer applies); the `librespot-ffi/` tree is a separate repo consumed
> prebuilt; and the backend-owned paging + render-storm items (B1, F1, F2,
> F3, F4) were addressed in 0.2.0–0.2.1. `file:line` references are from the
> May 2026 tree. Kept for the architectural reasoning; see
> `perf-research-2026-07-13.md` for the later plan.
>
> The Electron shell, the HTTP/WS server and the React frontend have gone
> since as well (the native cut-over, aria.fm-i24e): the UI is now drawn in
> Go and calls `app.App` in-process, so the frontend findings below (F*)
> describe code that is not in this tree, at tag `v0.8.2` at the latest.

This document catalogs concrete, code-level performance opportunities found by reading the source. Findings are ranked **High / Medium / Low** by expected user-visible impact, and each is tied to a specific `file:line` with a proposed fix. The two highest-impact items compound each other (a frontend pagination cascade feeding a backend N+1), so they should be read together.

> **Read the [Architectural section](#architectural-heavy-lifting-that-belongs-behind-the-go-seam) too.** The point fixes below shave milliseconds; the architectural candidates (A1–A4) ask *which side of the Go↔JS seam the orchestration logic belongs on*. A1 alone subsumes three of the point fixes (B1 + F1 + F2). Performance is the side effect there — the real win is locality and testability.

---

## Top opportunities at a glance

| # | Sev | Area | Symptom | Location |
|---|-----|------|---------|----------|
| B1 | **High** | Backend | Album pagination re-fetches the entire album every page (N+1) | `app/app.go:1249` |
| F1 | **High** | Frontend | Album/Playlist pages eagerly cascade-load every page on mount | `AlbumPage.tsx:111`, `PlaylistPage.tsx:144` |
| F2 | **High** | Frontend | Library `userContext` reallocates + notifies subscribers every page | `lib/userContext.ts:86` |
| F3 | Med | Frontend | `TrackRow` not memoized; array-index keys; unstable callbacks | `LibraryPage.tsx:282` |
| F4 | Med | Frontend | 650+ `warmAlbum`/`warmArtist` calls fire at once on list mount | `TrackRow.tsx:88` |
| F5 | Med | Frontend | Search fetches all 4 result types when one tab is shown | `SearchPage.tsx:64` |
| B2 | Med | Backend | `stateChanged` double full-JSON-marshals playback state every 2s | `app/app.go:1449` |
| B3 | Med | Backend | Cache-usage dir walk runs every 30s regardless of change | `internal/cache/cache.go:56` |
| B4 | Med | Audio | PCM trampoline allocates a fresh buffer + double-locks per packet | `internal/librespot/pcm.go:44` |
| B5 | Med | Audio | Unbuffered `io.Pipe` couples decode thread to oto read cadence | `internal/audio/player.go:74` |
| F6 | Med | Frontend | Per-render array/closure allocations defeat child memoization | `ArtistPage.tsx:133`, `LibraryGrids.tsx:58` |
| B6 | Low | Backend | 429 retry ignores Spotify's `Retry-After` header | `internal/webapi/client.go:920` |
| B7 | Low | Backend | `resolveAriaDeviceID` always sleeps 300ms before first probe | `app/app.go:1469` |
| F7 | Low | Frontend | `NowPlayingBar` 250ms interval re-renders 4×/s; lyrics rAF idles at 60Hz | `NowPlayingBar.tsx:84`, `LyricsPage.tsx:301` |
| F8 | Low | Frontend | Evicted blob URLs never revoked (~75 MB ceiling) | `lib/imageCache.ts:114` |

---

## HIGH severity

### B1 — Album pagination re-fetches the whole album on every page (backend N+1)

**`app/app.go:1249-1255`**

```go
func (a *App) GetAlbumTracks(id string, limit, offset int) (*types.AlbumTracksPage, error) {
	parent, err := a.api.GetAlbum(a.ctx, id)   // full album (+ inline 50 tracks) fetched EVERY page
	if err != nil {
		return nil, err
	}
	return a.api.GetAlbumTracks(a.ctx, id, parent, limit, offset)
}
```

`GetAlbumTracks` only needs `parent` to hydrate each track's `Album` field (see `webapi/client.go:233 hydrateAlbumTracks`). But it re-fetches the **entire** `/v1/albums/{id}` response — which itself carries an inline 50-track page — on **every** paginated call, then throws all of that away except the album header. So each "load more" costs **two** Spotify requests instead of one, and the discarded payload is the largest response in the album flow.

This compounds directly with **F1**: the frontend cascades `loadMore()` until the whole album is loaded, so a 200-track compilation triggers ~4 pages × (`GetAlbum` + `GetAlbumTracks`) = ~4 redundant full-album fetches back-to-back, serialized.

**Fix options (pick one):**
- Memoize the parent album: a tiny `map[string]*types.Album` with a short TTL (the album header is immutable for the session), so pages 2..N reuse page 1's fetch.
- Have the frontend pass the album header it already holds (it called `GetAlbum` to render the page) so the backend skips the lookup entirely.
- Hydrate `Track.Album` on the JS side from the album already in memory and drop the backend hydration for paginated tracks.

**Expected win:** halves album-page network calls and removes the largest redundant payload; most visible on long albums/compilations.

---

### F1 — Album & Playlist pages eagerly cascade-load every page on mount

**`AlbumPage.tsx:111-116`, `PlaylistPage.tsx:144-149`**

```tsx
useEffect(() => {
  if (!album?.tracks) return;
  if (tracks.length < album.tracks.total) {
    loadMore();          // re-fires on every tracks.length change → fetch → setState → effect → fetch …
  }
}, [album?.tracks, tracks.length, loadMore]);
```

The effect depends on `tracks.length`, so each fetched page mutates state, re-runs the effect, and immediately fires the next `loadMore()`. The result is a synchronous-feeling chain of serialized `await`s that loads the *entire* album/playlist on open — even though the viewport shows ~10 rows. For a 1000-track playlist that's ~10 serial round-trips before the list settles, and (via **B1**) ~20 backend Spotify calls.

`LibraryPage.tsx` already does this correctly with an `IntersectionObserver` sentinel — that pattern should be lifted into Album/Playlist pages.

**Fix:**
- Replace the eager effect with the `IntersectionObserver` sentinel pattern already in `LibraryPage`, loading the next page only as the user scrolls near the bottom.
- Add a `hasMoreRef`/`donePaging` guard so the effect can't re-trigger after the final page.
- Use an `AbortController` so navigating away cancels in-flight pages.

**Expected win:** album/playlist open becomes one round-trip instead of N; no more UI-thread serialization on long lists.

---

### F2 — `userContext` reallocates the array and notifies all subscribers on every page

**`lib/userContext.ts:86-106`**

```ts
for (;;) {
  const page = await backend.GetSavedAlbums(PAGE, offset);
  acc.push(...page.items.map((i) => i.album));
  offset += page.items.length;
  albums = [...acc];   // brand-new array every page
  albumsTotal = page.total;
  notify();            // every subscriber re-renders, re-painting all prior cards
  if (page.items.length === 0 || offset >= page.total) break;
}
```

Loading a 1000-album library spins ~20 pages; each page allocates a fresh array and fires `notify()`, so every subscribed grid re-renders ~20 times, re-painting all previously-rendered cards plus the new batch. The same shape applies to other `ensureSaved*` loaders in this file.

**Fix:** batch notifications — `notify()` once at the end of the full load (or every ~5 pages for progressive feel), and reassign `albums` once rather than per page.

**Expected win:** O(1) re-renders instead of O(pages) during library hydration; large libraries stop janking on first open.

---

## MEDIUM severity

### F3 — `TrackRow` is not memoized; keys use the array index; callbacks are unstable

**`LibraryPage.tsx:282-298`** (and the other track lists)

```tsx
{items.map((it, i) => (
  <TrackRow
    key={`${it.track.uri}-${i}`}   // array index in key → breaks reconciliation on delete
    track={it.track}
    onPlay={onPlay}                // new function identity each parent render
    onTogglePlayback={onTogglePlayback}
    onAddToQueue={onAddToQueue}
  />
))}
```

`TrackRow` isn't wrapped in `React.memo`, the handlers from `App.tsx` are fresh references each render, and the key embeds the array index. With ~650 library rows, any parent re-render re-instantiates all rows, and removing a saved track shifts every subsequent index so React mismatches old DOM to new rows.

**Fix:** `React.memo(TrackRow)` with a comparator on the props that actually change (`track.id`, `isCurrent`, `isPlaying`, `isPending`); `useCallback` the handlers in `App.tsx`; key by `it.track.uri`/`id` only.

---

### F4 — 650+ `warmAlbum`/`warmArtist` calls fire simultaneously on list mount

**`TrackRow.tsx:88-91`**

```tsx
useEffect(() => {
  warmAlbum(track.album.id);
  for (const a of track.artists) warmArtist(a.id);
}, [track.album.id, track.artists]);
```

Every row warms its album + artists on mount. On the Library page that's ~650 `warmAlbum` + ~1300 `warmArtist` calls landing at once. The `entityCache` dedupes by ID and batches the eventual backend calls (good), but the per-row function-call storm and the queue churn are avoidable.

**Fix:** hoist warming to the parent and warm only the IDs currently in view via an `IntersectionObserver` on rows, or collect unique IDs from the visible window in one pass.

---

### F5 — Search fetches all four result types for every query

**`SearchPage.tsx:64-70`**

```tsx
const r = await backend.Search(query.trim(), KINDS.map((k) => k.kind), PAGE_SIZE, 0);
```

Each query asks Spotify for tracks + albums + artists + playlists even though the UI shows one tab; the other three are rendered hidden. (The 300ms debounce at `SearchPage.tsx:62` is correct and should stay.)

**Fix:** fetch only the active tab on query; lazy-load the other tabs on first switch (optionally prefetch on tab hover).

---

### B2 — `stateChanged` double full-JSON-marshals the playback state every 2s

**`app/app.go:1449-1459`**

```go
func (a *App) stateChanged(next *types.PlaybackState) bool {
	...
	pb, _ := json.Marshal(prev)   // prev was already known from last cycle
	nb, _ := json.Marshal(next)
	return string(pb) != string(nb)
}
```

`emitLoop` polls every 2s and calls this to decide whether to emit. It marshals **both** snapshots to JSON and string-compares. `prev` hasn't changed since last tick, so its marshal is redundant, and a full `PlaybackState` marshal is heavier than the comparison needs to be.

**Fix:** cache `prev`'s marshaled bytes (marshal once when stored), or compare a cheap signature — `Item.URI` + `IsPlaying` + a coarse `ProgressMs` bucket + `Device.VolumePercent` + `Shuffle`/`Repeat`. Absolute cost is small, but it's pure waste on a fixed timer and scales with the `Track` shape.

---

### B3 — Cache-usage directory walk runs every 30s regardless of change

**`internal/cache/cache.go:56-82`** driven by **`App.tsx:137`** (`setInterval(refreshCache, 30_000)`)

`GetCacheStats` → `cache.Usage` does a full `filepath.WalkDir` with a `Stat` per file. At the 8 GiB cap that's ~2300 stat syscalls every 30 seconds whether or not the cache changed, the entire time the app is open.

**Fix:** cache the computed total and recompute on a meaningful trigger (track-cached / session events, or Preferences open) plus a much longer fallback interval; or debounce/cache the walk result for a few minutes. The function's own docstring assumes on-demand use — the 30s timer turns it into steady background I/O.

---

### B4 — PCM trampoline allocates per packet and double-locks on the realtime path

**`internal/librespot/pcm.go:44-62`**

```go
func pcmTrampoline(ptr uintptr, n uintptr) uintptr {
	globalMu.RLock(); s := global; globalMu.RUnlock()   // lock #1, per packet
	...
	s.mu.Lock(); handler := s.pcmHandler; s.mu.Unlock() // lock #2, per packet
	...
	buf := make([]byte, n)                              // fresh alloc, per packet
	copy(buf, unsafe.Slice((*byte)(unsafe.Pointer(ptr)), n))
	handler(buf)
	return 0
}
```

This runs on librespot's player thread for **every decoded packet**. It takes two mutexes to read a handler that is effectively set once at startup, and allocates a new `[]byte` each call, adding GC pressure to the audio hot path. Because the consumer (`audio.Player.Write` → unbuffered `io.Pipe`) copies the bytes **synchronously** before `Write` returns, the buffer is free to reuse the moment `handler` returns — retention isn't actually needed.

**Fix:** store the handler in an `atomic.Pointer[PCMHandler]` (lock-free read), and reuse a per-session double-buffer or `sync.Pool` slice instead of allocating each packet. Same applies to `eventTrampoline` (`session.go:287`) on its lower-frequency path.

---

### B5 — Unbuffered `io.Pipe` tightly couples the decode thread to oto's read cadence

**`internal/audio/player.go:74-89`**

```go
r, w := io.Pipe()      // io.Pipe is UNBUFFERED
op := ctx.NewPlayer(r)
...
func (p *Player) Write(b []byte) (int, error) { return p.pipeW.Write(b) }
```

`io.Pipe` hands each `Write` directly to a matching `Read`; there is **zero** buffering between librespot's FFI decode callback and oto's pull loop. The backpressure is intentional and correct, but with no slack, any scheduler jitter on either thread risks an oto underrun (audible glitch). The `CallbackSink` realtime pacing in `librespot-ffi/src/callback_sink.rs:118` already assumes the consumer blocks on a ring buffer — but on the Go side there is no ring, just a rendezvous.

**Fix:** interpose a small fixed-size ring (e.g. a buffered channel of pooled chunks, or a bounded byte buffer sized to ~100–200 ms) between `Write` and oto. This preserves backpressure (producer still blocks when the ring is full) while absorbing jitter. Trade-off: adds up to ~200 ms of latency to pause/seek flush — but `Drain()` already resets oto on pause (`player.go:108`), so the ring would just need a matching clear.

---

### F6 — Per-render array & closure allocations defeat child memoization

- **`ArtistPage.tsx:133-135`** — `topTracks.slice(0, TOP_TRACKS_VISIBLE)` builds a new array every render, re-rendering the top-track `TrackRow`s. → `useMemo`.
- **`LibraryGrids.tsx:58-76`** (and the album/artist/playlist grids) — inline `onClick={() => …}` per card creates fresh closures each render, so `AlbumCard` always re-renders. → `useCallback` + `React.memo(AlbumCard)`.

---

## LOW severity

### B6 — 429 retry ignores Spotify's `Retry-After`

**`internal/webapi/client.go:920-924`** sleeps a fixed `retryDelay` (500 ms) on any retryable status, including 429 (`isRetryable`, `client.go:994`). When Spotify rate-limits, it returns a `Retry-After` header (often several seconds); retrying after 500 ms typically earns a second 429 and wastes the single retry budget.

**Fix:** on 429, parse `Retry-After` and sleep that value (capped to something sane, e.g. ≤5 s); fall back to `retryDelay` when absent.

### B7 — `resolveAriaDeviceID` always sleeps before the first probe

**`app/app.go:1469-1492`** sleeps 300 ms at the **top** of the loop, so the device ID can't land sooner than 300 ms even when `/devices` would already list aria.fm. Minor, but it adds a floor to first-play latency after connect.

**Fix:** probe immediately, then back off on miss.

### F7 — Progress/lyrics tick loops run hotter than needed

- **`NowPlayingBar.tsx:81-88`** — a 250 ms `setInterval` re-renders the whole bar 4×/s while playing. Acceptable, but a CSS `transform: scaleX()` progress fill (driven once per track with `transition`) would move the visual update off the React render path.
- **`LyricsPage.tsx:301-312`** — a `requestAnimationFrame` loop runs at ~60 Hz while synced even when `activeIndex` doesn't change (the state update short-circuits, but the rAF keeps scheduling). Gating the next rAF until near the next line boundary would idle the loop between crossings.

### F8 — Evicted blob URLs are never revoked

**`lib/imageCache.ts:112-129`** intentionally skips `URL.revokeObjectURL` on LRU eviction to avoid broken-image flashes; at 1500 entries this is a ~75 MB ceiling, not a leak that grows unbounded. Optionally revoke on a delay (e.g. 30 s after eviction) to reclaim memory once mounted `<img>`s have repainted.

---

## Architectural: heavy lifting that belongs behind the Go seam

The findings above are point fixes. This section is different in kind: it's an **architecture** observation, framed in the deepening vocabulary (deep/shallow *module*, *seam*, *leverage*, *locality*, the *deletion test*). The performance win is a side effect — the primary win is locality and testability.

### The shape of the problem

The **seam** between Go and the WebView is the Wails bridge. Today that seam exposes a **shallow interface**: thin per-page, per-id calls — `GetSavedAlbums(limit, offset)`, `GetAlbum(id)`, `GetArtists(ids≤50)`, `CheckSavedTracks(ids≤50)`. Each call forces the *caller* to know pagination math, Spotify's per-endpoint chunk caps (50 artists / 20 albums / 50 contains), in-flight dedup, and result accumulation.

Because the Go interface is shallow, the frontend grew a ~1000-line orchestration layer to carry that knowledge: `lib/userContext.ts` (paged accumulation), `lib/entityCache.ts` (batch-queue coalescing, 277 LOC), `lib/librarySet.ts` (contains-chunking + optimistic write-back), `lib/imageCache.ts` + `lib/idbCache.ts` (blob LRU + IndexedDB). These JS modules are **deep for the frontend** — but they are deep only because they are compensating for a shallow seam. The coordination they encode (concurrency, dedup, chunking, caching) is exactly what Go does natively, and it currently runs single-threaded in the WebView with one bridge round-trip per page/id.

**Deletion test on `entityCache.ts`:** delete it, and the batch/dedup/chunk logic reappears in every page that lists tracks — it earns its keep *as a module*. The question deepening asks is not "should this module exist" but "**which side of the seam should it live on**." Move the coordination behind a deeper Go interface and the JS module collapses from an orchestration engine to a thin render-side memo of what the backend already resolved.

> Note: this *extends* the project's stated "hand-written, reflection-free type boundary" principle (README) rather than fighting it — a deeper interface means a few more hand-written Wails wrappers, each carrying far more leverage. It does not touch the settled FFI-first transport decision.

### Deepening candidates

**A1 — Library collection module (Go owns full-collection paging).**
- *Files:* `app/app.go` (`GetSavedAlbums`/`GetSavedTracks`/`GetMyPlaylists`/`GetPlaylistTracks`/`GetAlbumTracks`), `lib/userContext.ts`, `pages/AlbumPage.tsx`, `pages/PlaylistPage.tsx`.
- *Problem:* the paged loop lives in JS (serial `await` per page across the bridge), duplicated across three callers, and amplified by the eager cascade (F1) and the per-page album re-fetch (B1).
- *Solution:* a deeper interface — e.g. `GetSavedAlbums() → full set` — that fans the pages out concurrently in Go (`errgroup`, bounded), knowing `total` after page 1. Same shape for playlist/album tracks.
- *Benefits:* **Leverage** — one call returns the whole collection; ~20 bridge round-trips collapse to 1. **Locality** — paging concentrates in one Go module instead of three JS call sites, and B1+F1+F2 all dissolve at once. **Tests** — the paging logic becomes testable in Go through one interface, against a stub `webapi`; today it is effectively untested JS spread across pages.

**A2 — Entity hydration module (Go owns the warm-queue).**
- *Files:* `lib/entityCache.ts`, `app/app.go` (`GetArtists`/`GetAlbums`).
- *Problem:* `entityCache.ts` is a shallow shadow of the Spotify batch endpoints — 277 LOC of timers, per-id batch promises, chunk caps, dedup. All of it exists to turn "warm these ids" into ≤50/≤20 calls.
- *Solution:* a `HydrateEntities(albumIDs, artistIDs)` interface that dedupes, chunks, fans out concurrently, and caches server-side (TTL/LRU). The frontend keeps only a thin sync map for first-paint reads (`peekAlbum`).
- *Benefits:* **Locality** — the chunk/dedup/cache invariants live in one Go module, in the language that has goroutines. **Leverage** — callers say "warm these," nothing more. **Tests** — chunking and dedup are unit-testable behind the interface rather than buried in promise plumbing.

**A3 — Saved-state module (Go owns contains-batching).**
- *Files:* `lib/librarySet.ts`, `app/app.go` (`CheckSaved*`/`Save*`/`Remove*`/`Follow*`).
- *Problem:* `librarySet.ts` re-implements the same queue→chunk-50→write-back→invalidate dance for saved/followed booleans.
- *Solution:* an `AreSaved(kind, ids)` interface plus mutations that keep an authoritative Go-side cache; the frontend subscribes for reactive label/checkmark updates.
- *Benefits:* same locality/leverage story; the optimistic-write-then-invalidate invariant lives once, in Go, and is testable there.

**A4 — Image module (relocate the caching seam to a Go asset handler).** *(largest change; flag before committing)*
- *Files:* `lib/imageCache.ts`, `lib/idbCache.ts`, `main.go` (Wails `AssetOptions`).
- *Problem:* the image fetch+cache **seam currently lives in the WebView** — fetch → blob → IndexedDB → object URL — ~500 LOC, plus the only real memory ceiling in the app (F8, ~75 MB of un-revoked blob URLs).
- *Solution:* register a Wails v3 **`ServeHTTP` service** (`application.ServiceOptions{Route: "/img"}` + a `ServeHTTP(w, r)` method, route captured in `ServiceStartup`), backed by an on-disk cache. Frontend points `<img src="/img?u=…">` at it. The browser's native `<img>` becomes the adapter — native HTTP caching, native lazy-load, zero blobs, zero IndexedDB. The v3 docs name this exact use case ("serving images… standard HTML tags with src"); it's the production asset mechanism, not a dev-only hook.
- *Benefits:* **Deletion test passes hard** — both JS modules disappear and complexity does *not* reappear, because the browser's own image pipeline absorbs it. **Locality** — image bytes cached on disk in one Go place. The memory ceiling is gone. *Caveat (narrowed):* feasibility is confirmed by the v3 runtime; the one open check is whether WebKitGTK honors `Cache-Control` from the handler so its native cache does the LRU. Still the highest-effort item by code volume.

### Where Go can't help

Deepening the seam does nothing for the render side. F3 (memoize `TrackRow`, stable keys), F4 (warm only visible rows), F6 (per-render allocations), and list virtualization are inherently the WebView's job — the bridge result still has to render efficiently.

### Libraries to consider — adapters behind the seam, never in the interface

A library only ever lives in the **implementation** of a deepened Go module — it must not leak into the interface the frontend sees, and it earns its place only if it passes the deletion test (concentrates complexity we'd otherwise hand-roll). Two non-obvious scale facts gate every choice here: this is a **single-user desktop app**, and the entity caches cap at ~80 entries (`entityCache.ts:18`). That rules out the server-grade caches — they solve throughput/contention we don't have.

| Need | Pick | Why / scope |
|------|------|-------------|
| In-flight request dedup (A2, A3; also B1's parent-album fetch) | **`golang.org/x/sync/singleflight`** | The maintained, semi-official primitive that *is* the hand-rolled "pending promise" map in `entityCache.ts`/`librarySet.ts`. Collapses N concurrent identical fetches to one, shares the result. This is the one genuine high-leverage find — slots cleanly behind the A2/A3 seam. |
| Concurrent paging (A1) | **`golang.org/x/sync/errgroup`** | Not a cache at all — bounded fan-out for parallel page fetches once `total` is known. |
| Small in-memory entity / saved-state cache (A2, A3) | **`hashicorp/golang-lru`** *(if a map+mutex isn't enough)* | Simplest dep that passes the deletion test at ~80 entries. **Do not** reach for `ristretto`/`otter` here — they're server-scale (millions of ops/sec); importing them for this is padding, not depth. |
| Image cache on disk (A4) | **stdlib first** | Spotify CDN image URLs are immutable, so a small disk cache keyed by URL hash beats a full RFC-9111 HTTP cache. If a lib is genuinely wanted, `bartventer/httpcache` is the maintained option; the well-known `gregjones/httpcache` is "done"/unmaintained. Verify the need first. |
| Audio path (B4, B5) | **stdlib only** | `sync.Pool` to kill the per-packet allocation, a small bounded ring to decouple decode↔oto. A ring-buffer dependency would be noise. |

Net: the research conclusion is *use less than instinct suggests*. The single clear win is **`singleflight`**; everything else is `x/sync` + at most a trivial LRU + stdlib. (Decision recorded so a future architecture pass doesn't re-suggest server-grade caches for an 80-entry desktop cache.)

### Wails v3 runtime — capabilities the sweep under-used

The point-fix sweep treated the Wails bridge as a fixed substrate. The v3 runtime offers two mechanisms that change the design of the candidates above (verified against the v3 docs, not v2):

- **`ServeHTTP` services.** A service can register a `Route` (`application.ServiceOptions{Route: "/img"}`) and implement Go's standard `ServeHTTP(w, r)`; the frontend reaches it with a plain URL (`<img src="/img?u=…">` or `fetch`). The v3 docs name this exact use case — *"serving images, videos, or large files… standard HTML tags with src attributes."* This makes **A4 a native, documented pattern** rather than a feasibility spike, and it generalizes: any large/binary payload (cover art, lyrics blobs, future media) can travel the HTTP path instead of being marshaled through a `Call` return.
- **Event-streaming for large data.** v3 documents emitting progressive `app.Event.Emit` events as the idiomatic alternative to returning a large payload from one `Call`. This **refines A1**: the deep paging module can emit pages as events as they resolve — progressive paint, no single giant JSON marshal across the bridge, and the client cascade disappears rather than being collapsed into one big call.

*(Maintainability aside, not performance, and deliberately chosen): v3's `wails3 generate bindings` codegen would replace the hand-written `frontend/src/lib/backend.ts`, but that contradicts the project's stated reflection-free, hand-written boundary. Noted as a known tradeoff, not a recommendation.)*

## Suggested sequencing

Two ways to read this, depending on appetite.

**If treating these as point fixes:**

1. **B1 + F1 together** — they compound; fixing one without the other leaves half the waste. Highest ROI.
2. **F2, F3, F4** — library-page render/hydration storms; big perceived-smoothness win on large libraries.
3. **B2, B3** — trim steady-state background CPU/I/O while the app idles.
4. **B4, B5** — audio-path robustness; lower frequency of user-visible payoff but they harden the realtime path.
5. **F5, F6, B6, B7, F7, F8** — incremental polish.

**If treating the architecture first (preferred):** **A1** subsumes B1 + F1 + F2 in a single deepening, so do it before the point fixes in that cluster. **A2** and **A3** then retire most of `entityCache.ts`/`librarySet.ts`, taking F4's churn with them. Land **F3/F6** (render side) regardless — A-items don't touch it. Treat **A4** as a separate spike (verify the Wails asset-handler hook first). B2/B3/B4/B5 and the remaining lows stay as independent point fixes either way.

## Verification notes

All findings are from static reading of the source at the listed `file:line` (exhaustive scan, 2026-05-26). None were confirmed with a profiler or runtime measurement. Before investing in any item, capture a baseline: a Go CPU/heap profile (`pprof`) around `emitLoop`/the PCM trampoline for B2/B4, and a React Profiler trace on Library/Album open for F1–F4. The rankings reflect expected impact from code structure, not measured timings.
