// Route is the discriminated union backing the in-app nav stack. Primary
// routes (library, search) are sidebar entry points; detail routes carry
// the Spotify ID they're rendering. Adding a new content surface = add a
// variant here, render it in App.tsx, and call useNav().navigate({...}).
export type Route =
  | { kind: "library" }
  | { kind: "search" }
  | { kind: "stations" }
  | { kind: "inspector" }
  | { kind: "album"; id: string }
  | { kind: "artist"; id: string }
  | { kind: "playlist"; id: string }
  | { kind: "station"; seed: string }
  | { kind: "show"; id: string }
  | { kind: "episode"; id: string };

export type PrimaryRouteKind = "library" | "search" | "stations" | "inspector";

export function isPrimaryRoute(
  r: Route,
): r is Extract<Route, { kind: PrimaryRouteKind }> {
  return (
    r.kind === "library" ||
    r.kind === "search" ||
    r.kind === "stations" ||
    r.kind === "inspector"
  );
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

// Dialogue trace types for the ExecutionInspector.
export interface DialogueEvent {
  type: string;
  song?: { energy: number; genre: string };
  timestamp: string;
}

export interface RuleMatch {
  rule_name: string;
  matched: boolean;
  priority: number;
  reason?: string;
}

export interface HostEvaluation {
  host_id: string;
  priority: number;
  matched_rules: RuleMatch[];
  selected_rule: string;
  line_text?: string;
  tone?: string;
  interrupt: boolean;
}

export interface ConflictResolution {
  winner: string;
  candidates: { host_id: string; priority: number }[];
  tie_break?: string;
}

export interface LineResult {
  text: string;
  tone: string;
  interrupt: boolean;
  priority: number;
  delay_ms?: number;
}

export interface DialogueTrace {
  id: string;
  timestamp: string;
  event: DialogueEvent;
  host_evaluations: HostEvaluation[];
  conflict_resolution?: ConflictResolution;
  line?: LineResult;
  duration_ms: number;
}

export interface TraceSummary {
  id: string;
  timestamp: string;
  event_type: string;
  host_count: number;
  winner?: string;
  line_preview?: string;
  duration_ms: number;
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
