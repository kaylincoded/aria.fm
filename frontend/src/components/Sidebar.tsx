import {
  Library,
  LogIn,
  LogOut,
  Search,
  PanelLeft,
  Settings,
  X,
} from "lucide-react";
import { KeyCaps } from "./KeyCaps";
import { PAGE_DURATION_MS, PAGE_EASE } from "./PageStack";
import { Monogram } from "./Monogram";
import { cachePart } from "../types/ui";
import type { CacheStats, PrimaryRouteKind, SessionLifecycle } from "../types/ui";

interface Props {
  version: string;
  primary: PrimaryRouteKind;
  // True while a detail page sits on top of the primary: its row is the
  // section you're in but not the page you're on, so it gets no selected
  // fill (aria.fm-jkcs).
  deep?: boolean;
  onNavigate: (page: PrimaryRouteKind) => void;
  // The Search row opens the command palette (aria.fm-6ze); the Search page
  // is reached via "See all results". The row still highlights while that
  // page is the active primary.
  onOpenPalette: () => void;
  signedIn: boolean;
  sessionState: SessionLifecycle;
  cacheStats: CacheStats | null;
  busy: boolean;
  onSignIn: () => void;
  onSignOut: () => void;
  onOpenPreferences: () => void;
  // Drawer instance (below xs): always full-width with labels, floating over
  // the page. The docked instance leaves this off.
  full?: boolean;
  // Present only for the drawer instance: renders an explicit close button,
  // since the scrim is an invisible way out (aria.fm-b0a4).
  onClose?: () => void;
  // Whether the docked sidebar is showing as a 56px rail right now. App
  // resolves this from the preference plus the viewport, so the component
  // never reasons about breakpoints (aria.fm-b0a4).
  collapsed?: boolean;
  onToggleCollapsed?: () => void;
}

export function Sidebar({
  version,
  primary,
  deep = false,
  onNavigate,
  onOpenPalette,
  signedIn,
  sessionState,
  cacheStats,
  busy,
  onSignIn,
  onSignOut,
  onOpenPreferences,
  full = false,
  onClose,
  collapsed = false,
  onToggleCollapsed,
}: Props) {
  // Three layouts, one component (aria.fm-b0a4):
  //
  //   drawer   (full)  — floats over the page below xs; always labeled.
  //   expanded         — 224px, labels + hotkey hints.
  //   rail             — 56px, icons only: the viewport under md, or the
  //                      user collapsing it.
  //
  // Everything that belongs only to the labeled layouts goes through the
  // compact helpers below, so a new element can't quietly appear in the rail.
  // The selected fill moves on the page stack's clock, not Tailwind's default
  // 150ms (aria.fm-jkcs); .nav-row (globals.css) reads these.
  const stateVars = {
    "--nav-state-ms": `${PAGE_DURATION_MS}ms`,
    "--nav-state-ease": PAGE_EASE,
  } as React.CSSProperties;

  const compact = !full && collapsed;
  const wide = compact ? "hidden" : "block";
  const wideFlex = compact ? "hidden" : "flex";
  const labelCls = compact ? "hidden" : "inline";
  const capsCls = compact ? "hidden" : "contents";

  return (
    <aside
      className={`${
        full
          ? "flex h-full w-56"
          : `hidden xs:flex ${compact ? "w-14" : "w-56"}`
      } flex-shrink-0 bg-card border-r border-border flex-col`}
    >
      {/* Brand band. h-10 with a bottom border is BackBar's exact geometry,
          so brand, collapse control and Back share one line and one rule.
          The darwin pt bump clears the inset traffic lights (aria.fm-air). */}
      <div
        className={`flex h-10 flex-shrink-0 items-center border-b border-border [[data-aria-shell=darwin]_&]:h-auto [[data-aria-shell=darwin]_&]:pt-10 [[data-aria-shell=darwin]_&]:pb-2 ${
          compact ? "justify-center px-0" : "justify-between px-4"
        }`}
      >
        {/* Wordmark is the ONE place Louis George Café is used (Standby
            identity, aria.fm-ahn); everything else is Creato via
            --font-sans. text-xl fits the 40px band, and LGC's small
            x-height still reads a size larger. */}
        <h1 className={`${wide} font-wordmark text-xl font-normal tracking-tight`}>
          aria<span className="text-primary">.fm</span>
        </h1>

        {/* Rail brand: the mark IS the toggle. At 56px there is room for one
            control, so the monogram becomes the expand glyph on hover/focus. */}
        {onToggleCollapsed && (
          <button
            onClick={onToggleCollapsed}
            aria-label="Expand sidebar"
            title="Expand sidebar"
            aria-pressed
            className={`group flex size-8 items-center justify-center rounded-md hover:bg-secondary transition [[data-aria-shell=darwin]_&]:relative [[data-aria-shell=darwin]_&]:z-[1] [[data-aria-shell=darwin]_&]:[-webkit-app-region:no-drag] ${
              compact ? "flex" : "hidden"
            }`}
          >
            <Monogram
              size={22}
              className="text-foreground group-hover:hidden group-focus-visible:hidden"
            />
            <PanelLeft
              size={16}
              className="hidden text-foreground group-hover:block group-focus-visible:block"
            />
          </button>
        )}

        {/* Collapse, in the labeled layouts. One PanelLeft glyph in both
            states: swapping icons makes one control read as two. */}
        {onToggleCollapsed && (
          <button
            onClick={onToggleCollapsed}
            aria-label="Collapse sidebar"
            title="Collapse sidebar"
            aria-pressed={false}
            className={`${wideFlex} size-7 items-center justify-center rounded-md text-muted-foreground hover:bg-secondary hover:text-foreground transition [[data-aria-shell=darwin]_&]:relative [[data-aria-shell=darwin]_&]:z-[1] [[data-aria-shell=darwin]_&]:[-webkit-app-region:no-drag]`}
          >
            <PanelLeft size={16} />
          </button>
        )}

        {onClose && (
          <button
            onClick={onClose}
            aria-label="Close navigation"
            className="p-1 text-muted-foreground hover:text-foreground transition"
          >
            <X size={16} />
          </button>
        )}
      </div>

      <nav
        className={`flex-1 py-3 flex flex-col gap-0.5 ${
          compact ? "px-1.5" : "px-2"
        }`}
      >
        <NavButton
          icon={<Library size={16} />}
          label="Library"
          labelCls={labelCls}
          capsCls={capsCls}
          stateVars={stateVars}
          active={primary === "library" && !deep}
          ancestor={primary === "library" && deep}
          disabled={!signedIn}
          onClick={() => onNavigate("library")}
          trailing={<KeyCaps shortcut="library" />}
        />
        <NavButton
          icon={<Search size={16} />}
          label="Search"
          labelCls={labelCls}
          capsCls={capsCls}
          stateVars={stateVars}
          active={primary === "search" && !deep}
          ancestor={primary === "search" && deep}
          disabled={!signedIn}
          onClick={onOpenPalette}
          // The caps name the same action the click performs.
          trailing={<KeyCaps shortcut="palette" />}
        />
      </nav>

      <div
        className={`py-3 border-t border-border flex flex-col gap-2 ${
          compact ? "px-2" : "px-4"
        }`}
      >
        {/* Diagnostics: auth, session, cache and the build number. */}
        <div
          className={`${wideFlex} items-center gap-2 text-[10px] uppercase tracking-widest text-muted-foreground/80 font-mono`}
        >
          <span>auth:{signedIn ? "ok" : "—"}</span>
          <span>·</span>
          <span className="truncate">{sessionLabel(sessionState)}</span>
        </div>
        {signedIn && cacheStats?.enabled ? (
          <div
            className={`${wide} text-[10px] uppercase tracking-widest text-muted-foreground/60 font-mono`}
          >
            {/* The AUDIO part against the audio cap. cacheStats.used_bytes is
                the total across audio, images and metadata, and showing a
                total over the audio limit would read as being over budget
                whenever cover art grew (aria.fm-5eld). */}
            cache {formatBytes(cachePart(cacheStats, "audio")?.used_bytes ?? cacheStats.used_bytes)}{" "}
            / {formatBytes(cacheStats.limit_bytes)}
          </div>
        ) : null}
        <div
          className={`${wide} text-[10px] tracking-widest text-muted-foreground/50 font-mono`}
        >
          v{version.replace(/^v/i, "")}
        </div>
        {signedIn ? (
          <div
            className={`flex items-center ${
              compact ? "flex-col gap-2" : "justify-between"
            }`}
          >
            <button
              onClick={onSignOut}
              disabled={busy}
              aria-label="Sign out"
              title="Sign out"
              className={`flex items-center gap-1.5 text-xs text-muted-foreground/80 hover:text-foreground/90 disabled:opacity-40 icon-press ${
                compact ? "p-1" : ""
              }`}
            >
              <span className="press gap-1.5">
                <LogOut size={12} />
                <span className={wide}>sign out</span>
              </span>
            </button>
            <div className="flex items-center gap-2">
              <span className={capsCls}>
                <KeyCaps shortcut="preferences" />
              </span>
              <button
                onClick={onOpenPreferences}
                className="icon-press p-1 text-muted-foreground/70 hover:text-foreground/90"
                aria-label="Preferences"
                title="Preferences (Ctrl+,)"
              >
                <span className="press">
                  <Settings size={13} />
                </span>
              </button>
            </div>
          </div>
        ) : (
          <button
            onClick={onSignIn}
            disabled={busy}
            aria-label="Sign in"
            className={`flex items-center justify-center gap-2 py-2 text-sm bg-primary hover:bg-primary/90 disabled:opacity-40 rounded transition ${
              compact ? "px-1" : "px-3"
            }`}
          >
            <LogIn size={14} />
            <span className={wide}>Sign in</span>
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
  ancestor,
  disabled,
  onClick,
  trailing,
  labelCls,
  capsCls,
  stateVars,
}: {
  icon: React.ReactNode;
  label: string;
  active: boolean;
  // Section-of-record, but not the current page: lit text, no fill. The fill
  // means "this is the page you are looking at" (aria.fm-jkcs).
  ancestor?: boolean;
  disabled?: boolean;
  onClick: () => void;
  trailing?: React.ReactNode;
  // Visibility class for the label: "hidden" in the rail. The label still
  // reaches the a11y tree via aria-label (aria.fm-b0a4).
  labelCls: string;
  // Hotkey caps get their own visibility class (aria.fm-b0a4).
  capsCls: string;
  // Page-stack duration/curve for the state change, as CSS custom properties
  // .nav-row reads (aria.fm-jkcs).
  stateVars: React.CSSProperties;
}) {
  return (
    <button
      onClick={onClick}
      disabled={disabled}
      aria-label={label}
      aria-current={active ? "page" : undefined}
      title={labelCls === "hidden" ? label : undefined}
      style={stateVars}
      className={`nav-row flex items-center py-1.5 rounded text-sm disabled:opacity-30 disabled:cursor-not-allowed ${
        labelCls === "hidden" ? "px-2" : "px-3"
      } ${
        active
          ? "bg-accent text-foreground"
          : ancestor
            ? "text-foreground hover:bg-secondary"
            : "text-muted-foreground hover:bg-secondary hover:text-foreground"
      }`}
    >
      {/* The row's flex layout lives on .press, not on the button, so the
          press scale moves the paint and leaves the hit target alone
          (aria.fm-htor). capsCls is display:contents, so the trailing keycaps
          need to be inside whatever carries the gap. */}
      <span
        className={`press flex w-full items-center gap-2.5 ${
          labelCls === "hidden" ? "justify-center" : ""
        }`}
      >
        {icon}
        <span className={labelCls}>{label}</span>
        {trailing && (
          <span className={capsCls}>
            {trailing}
          </span>
        )}
      </span>
    </button>
  );
}
