import { ChevronLeft } from "lucide-react";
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
export function BackBar() {
  const { canBack, back } = useNav();
  return (
    <div className="flex-shrink-0 h-10 px-3 flex items-center border-b border-border/40 bg-background">
      {canBack && (
        <button
          onClick={back}
          className="flex items-center gap-1 px-2 py-1 -ml-1 text-xs text-muted-foreground hover:text-foreground transition rounded"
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
