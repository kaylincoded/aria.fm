# Migration Scope — Wails → Iris (Go core) + Electron (Chromium shell)

> **Why:** WebKitGTK caps the Linux webview at ~60fps (measured; [perf report](./webkit-hyprland-performance.md)).
> The only path past it is a Chromium shell. This scopes how much survives.
> **TL;DR:** ~95% of Go reused, **100% of React components** reused. New work = a transport seam
> (Iris server + a rewritten `lib/backend.ts` + a WS event shim) and an Electron shell.

---

## 1. What survives

| Code | Lines | Fate |
|------|-------|------|
| `internal/*` (audio, auth, cache, imgproxy, librespot FFI, library, lyrics, mpris, nowplaying, playback, search, settings, store, updater, webapi) | **4,083** | **Untouched** — zero Wails imports |
| `app/app.go` method bodies | ~1,900 | **Reused** — only their *exposure* changes (binding → HTTP) |
| `main.go` + 38 Wails call sites in `app.go` | ~230 | **Replaced** — Iris server + Electron own these |
| React components/pages | all | **Untouched** |
| `frontend/src/lib/backend.ts` (67 wrappers) | 1 file | **Rewritten** — `Call.ByName` → `fetch` |
| `frontend/src/lib/events.ts` (new WS shim) | new | drop-in `Events.On` over WebSocket |
| `Events.On` consumers (`App.tsx`, `QueuePanel.tsx`, `NowPlayingBar.tsx`) | 3 files | **Import swap only** if the shim keeps the signature |

The gnarly stuff — librespot Rust cgo FFI, oto/PulseAudio, MPRIS D-Bus, the SQLite store — is all pure
Go and moves verbatim. MPRIS arguably gets *better* living in a headless core.

---

## 2. Iris server (the new seam)

Iris is a good fit: built-in **router**, **`cache` middleware**, **`websocket`**, and static serving — the
batteries we need. The Go `App` keeps all its methods; we add an Iris layer in front.

```
iris.New()
  app.HandleDir("/", reactBuildFS)              // serve the React build
  app.Get("/img", cache.Handler(720h), imgproxy)  // imgproxy http.Handler + HTTP cache
  app.Get("/ws", websocket.Handler(hub))        // Go→frontend events
  api := app.Party("/api")
    api.Use(cache.Handler(...))  on the GET (read) group only
```

### 2.1 Route map (67 methods)

**Cacheable GETs** (read-only; already SQLite read-through — Iris `cache` adds an HTTP layer):
`GetAlbum`, `GetAlbumTracksAll`, `GetArtist`, `GetArtists`, `GetAlbums`, `GetArtistTopTracks`,
`GetArtistAlbums`, `GetArtistMonthlyListeners`, `GetPlaylist`, `GetPlaylistTracksAll`, `GetLyrics`,
`Search`, `GetSavedTracks`, `GetMyPlaylistsAll`, `GetSavedAlbumsAll`, `GetFollowedArtistsAll`,
`GetVersion`, `GetAccountProfile`, `GetSettings`, `SettingsPath`, `GetCacheStats`, `IsManagedInstall`,
`IsSignedIn`, `GetSessionState`, `GetCurrentUserID`, `GetCurrentTrack`, `GetPlaybackState`, `GetQueue`,
`GetLocalVolume`, `CheckForUpdate`, `CheckSavedTracks`, `CheckSavedAlbums`, `CheckFollowingArtists`,
`CheckSavedPlaylist`

> Tune cache TTLs per group: entity metadata long (it's immutable-ish + SQLite-backed); `Check*`/playback
> state **no-cache** (mutable). Iris `cache.Handler` is per-route, so this is just middleware placement.

**Mutations → POST** (no cache):
playback (`Play`, `Pause`, `Resume`, `Seek`, `Next`, `Previous`, `SetVolume`, `SetRepeat`, `SetShuffle`,
`PlayFromLibrary`, `ShuffleLibrary`, `AddToQueue`), library writes (`SaveTracks`, `RemoveSavedTracks`,
`SaveAlbums`, `RemoveSavedAlbums`, `FollowArtists`, `UnfollowArtists`, `FollowPlaylist`,
`UnfollowPlaylist`, `AddTracksToPlaylist`, `CreatePlaylist`, `ChangePlaylistDetails`), auth/lifecycle
(`SignIn`, `SignOut`, `RetryConnect`, `ApplyUpdate`, `SetAutoCheckUpdates`, `UpdateCacheLimit`,
`ClearCache`, `LogFrontend`, `Startup`, `Shutdown`).

Each handler is ~3 lines: decode JSON args → call the existing `app.Method(...)` → encode result/err.
A tiny reflection-or-codegen pass could auto-generate all 67; hand-writing is also fine (~300 lines).

### 2.2 Events → WebSocket (15 topics)

The 8 `.Emit()` sites broadcast these to the frontend; replace `wailsApp.EmitEvent(name, data)` with
`hub.Broadcast(name, data)`. Topics:
`aria:heartbeat`, `connect:{connected,credentials,ended,error,initialized,playing,revoked}`,
`playback:state`, `player:{paused,playing}`, `queue:state`, `session:state`, `update:available`,
`volume:local`.

The `App` struct loses `wailsApp`/`mainWindow`; it gains a `*ws.Hub` (or a callback) for emits. ~8 line-edits.

---

## 3. Frontend (mechanical)

### 3.1 `lib/backend.ts` — the only RPC file
```ts
// before
export const GetAlbum = (id: string): Promise<Album> =>
  Call.ByName(`${APP}.GetAlbum`, id);
// after
export const GetAlbum = (id: string): Promise<Album> =>
  rpc("GetAlbum", { id });        // fetch POST/GET → /api/getAlbum
```
One `rpc()` helper + 67 one-line wrappers (already one-liners today). Types unchanged.

### 3.2 `lib/events.ts` — drop-in WS shim
Keep the exact `Events.On(name, cb): () => void` signature so `App.tsx`, `QueuePanel.tsx`,
`NowPlayingBar.tsx` only change their import line:
```ts
// one WebSocket, fan out by topic; returns an unsubscribe fn
export function On(topic: string, cb: (ev: { data: unknown }) => void): () => void { … }
```
React components: **zero changes** (proven irrelevant to perf, so nothing to re-tune).

---

## 4. Electron shell (~150–200 lines)
- `main.js`: spawn the Go server as a sidecar (child_process), wait for health, create `BrowserWindow`
  (frameless / titlebar config to match the current Mac/Linux chrome), `loadURL('http://127.0.0.1:<port>')`.
- Window controls (`minimize/maximize/close/fullscreen`, currently Wails `Window.*`) → Electron IPC
  (`ipcMain` handlers + `preload` bridge). A handful of endpoints.
- Package: electron-builder; bundle the Go binary + librespot cdylib as resources.

---

## 5. Effort & risk

| Piece | Effort | Risk |
|------|--------|------|
| Iris server + 67 route adapters | 1–1.5 days | low (mechanical) |
| `.Emit` → WS hub (Go) | hours | low |
| `lib/backend.ts` rewrite + WS shim | hours | low |
| Electron shell + window IPC + packaging | 1–2 days | med (packaging/cdylib bundling, frameless chrome parity) |
| Verify Chromium hits 180 on this NVIDIA/Wayland box | **first** | **gating** — do before committing |

**Total: ~3–4 days.** Go ~95% reused, React 100% reused.

## 6. Open decisions
- **Confirm Chromium-on-Wayland actually hits >60 here** before any of this (cheap; do first).
- **All-platforms vs Linux-only:** Windows-Wails is already Chromium (WebView2); macOS WKWebView is fine.
  Electron-everywhere is uniform but heavy on mac/Win; Linux-only Electron means two shells.
- **Lighter than Electron?** The Go-core-as-server is shell-agnostic — a slimmer Chromium wrapper (or
  Tauri-with-a-Chromium-fork, CEF) could replace Electron later without touching Go/React.

> Note: making the Go core a local Iris HTTP/WS server is **not throwaway even if you stay on Wails** —
> it decouples backend from shell and directly enables the web/remote use case. `webapi`/`imgproxy`
> already think in HTTP.
