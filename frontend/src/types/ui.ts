export type Page = "library" | "search";

// SessionLifecycle is the high-level state of Aria's controller-mode
// librespot session. Drives the connection banner + sidebar pill.
//
//   idle           signed out / pre-session
//   connecting     StartWithToken running, awaiting SESSION_CONNECTED
//   connected      Aria is the active Spotify device
//   reconnecting   session dropped; backoff retry in flight
//   disconnected   backoff exhausted; user must trigger manual retry
export type SessionLifecycle =
  | "idle"
  | "connecting"
  | "connected"
  | "reconnecting"
  | "disconnected";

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

// Settings mirrors internal/settings.Settings. New sections (general,
// playback, account, ...) will land here as M6 fills the tabs in.
export interface Settings {
  cache: CacheSettings;
}
