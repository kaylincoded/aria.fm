// Every keyboard shortcut the UI advertises, defined once (aria.fm-0f8p).
// The global handler matches against these and every KeyCaps hint renders
// from them, so a hint can't name a chord the handler doesn't answer.
//
// "mod" is Ctrl or ⌘: the handler accepts either on every platform, and
// KeyCaps shows the one native to the host.

export const SHORTCUTS = {
  palette: { mod: true, key: "K" },
  library: { mod: true, key: "L" },
  queue: { mod: true, key: "." },
  likeCurrent: { mod: true, key: "S" },
  preferences: { mod: true, key: "," },
  // Unchorded: with a modifier held, "/" means something else.
  filter: { mod: false, key: "/" },
} as const;

export type ShortcutId = keyof typeof SHORTCUTS;

type Press = Pick<KeyboardEvent, "key" | "metaKey" | "ctrlKey" | "altKey">;

// The caps a hint shows, in KeyCaps' grammar ("mod" renders as ⌘ or Ctrl).
export function shortcutKeys(id: ShortcutId): string[] {
  const s = SHORTCUTS[id];
  return s.mod ? ["mod", s.key] : [s.key];
}

export function matchesShortcut(e: Press, id: ShortcutId): boolean {
  const s = SHORTCUTS[id];
  if (e.key.toUpperCase() !== s.key) return false;
  return s.mod ? e.metaKey || e.ctrlKey : !(e.metaKey || e.ctrlKey || e.altKey);
}
