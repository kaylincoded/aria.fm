import { ChevronLeft, Menu, Search } from "lucide-react";
import { useNav } from "../lib/nav";

// Thin header strip above the page content. Its controls are bare glyphs,
// so they wear .icon-press like the sidebar's footer icons (aria.fm-jkcs).
// ESC and Alt+Left mirror the back arrow (App.tsx keybinds).
//
// The strip's height is ALWAYS reserved and only the button is gated on
// canBack; otherwise the page jumps 40px the instant nav state flips, before
// the cross-fade runs.
export function BackBar({
  onOpenNav,
  onSearch,
}: {
  onOpenNav?: () => void;
  onSearch?: () => void;
}) {
  const { canBack, back } = useNav();
  return (
    <div className="flex-shrink-0 h-10 px-3 flex items-center gap-1 border-b border-border/40 bg-background">
      {/* Below xs the sidebar is off-canvas, so this strip carries the only
          way back to it (aria.fm-b0a4). Same darwin drag-region carve-out as
          the back button. */}
      {onOpenNav && (
        <button
          onClick={onOpenNav}
          aria-label="Open navigation"
          title="Navigation"
          className="xs:hidden p-1 -ml-1 text-muted-foreground hover:text-foreground icon-press rounded [[data-aria-shell=darwin]_&]:relative [[data-aria-shell=darwin]_&]:z-[1] [[data-aria-shell=darwin]_&]:[-webkit-app-region:no-drag]"
        >
          <span className="press">
            <Menu size={16} />
          </span>
        </button>
      )}
      {/* Search in the top bar only where the sidebar is off-canvas
          (aria.fm-b0a4): a deliberate second door, because phones expect
          search reachable without opening the drawer. */}
      {onSearch && (
        <button
          onClick={onSearch}
          aria-label="Search"
          title="Search"
          className="xs:hidden order-last ml-auto p-1 text-muted-foreground hover:text-foreground icon-press rounded [[data-aria-shell=darwin]_&]:relative [[data-aria-shell=darwin]_&]:z-[1] [[data-aria-shell=darwin]_&]:[-webkit-app-region:no-drag]"
        >
          <span className="press">
            <Search size={16} />
          </span>
        </button>
      )}
      {canBack && (
        <button
          onClick={back}
          // The macOS shell (electron/preload.js) lays an invisible drag
          // strip over the top 50px. Carve the button out (no-drag) and raise
          // it above the strip, or the strip eats the click (aria.fm-bck).
          className="flex items-center gap-1 px-2 py-1 -ml-1 text-xs text-muted-foreground hover:text-foreground icon-press rounded [[data-aria-shell=darwin]_&]:relative [[data-aria-shell=darwin]_&]:z-[1] [[data-aria-shell=darwin]_&]:[-webkit-app-region:no-drag]"
          aria-label="Back"
          title="Back (Esc)"
        >
          <span className="press gap-1">
            <ChevronLeft size={16} />
            <span>Back</span>
          </span>
        </button>
      )}
    </div>
  );
}
