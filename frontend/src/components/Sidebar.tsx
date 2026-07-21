import { Activity, Library, ListMusic, LogIn, LogOut, Radio, Search, Settings } from "lucide-react";
import { KeyCaps } from "./KeyCaps";
import type { CacheStats, PrimaryRouteKind, SessionLifecycle } from "../types/ui";

interface Props {
  version: string;
  primary: PrimaryRouteKind;
  onNavigate: (page: PrimaryRouteKind) => void;
  // The Search row opens the command palette (revised 2026-07-11 after
  // dogfooding aria.fm-6ze): searching STARTS in the palette; the Search
  // page is its deep room, reached via "See all results". The row still
  // highlights while that page is the active primary.
  onOpenPalette: () => void;
  onToggleQueue: () => void;
  queueOpen: boolean;
  signedIn: boolean;
  sessionState: SessionLifecycle;
  cacheStats: CacheStats | null;
  busy: boolean;
  onSignIn: () => void;
  onSignOut: () => void;
  onOpenPreferences: () => void;
}

export function Sidebar({
  version,
  primary,
  onNavigate,
  onOpenPalette,
  onToggleQueue,
  queueOpen,
  signedIn,
  sessionState,
  cacheStats,
  busy,
  onSignIn,
  onSignOut,
  onOpenPreferences,
}: Props) {
  return (
    <aside className="w-56 flex-shrink-0 bg-card border-r border-border flex flex-col">
      {/* pt bump under [data-aria-shell=darwin]: the macOS shell's inset
          traffic lights sit directly above — give the wordmark headroom
          (aria.fm-air). The attribute is stamped by electron/preload.js on
          darwin only, so linux/windows/browser keep py-4. */}
      <div className="px-4 py-4 border-b border-border [[data-aria-shell=darwin]_&]:pt-10">
        {/* Wordmark is the ONE place Louis George Café is used (Standby
            identity, aria.fm-ahn); everything else is Creato via
            --font-sans. Deliberately no ornament here — no ambient motion. */}
        {/* text-2xl, not xl: LGC has a small x-height and reads a size
            smaller than it is — 24px optically matches the old 20px SF. */}
        <h1 className="font-wordmark text-2xl font-normal tracking-tight">
          aria<span className="text-primary">.fm</span>
        </h1>
        <p className="text-[10px] tracking-widest text-muted-foreground/60 mt-0.5">
          v{version.replace(/^v/i, "")}
        </p>
      </div>

      <nav className="flex-1 px-2 py-3 flex flex-col gap-0.5">
        <NavButton
          icon={<Library size={16} />}
          label="Library"
          active={primary === "library"}
          disabled={!signedIn}
          onClick={() => onNavigate("library")}
          trailing={<KeyCaps keys={["mod", "L"]} />}
        />
        <NavButton
          icon={<Search size={16} />}
          label="Search"
          active={primary === "search"}
          disabled={!signedIn}
          onClick={onOpenPalette}
          // The caps name the same action the click performs — the row IS
          // the palette now, so the hint reads as a shortcut, not a tip.
          trailing={<KeyCaps keys={["mod", "K"]} />}
        />
        <NavButton
          icon={<Radio size={16} />}
          label="Stations"
          active={primary === "stations"}
          disabled={!signedIn}
          onClick={() => onNavigate("stations")}
        />
        <NavButton
          icon={<ListMusic size={16} />}
          label="Queue"
          active={queueOpen}
          disabled={!signedIn}
          onClick={onToggleQueue}
          trailing={<KeyCaps keys={["mod", "."]} />}
        />
        <div className="my-1 border-t border-border/30" />
        <NavButton
          icon={<Activity size={16} />}
          label="Inspector"
          active={primary === "inspector"}
          onClick={() => onNavigate("inspector")}
        />
      </nav>

      <div className="px-4 py-3 border-t border-border flex flex-col gap-2">
        <div className="flex items-center gap-2 text-[10px] uppercase tracking-widest text-muted-foreground/80 font-mono">
          <span>auth:{signedIn ? "ok" : "—"}</span>
          <span>·</span>
          <span className="truncate">{sessionLabel(sessionState)}</span>
        </div>
        {signedIn && cacheStats?.enabled ? (
          <div className="text-[10px] uppercase tracking-widest text-muted-foreground/60 font-mono">
            cache {formatBytes(cacheStats.used_bytes)} / {formatBytes(cacheStats.limit_bytes)}
          </div>
        ) : null}
        {signedIn ? (
          <div className="flex items-center justify-between">
            <button
              onClick={onSignOut}
              disabled={busy}
              className="flex items-center gap-1.5 text-xs text-muted-foreground/80 hover:text-foreground/90 disabled:opacity-40 transition"
            >
              <LogOut size={12} />
              sign out
            </button>
            <div className="flex items-center gap-2">
              <KeyCaps keys={["mod", ","]} />
              <button
                onClick={onOpenPreferences}
                className="p-1 text-muted-foreground/70 hover:text-foreground/90 transition"
                aria-label="Preferences"
                title="Preferences (Ctrl+,)"
              >
                <Settings size={13} />
              </button>
            </div>
          </div>
        ) : (
          <button
            onClick={onSignIn}
            disabled={busy}
            className="flex items-center justify-center gap-2 px-3 py-2 text-sm bg-primary hover:bg-primary/90 disabled:opacity-40 rounded transition"
          >
            <LogIn size={14} />
            Sign in
          </button>
        )}
      </div>
    </aside>
  );
}

// formatBytes renders a byte count as binary-prefix human-readable (KiB/MiB/GiB).
// One decimal at MiB+; integer at KiB to keep the cache readout compact.
function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} KiB`;
  if (n < 1024 * 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(1)} MiB`;
  return `${(n / (1024 * 1024 * 1024)).toFixed(1)} GiB`;
}

function sessionLabel(state: SessionLifecycle): string {
  switch (state) {
    case "idle":
      return "off";
    case "connecting":
      return "connecting";
    case "connected":
      return "ready";
    case "reconnecting":
      return "reconnecting";
    case "disconnected":
      return "disconnected";
    case "premium-required":
      return "premium req'd";
    case "not-registered":
      return "not registered";
  }
}

function NavButton({
  icon,
  label,
  active,
  disabled,
  onClick,
  trailing,
}: {
  icon: React.ReactNode;
  label: string;
  active: boolean;
  disabled?: boolean;
  onClick: () => void;
  trailing?: React.ReactNode;
}) {
  return (
    <button
      onClick={onClick}
      disabled={disabled}
      className={`flex items-center gap-2.5 px-3 py-1.5 rounded text-sm transition disabled:opacity-30 disabled:cursor-not-allowed ${
        active
          ? "bg-secondary text-foreground"
          : "text-muted-foreground hover:bg-secondary/60 hover:text-foreground"
      }`}
    >
      {icon}
      <span>{label}</span>
      {trailing}
    </button>
  );
}
