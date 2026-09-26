import { ChevronLeft, Menu, Search } from "lucide-react";
import { useNav } from "../lib/nav";

// Thin header strip above the page content. Every control in it is a bare
// glyph with no fill, so they all wear .icon-press (globals.css): brighten
// and shrink on press, fast down, settling back slow — the same press the
// sidebar's footer icons answer with (aria.fm-jkcs). The back arrow pops one entry
// off the nav stack; ESC and Alt+Left mirror it (App.tsx keybinds).
//
// NO bottom border (aria.fm-reop). It was border-border/40, and against the
// frosted page header below it that 2px line was the seam — measured off a
// screenshot, srgb(8,8,7) sandwiched between (1,2,1) above and (1,2,1)
// below. Two gradient attempts could not soften it, because a border is
// drawn ON TOP of whatever fade runs underneath it: the strips were not
// meeting badly, they were separated by a line.
//
// The separation it provided is now the page header's own business — the
// header ramps out of this strip's exact colour, so on primary routes the
// two read as one surface, and on detail routes the card below supplies its
// own edge.
//
// The strip's height (h-10) is ALWAYS reserved, even on primary
// pages where there's nothing to go back to — only the button itself is
// gated on canBack. If the strip mounted/unmounted with canBack instead,
// the content region below would gain/lose 40px the instant nav state
// flips, jerking the whole page up a frame before the transition runs
// (most visible popping a detail route back to Library). Keeping the
// geometry constant lets the cross-fade carry the whole change.
export function BackBar({
  onOpenNav,
  onSearch,
}: {
  onOpenNav?: () => void;
  onSearch?: () => void;
}) {
  const { canBack, back } = useNav();
  return (
    <div className="flex-shrink-0 h-10 px-3 flex items-center gap-1 bg-background">
      {/* Below xs the sidebar is off-canvas, so this strip carries the only
          way back to it (aria.fm-b0a4). Same darwin drag-region carve-out as
          the back button — the mac shell lays an invisible drag strip over
          the top 50px and it would otherwise eat the tap. */}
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
      {/* Search in the top bar, at exactly the widths where the sidebar is
          off-canvas (aria.fm-b0a4). Deliberately breaks the "one way to do
          a thing" rule: with the drawer closed, search is two taps behind a
          hamburger, and a reachable search affordance in the top bar is a
          baseline expectation on phones — more so if this ever ships to
          Android or iOS. Above xs the sidebar's own Search row is visible,
          so this would just be a second door to the same room. */}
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
          // The macOS shell (electron/preload.js) lays an invisible
          // -webkit-app-region:drag strip over the top 50px; this button sits
          // inside it. Under [data-aria-shell=darwin], carve the button out of
          // the drag region (no-drag) and raise it above the strip so the hole
          // wins in paint order — otherwise the strip eats the click and the
          // back nav is dead on mac (aria.fm-bck). Linux/windows/browser never
          // get the attribute, so they keep the plain button.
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
