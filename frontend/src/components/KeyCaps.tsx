import { useSyncExternalStore } from "react";
import { getHintMode, hintsVisible, subscribeHints } from "../lib/hintPrefs";
import { isDarwinShell } from "../lib/platform";
import { SHORTCUTS, shortcutKeys, type ShortcutId } from "../lib/shortcuts";

// Hotkey caps in the Linear/Notion grammar: each key its own cap, a quiet
// "+" between; "mod" renders as ⌘ on darwin, Ctrl elsewhere. Visibility
// follows the hotkey-hints preference (always / while modifier held / never).
//
// Keys come from the shared shortcut table, so a hint always names the chord
// the handler answers (aria.fm-0f8p). Hold mode can't teach an unchorded key
// (the library filter's "/"), so those stay visible there and hide only
// under "never".
export function KeyCaps({ shortcut }: { shortcut: ShortcutId }) {
  const keys = shortcutKeys(shortcut);
  const chordless = !SHORTCUTS[shortcut].mod;
  const visible = useSyncExternalStore(subscribeHints, () =>
    chordless ? getHintMode() !== "never" : hintsVisible(),
  );
  if (!visible) return null;
  // bg is translucent foreground, not a fixed gray: a solid gray reads
  // sunken on a selected row's lighter accent. min-w keeps single-character
  // keys rectangular instead of near-circles.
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
