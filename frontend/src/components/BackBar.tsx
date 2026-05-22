import { ChevronLeft } from "lucide-react";
import { useNav } from "../lib/nav";

// Thin header strip that appears only on detail routes. The back arrow
// pops one entry off the nav stack; ESC and Alt+Left mirror it (App.tsx
// keybinds). Renders nothing when canBack is false so primary pages get
// their full content area.
export function BackBar() {
  const { canBack, back } = useNav();
  if (!canBack) return null;
  return (
    <div className="flex-shrink-0 h-10 px-3 flex items-center border-b border-border/40 bg-background/80 backdrop-blur-sm">
      <button
        onClick={back}
        className="flex items-center gap-1 px-2 py-1 -ml-1 text-xs text-muted-foreground hover:text-foreground transition rounded"
        aria-label="Back"
        title="Back (Esc)"
      >
        <ChevronLeft size={16} />
        <span>Back</span>
      </button>
    </div>
  );
}
