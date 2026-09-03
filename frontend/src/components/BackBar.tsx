import { ChevronLeft, Menu } from "lucide-react";
import { useNav } from "../lib/nav";

// Thin header strip above the page content. The back arrow pops one entry
// off the nav stack; ESC and Alt+Left mirror it (App.tsx keybinds).
//
// The strip's height (h-10 + border) is ALWAYS reserved, even on primary
// pages where there's nothing to go back to — only the button itself is
// gated on canBack. If the strip mounted/unmounted with canBack instead,
// the content region below would gain/lose 40px the instant nav state
// flips, jerking the whole page up a frame before the transition runs
// (most visible popping a detail route back to Library). Keeping the
// geometry constant lets the cross-fade carry the whole change.
export function BackBar({ onOpenNav }: { onOpenNav?: () => void }) {
  const { canBack, back } = useNav();
  return (
    <div className="flex-shrink-0 h-10 px-3 flex items-center gap-1 border-b border-border/40 bg-background">
      {/* Below xs the sidebar is off-canvas, so this strip carries the only
          way back to it (aria.fm-b0a4). Same darwin drag-region carve-out as
          the back button — the mac shell lays an invisible drag strip over
          the top 50px and it would otherwise eat the tap. */}
      {onOpenNav && (
        <button
          onClick={onOpenNav}
          aria-label="Open navigation"
          title="Navigation"
          className="xs:hidden p-1 -ml-1 text-muted-foreground hover:text-foreground transition rounded [[data-aria-shell=darwin]_&]:relative [[data-aria-shell=darwin]_&]:z-[1] [[data-aria-shell=darwin]_&]:[-webkit-app-region:no-drag]"
        >
          <Menu size={16} />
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
          className="flex items-center gap-1 px-2 py-1 -ml-1 text-xs text-muted-foreground hover:text-foreground transition rounded [[data-aria-shell=darwin]_&]:relative [[data-aria-shell=darwin]_&]:z-[1] [[data-aria-shell=darwin]_&]:[-webkit-app-region:no-drag]"
          aria-label="Back"
          title="Back (Esc)"
        >
          <ChevronLeft size={16} />
          <span>Back</span>
        </button>
      )}
    </div>
  );
}
