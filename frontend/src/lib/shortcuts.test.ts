import { describe, expect, it } from "vitest";
import { matchesShortcut, SHORTCUTS, shortcutKeys, type ShortcutId } from "./shortcuts";

type Press = Parameters<typeof matchesShortcut>[0];

function press(key: string, mods: Partial<Omit<Press, "key">> = {}): Press {
  return { key, metaKey: false, ctrlKey: false, altKey: false, ...mods };
}

describe("matchesShortcut", () => {
  it("matches a mod chord on Ctrl or ⌘, in either letter case", () => {
    expect(matchesShortcut(press("k", { ctrlKey: true }), "palette")).toBe(true);
    expect(matchesShortcut(press("K", { metaKey: true }), "palette")).toBe(true);
    expect(matchesShortcut(press(".", { ctrlKey: true }), "queue")).toBe(true);
  });

  it("does not fire a mod chord on its bare key", () => {
    expect(matchesShortcut(press("l"), "library")).toBe(false);
  });

  // The library filter's "/" is unchorded: with any modifier held it is
  // some other command, not a request to filter.
  it("matches the bare filter key only with no modifier held", () => {
    expect(matchesShortcut(press("/"), "filter")).toBe(true);
    expect(matchesShortcut(press("/", { ctrlKey: true }), "filter")).toBe(false);
    expect(matchesShortcut(press("/", { metaKey: true }), "filter")).toBe(false);
    expect(matchesShortcut(press("/", { altKey: true }), "filter")).toBe(false);
  });
});

describe("shortcutKeys", () => {
  // The point of the table: a hint shows exactly the keys that fire it.
  // Pressing what the caps display must trigger that same shortcut, on
  // either modifier.
  it.each(Object.keys(SHORTCUTS) as ShortcutId[])(
    "%s: pressing the keys its hint shows fires it",
    (id) => {
      const keys = shortcutKeys(id);
      const key = keys[keys.length - 1];
      const chorded = keys[0] === "mod";
      for (const mod of chorded ? (["ctrlKey", "metaKey"] as const) : [null]) {
        const e = press(key.toLowerCase(), mod ? { [mod]: true } : {});
        expect(matchesShortcut(e, id)).toBe(true);
      }
    },
  );
});
