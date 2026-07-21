// Route is the discriminated union backing the in-app nav stack. Primary
// routes (library, search) are sidebar entry points; detail routes carry
// the Spotify ID they're rendering. Adding a new content surface = add a
// variant here, render it in App.tsx, and call useNav().navigate({...}).
export type Route =
  | { kind: "library" }
  | { kind: "search" }
  | { kind: "stations" }
  | { kind: "album"; id: string }
  | { kind: "artist"; id: string }
  | { kind: "playlist"; id: string }
  | { kind: "station"; seed: string }
  | { kind: "show"; id: string }
  | { kind: "episode"; id: string };

export type PrimaryRouteKind = "library" | "search" | "stations";

export function isPrimaryRoute(
  r: Route,
): r is Extract<Route, { kind: PrimaryRouteKind }> {
  return r.kind === "library" || r.kind === "search" || r.kind === "stations";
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

// CacheStats mirrors pkg/types.CacheStats. Surfaced in the sidebar footer
// to show the librespot audio-cache footprint. enabled=false when no
// cache root was resolved at startup — readout hides itself.
export interface CacheStats {
  enabled: boolean;
  used_bytes: number;
  file_count: number;
  limit_bytes: number;
  path: string;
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
}

// DJSettings mirrors internal/settings.DJSettings (aria.fm-f76g).
export interface DJSettings {
  enabled: boolean;
  cadence: number;
  voice: string;
  command: string;
}

// DJStatus mirrors app.DJStatus — whether the byodj binary resolves and
// whether the managed daemon currently runs.
export interface DJStatus {
  installed: boolean;
  running: boolean;
  command: string;
}

// DJShow mirrors byodj's Show document (byodj-nok). The station is a
// document — this shape is also the future seed format.
export interface DJShow {
  id: string;
  name: string;
  cast: { host: string; share: number }[];
  anchors: string[];
  radius: number;
  drift: Record<string, number>;
  cadence: number;
  lore: string[];
}

// DJHost mirrors byodj host customization (byodj-7hf): traits select
// which authored lines a host says — plus prefers, minus bans.
export interface DJHost {
  id: string;
  name: string;
  plus: string[];
  minus: string[];
}

export interface DJHostList {
  traits_vocab: string[];
  hosts: DJHost[];
}

export interface DJShowList {
  active: string | null;
  shows: DJShow[];
}

// Settings mirrors internal/settings.Settings.
export interface Settings {
  cache: CacheSettings;
  update: UpdateSettings;
  ui?: UISettings;
  dj?: DJSettings;
}

// UpdateInfo mirrors updater.UpdateInfo — the result of a version check.
export interface UpdateInfo {
  available: boolean;
  version: string;
  notes: string;
  download_url: string;
  // How ApplyUpdate lands: "swap" (binary replaced; restart to finish)
  // or "installer" (windows; a launched installer takes over).
  method: "swap" | "installer";
}
