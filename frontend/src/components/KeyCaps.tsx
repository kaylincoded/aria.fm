import { useSyncExternalStore } from "react";
import { getHintMode, hintsVisible, subscribeHints } from "../lib/hintPrefs";
import { isDarwinShell } from "../lib/platform";
import { SHORTCUTS, shortcutKeys, type ShortcutId } from "../lib/shortcuts";

// Hotkey caps in the Linear/Notion grammar: each key its own cap, a quiet
// "+" between. Pass "mod" for the host modifier — ⌘ on darwin, Ctrl
// elsewhere (resolved via the shell's platform stamp). Visibility follows
// the hotkey-hints preference (always / while modifier held / never).
//
// The keys come from the shared shortcut table, so a hint always names the
// chord the handler answers (aria.fm-0f8p). An unchorded shortcut (the
// library filter's "/") can't be taught by hold mode, which gates on
// Ctrl/⌘ being down, so it stays visible there and bows out only under
// "never".
export function KeyCaps({ shortcut }: { shortcut: ShortcutId }) {
  const keys = shortcutKeys(shortcut);
  const chordless = !SHORTCUTS[shortcut].mod;
  const visible = useSyncExternalStore(subscribeHints, () =>
    chordless ? getHintMode() !== "never" : hintsVisible(),
  );
  if (!visible) return null;
  // bg is translucent foreground, not a fixed gray: a solid bg-muted (9%)
  // reads raised on card rows (6%) but SUNKEN on a selected row's accent
  // (12%), which made caps look shorter when highlighted. Compositing a
  // constant lift over whatever the row color is keeps the key readable
  // everywhere.
  // min-w keeps single-character keys (L, K, ., /) rectangular — without
  // it px-1 collapses them to near-squares that read as circles once the
  // corners round.
  const cap =
    "rounded border border-border bg-foreground/5 px-1 min-w-[1.125rem] text-center text-[10px] font-mono text-muted-foreground/70";
  return (
    <span className="ml-auto flex items-center gap-1" aria-hidden>
      {keys.map((k, i) => (
        <span key={i} className="flex items-center gap-1">
          {i > 0 && (
            <span className="text-[10px] text-muted-foreground/50">+</span>
          )}
          <kbd className={cap}>
            {k === "mod" ? (isDarwinShell() ? "⌘" : "Ctrl") : k}
          </kbd>
        </span>
      ))}
    </span>
  );
}
