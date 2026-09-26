// Route is the discriminated union backing the in-app nav stack. Primary
// routes (library, search) are sidebar entry points; detail routes carry
// the Spotify ID they're rendering. Adding a new content surface = add a
// variant here, render it in App.tsx, and call useNav().navigate({...}).
export type Route =
  | { kind: "library" }
  | { kind: "search" }
  | { kind: "album"; id: string }
  | { kind: "artist"; id: string }
  | { kind: "playlist"; id: string }
  | { kind: "station"; seed: string }
  | { kind: "show"; id: string }
  | { kind: "episode"; id: string };

export type PrimaryRouteKind = "library" | "search";

export function isPrimaryRoute(
  r: Route,
): r is Extract<Route, { kind: PrimaryRouteKind }> {
  return r.kind === "library" || r.kind === "search";
}

// routeKey is the stable identifier for a route used as the scroll-restore
// map key and for React render keys on detail pages.
export function routeKey(r: Route): string {
  if (isPrimaryRoute(r)) return r.kind;
  if (r.kind === "station") return `station:${r.seed}`;
  return `${r.kind}:${r.id}`;
}

// SessionLifecycle is the high-level state of Aria's controller-mode
// librespot session. Drives the connection banner + sidebar pill.
//
//   idle           signed out / pre-session
//   connecting     StartWithToken running, awaiting SESSION_CONNECTED
//   connected      Aria is the active Spotify device
//   reconnecting     session dropped; backoff retry in flight
//   disconnected     backoff exhausted; user must trigger manual retry
//   premium-required terminal: account is Spotify Free (aria needs Premium)
//   not-registered   terminal: account not on aria's Spotify dev-app allowlist
export type SessionLifecycle =
  | "idle"
  | "connecting"
  | "connected"
  | "reconnecting"
  | "disconnected"
  | "premium-required"
  | "not-registered";

export interface SessionStatePayload {
  state: SessionLifecycle;
  attempt: number;
  max_attempts: number;
  next_retry_in_ms: number;
}

// CachePart mirrors pkg/types.CachePart: one component of the on-disk cache.
// limit_bytes is 0 for a part with no cap.
export interface CachePart {
  name: string;
  used_bytes: number;
  file_count: number;
  limit_bytes: number;
}

// CacheStats mirrors pkg/types.CacheStats. enabled=false when no cache root
// was resolved at startup — readouts hide themselves.
//
// used_bytes and file_count are TOTALS across every part, not the audio cache
// alone. They were audio-only while the Preferences panel labelled them
// "used", which hid 634 MB of cover art and a metadata database behind a
// number that looked complete (aria.fm-5eld). limit_bytes remains the AUDIO
// cap — the only one the user sets — so anything comparing used against limit
// must use the audio part, not the total.
export interface CacheStats {
  enabled: boolean;
  used_bytes: number;
  file_count: number;
  limit_bytes: number;
  path: string;
  parts: CachePart[];
}

/** The named part, or undefined when the backend did not report one. */
export function cachePart(stats: CacheStats | null | undefined, name: string): CachePart | undefined {
  return stats?.parts?.find((p) => p.name === name);
}

// CacheSettings mirrors internal/settings.CacheSettings.
//   audio_limit_bytes: 0 = unlimited, otherwise the LRU cap.
export interface CacheSettings {
  audio_limit_bytes: number;
}

// UpdateSettings mirrors internal/settings.UpdateSettings.
export interface UpdateSettings {
  auto_check: boolean;
  // Optional: settings.json files from before What's New existed lack
  // both keys; treat missing auto-show as on.
  whats_new_auto_show?: boolean;
  last_seen_version?: string;
}

// WhatsNewNotes mirrors whatsnew.Notes — the user-facing announcement
// for one version, authored as front-matter in docs/releases/<tag>.md.
export interface WhatsNewNotes {
  version: string;
  bullets: string[];
  changelog_url: string;
}

// When the hotkey hint caps render: always, only while Ctrl/⌘ is held,
// or never (Preferences ▸ General).
export type HotkeyHintMode = "always" | "hold" | "never";

// UISettings mirrors internal/settings.UISettings. hotkey_hints stays a
// plain string here — files from older builds may lack it; hintPrefs
// normalizes unknown values to "always".
export interface UISettings {
  hotkey_hints?: string;
  // The selected palette (Preferences > Appearance, aria.fm-dxxs). One
  // self-describing string: "aria", "omarchy", "builtin:<slug>" or
  // "custom:<slug>". Optional because files written before this existed have
  // no such field; resolveTheme treats absent as "aria".
  theme?: string;
}

// Settings mirrors internal/settings.Settings.
export interface Settings {
  cache: CacheSettings;
  audio?: AudioSettings;
  update: UpdateSettings;
  ui?: UISettings;
  playback?: PlaybackSettings;
}

// PlaybackSettings mirrors internal/settings.PlaybackSettings — how playback
// behaves, as opposed to how it sounds (aria.fm-bq4w).
//   autoplay: "off" stops when the album, playlist or queue ends; "on" keeps
//     playing similar tracks; absent follows the Spotify account's own
//     setting, which is what aria.fm did before this was configurable.
//   normalisation: loudness normalisation. "off" (or absent) leaves the stream
//     at unity, which is what every build through librespot-ffi 0.1.6 did;
//     "auto" uses album gain in an album context and track gain otherwise;
//     "album" and "track" pin one of the two (aria.fm-ny3l).
export type AutoplayMode = "" | "off" | "on";

export type NormalisationMode = "" | "off" | "auto" | "album" | "track";

export interface PlaybackSettings {
  autoplay?: AutoplayMode;
  normalisation?: NormalisationMode;
}

// EQSettings mirrors internal/settings.EQSettings (aria.fm-q47y).
//   enabled: master bypass — false means bit-identical passthrough.
//   preset: display label ("flat", "rock", …, "custom"); the DSP runs
//     off gains only.
//   gains: dB per band, ordered like backend.GetEQBands() (31.25 Hz …
//     16 kHz), clamped to ±12 on apply.
export interface EQSettings {
  enabled: boolean;
  preset: string;
  gains: number[];
}

// EQPreset mirrors eq.Preset — a named gain vector from the canonical
// Go-side table (backend.GetEQPresets).
export interface EQPreset {
  name: string;
  gains: number[];
}

// AudioSettings mirrors internal/settings.AudioSettings.
export interface AudioSettings {
  volume_percent: number;
  eq?: EQSettings;
}

// UpdateInfo mirrors updater.UpdateInfo — the result of a version check.
export interface UpdateInfo {
  available: boolean;
  // Which of the three outcomes produced this result. "no_asset" means a
  // newer release exists but nothing in it can be applied to this install —
  // it is NOT the same as being up to date, and must never be worded as if
  // it were (aria.fm-dsvh).
  status: "up_to_date" | "available" | "no_asset";
  version: string;
  notes: string;
  download_url: string;
  // How ApplyUpdate lands: "swap" (binary replaced; restart to finish)
  // or "installer" (windows; a launched installer takes over).
  method: "swap" | "installer";
}
