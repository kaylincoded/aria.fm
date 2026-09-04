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

// Settings mirrors internal/settings.Settings.
export interface Settings {
  cache: CacheSettings;
  audio?: AudioSettings;
  update: UpdateSettings;
  ui?: UISettings;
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
  version: string;
  notes: string;
  download_url: string;
  // How ApplyUpdate lands: "swap" (binary replaced; restart to finish)
  // or "installer" (windows; a launched installer takes over).
  method: "swap" | "installer";
}

// --- Sign-in stage (aria.fm-xzbk) ---
// Mirrors app.SignInState and friends (app/signin.go). Hand-mirrored, no
// codegen, like every other type in this file. One snapshot carries the
// whole truth about sign-in: the stage renders from it alone, never from a
// remembered delta, so a dropped ws frame or a reconnect cannot leave the
// UI in a state the backend never held (aria.fm-xzbk).
export type SignInPhase = "idle" | "step-1" | "step-2" | "blocked" | "done";
export type PhoneLinkStatus =
  | "off"
  | "unavailable"
  | "waiting"
  | "scanned"
  | "linked"
  | "unreachable";
export type SignInErrorCode =
  | "denied"
  | "token_exchange"
  | "keyring_unavailable"
  | "listener"
  | "internal";

export interface SignInGrants {
  web_api: boolean;
  session: boolean;
}

export interface SignInAttemptInfo {
  url: string;
  source: "browser";
  started_at_ms: number;
}

export interface PhoneLinkState {
  status: PhoneLinkStatus;
  link_url?: string;
  expires_at_ms?: number;
  reason?: "no-lan" | "bind-failed";
}

export interface SignInAccount {
  display_name: string;
  product: string;
  blocked?: "premium-required" | "not-registered";
}

export interface SignInError {
  code: SignInErrorCode;
  step: 0 | 1 | 2;
  source: "browser" | "phone";
  message: string;
}

// epoch is the backend process's start time; a restarted sidecar begins seq
// at 0 again, so a (epoch, seq) pair — not seq alone — decides which of two
// snapshots is newer (aria.fm-xzbk).
export interface SignInState {
  epoch: number;
  seq: number;
  phase: SignInPhase;
  grants: SignInGrants;
  attempt?: SignInAttemptInfo;
  phone: PhoneLinkState;
  account?: SignInAccount;
  error?: SignInError;
}
