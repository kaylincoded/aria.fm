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
  // True while a detail page (album/artist/playlist) sits on top of the
  // primary. The primary's row is still the section you're in, but it is no
  // longer the page you're on — and clicking it DOES go somewhere (back to
  // the bare primary), so the full selected fill was a lie (aria.fm-jkcs).
  deep?: boolean;
  onNavigate: (page: PrimaryRouteKind) => void;
  // The Search row opens the command palette (revised 2026-07-11 after
  // dogfooding aria.fm-6ze): searching STARTS in the palette; the Search
  // page is its deep room, reached via "See all results". The row still
  // highlights while that page is the active primary.
  onOpenPalette: () => void;
  signedIn: boolean;
  sessionState: SessionLifecycle;
  cacheStats: CacheStats | null;
  busy: boolean;
  onSignIn: () => void;
  onSignOut: () => void;
  onOpenPreferences: () => void;
  // Drawer instance (below xs): always full-width with labels, no matter how
  // narrow the viewport is — it floats over the page instead of stealing
  // width from it. The docked instance leaves this off and adapts by CSS:
  // 224px at md+, a 56px icon rail down to xs, hidden below that.
  full?: boolean;
  // Present only for the drawer instance: renders an explicit close button.
  // Tapping the scrim also closes it, but a scrim is an invisible
  // affordance — the way out should be visible (aria.fm-b0a4).
  onClose?: () => void;
  // Whether the docked sidebar is showing as a 56px rail right now. App
  // resolves this from the three-state preference plus the viewport, so the
  // component never has to reason about breakpoints — which is what let the
  // collapse control be dead below md (aria.fm-b0a4).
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
  //   drawer   (full)  — floats over the page below xs; always labelled.
  //   expanded         — 224px, labels + hotkey hints.
  //   rail             — 56px, icons only. Entered two ways: the viewport
  //                      dropping under md, or the user collapsing it.
  //
  // Everything that belongs only to the labelled layouts goes through one of
  // the helpers below, so a new element can't quietly appear in a 56px
  // column the way the hotkey caps did.
  // compact is the rail presentation. One boolean now instead of a
  // breakpoint pair per element: the viewport question is answered upstream,
  // so these say what they mean and can't disagree with each other the way
  // the hotkey caps did (they resolved to md:contents and appeared inside a
  // 56px column).
  // The selected fill changes because a page changed, so it moves on the
  // page's clock, not Tailwind's default 150ms (aria.fm-jkcs). The row's
  // motion lives in .nav-row (globals.css); this hands it the page stack's
  // duration and curve so the two can't drift apart. Reduced motion is
  // handled there, in a media query, alongside the press animation.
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
          so the brand, the collapse control and Back all sit on one line and
          share one rule across the whole window. Everything the header used
          to stack below the wordmark (the version string) moved to the
          footer's diagnostics, which is where a build number belongs anyway.

          pt bump under [data-aria-shell=darwin]: the macOS shell's inset
          traffic lights sit directly above (aria.fm-air). Mac loses the
          BackBar alignment here, which is the traffic lights' fault, not
          ours. */}
      <div
        className={`flex h-10 flex-shrink-0 items-center border-b border-border [[data-aria-shell=darwin]_&]:h-auto [[data-aria-shell=darwin]_&]:pt-10 [[data-aria-shell=darwin]_&]:pb-2 ${
          compact ? "justify-center px-0" : "justify-between px-4"
        }`}
      >
        {/* Wordmark is the ONE place Louis George Café is used (Standby
            identity, aria.fm-ahn); everything else is Creato via
            --font-sans. text-xl, not 2xl: it has to live inside a 40px band
            now, and LGC's small x-height still reads a size larger. */}
        <h1 className={`${wide} font-wordmark text-xl font-normal tracking-tight`}>
          aria<span className="text-primary">.fm</span>
        </h1>

        {/* Rail brand: the mark IS the toggle. At 56px there is room for one
            control, and stacking a logo above a button was the arrangement
            that read as unfinished — so the monogram becomes the expand
            glyph on hover/focus. Live at every width the rail appears at,
            down to the drawer breakpoint. */}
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

        {/* Collapse, in the labelled layouts. shadcn/ui's SidebarTrigger
            shape: ghost icon button, size-7, one PanelLeft glyph in both
            states — swapping open/close icons makes one control read as
            two. */}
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
          // The caps name the same action the click performs — the row IS
          // the palette now, so the hint reads as a shortcut, not a tip.
          trailing={<KeyCaps shortcut="palette" />}
        />
      </nav>

      <div
        className={`py-3 border-t border-border flex flex-col gap-2 ${
          compact ? "px-2" : "px-4"
        }`}
      >
        {/* Diagnostics: auth, session, cache and now the build number. One
            monospace block at the bottom, none of it load-bearing enough to
            hold the top of the sidebar. */}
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
  // is reserved for "this is the page you are looking at", so a row you can
  // still click never wears the state that says otherwise (aria.fm-jkcs).
  ancestor?: boolean;
  disabled?: boolean;
  onClick: () => void;
  trailing?: React.ReactNode;
  // Visibility classes for the label: "" when it always shows, a
  // hidden/md:inline pair when the viewport decides, plain "hidden" when the
  // user has collapsed the sidebar. The label still reaches the a11y tree
  // via aria-label, so a rail button is never an anonymous glyph
  // (aria.fm-b0a4).
  labelCls: string;
  // Hotkey caps get their own visibility, not the label's: the rail hides
  // them outright rather than at a breakpoint (aria.fm-b0a4).
  capsCls: string;
  // Page-stack duration/curve for the state change, as CSS custom properties
  // .nav-row reads (aria.fm-jkcs). The fill leaving the row is then part of
  // the page's motion instead of a second one competing with it.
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
