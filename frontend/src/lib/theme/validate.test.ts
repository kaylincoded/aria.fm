import { describe, expect, it } from "vitest";
import { derive } from "./derive";
import type { ThemeDocument } from "./schema";
import { THEME_TOKENS, type ThemeToken } from "./tokens";
import { AA_TEXT, validateTheme, validateTokens } from "./validate";

// aria.fm-l0cr. The validator's job is to refuse a palette that cannot be
// read or cannot be stacked, on any of the four provider paths.
//
// Its harder job is to hold the line between two kinds of number that look
// identical in a table and are not. A TARGET is a relationship derive()
// reproduces on every ground — card is 1.0979 from the background whatever
// the background is — and can be asserted tightly. A FLOOR is an
// accessibility minimum on a pair the THEME chose. aria.fm's foreground sits
// 20.12 from its background, but that is near-white on pure black; the ten
// catalog palettes land between 6.66 and 11.34, so a floor of 20.10 would
// reject every one of them. These tests pin that distinction, because getting
// it wrong is the failure that would have shipped.

const doc = (over: Partial<ThemeDocument> = {}): ThemeDocument => ({
  schema: 1,
  slug: "t",
  name: "T",
  mode: "dark",
  tier: "B",
  source: "custom",
  anchors: { background: "#000000", foreground: "#fafafa" },
  ...over,
});

const CATALOG: [string, string, string][] = [
  ["Catppuccin Mocha", "#1e1e2e", "#cdd6f4"],
  ["Tokyo Night", "#1a1b26", "#a9b1d6"],
  ["Nord", "#2e3440", "#d8dee9"],
  ["Gruvbox", "#282828", "#d4be98"],
  ["Everforest", "#2d353b", "#d3c6aa"],
  ["Kanagawa", "#1f1f28", "#dcd7ba"],
  ["Matte Black", "#121212", "#bebebe"],
  ["Osaka Jade", "#111c18", "#c1c497"],
  ["Ristretto", "#2c2525", "#e6d9db"],
  ["Rosé Pine Dawn", "#faf4ed", "#575279"],
];

describe("the catalog", () => {
  it("passes on every palette, dark and light", () => {
    for (const [name, bg, fg] of CATALOG) {
      const r = validateTheme(doc({ anchors: { background: bg, foreground: fg } }));
      expect(r.violations.map((x) => x.message).join("; "), name).toBe("");
      expect(r.ok, name).toBe(true);
    }
  });

  it("passes on aria.fm's own palette", () => {
    expect(validateTheme(doc()).ok).toBe(true);
  });
});

describe("floors are accessibility minima, not aria.fm's own numbers", () => {
  it("does not demand aria.fm's 20.12 foreground contrast of anyone", () => {
    // THE regression. Everforest reads 7.38 and Rosé Pine Dawn 6.66; both are
    // comfortably legible and both would fail a floor set from aria.fm's
    // measurement. The same error put "primary on background 5.61" and the
    // accent chroma clamp into the plan as floors.
    for (const [name, bg, fg] of [
      ["Everforest", "#2d353b", "#d3c6aa"],
      ["Rosé Pine Dawn", "#faf4ed", "#575279"],
    ] as [string, string, string][]) {
      const r = validateTheme(doc({ anchors: { background: bg, foreground: fg } }));
      expect(r.ok, name).toBe(true);
    }
  });

  it("refuses a foreground that genuinely cannot be read", () => {
    const r = validateTheme(
      doc({ anchors: { background: "#1e1e2e", foreground: "#2a2a3a" } }),
    );
    expect(r.ok).toBe(false);
    const c = r.violations.find((x) => x.kind === "contrast");
    expect(c!.message).toMatch(/body text on the page/);
    expect(c!.message).toMatch(new RegExp(`${AA_TEXT}:1`));
    expect(c!.field).toBe("tokens.foreground");
  });

  it("checks text on cards separately from text on the page", () => {
    // A foreground can clear the page and fail the card it sits on, because
    // the card is 1.10 closer to it.
    const pairs = validateTokens({
      ...derive(doc()).tokens,
      foreground: "#3a3a3a",
    } as Record<ThemeToken, string>).violations;
    expect(pairs.some((v) => v.message.includes("on a card"))).toBe(true);
  });
});

describe("structural targets are held tightly", () => {
  it("refuses a ramp that has drifted off aria.fm's relationships", () => {
    const tokens = { ...derive(doc()).tokens, card: "#3a3a3a" };
    const r = validateTokens(tokens as Record<ThemeToken, string>);
    const s = r.violations.find((x) => x.kind === "structure");
    expect(s!.message).toMatch(/aria\.fm's ramp puts it at 1\.098/);
  });

  it("tolerates what 8-bit sRGB cannot represent exactly", () => {
    // Nord's border lands at 1.3406 against a target of 1.3478 because no hex
    // is closer. A tighter epsilon would fail a correct implementation.
    const r = validateTheme(doc({ anchors: { background: "#2e3440", foreground: "#d8dee9" } }));
    expect(r.ok).toBe(true);
  });

  it("refuses a ramp that stops rising", () => {
    const tokens = { ...derive(doc()).tokens, accent: "#101010" };
    const r = validateTokens(tokens as Record<ThemeToken, string>);
    expect(r.violations.some((v) => v.message.includes("stops rising"))).toBe(true);
  });
});

describe("the brand and completeness", () => {
  it("refuses a brand token in a derived palette", () => {
    const tokens = { ...derive(doc()).tokens, primary: "#89b4fa" };
    const r = validateTokens(tokens as Record<ThemeToken, string>);
    expect(r.violations.find((v) => v.kind === "brand")!.field).toBe("tokens.primary");
  });

  it("names a token that was never produced", () => {
    const tokens = { ...derive(doc()).tokens } as Record<string, string>;
    delete tokens.border;
    const r = validateTokens(tokens as Record<ThemeToken, string>);
    expect(r.violations.find((v) => v.kind === "missing")!.message).toMatch(/border/);
  });

  it("refuses a value that is not a colour without trying to read it", () => {
    const tokens = { ...derive(doc()).tokens, card: "rebeccapurple" };
    const r = validateTokens(tokens as Record<ThemeToken, string>);
    expect(r.violations).toHaveLength(1);
    expect(r.violations[0].kind).toBe("unparseable");
  });

  it("covers every token in the vocabulary", () => {
    const tokens = derive(doc()).tokens;
    expect(Object.keys(tokens).sort()).toEqual([...THEME_TOKENS].sort());
  });
});

describe("derive's own warnings", () => {
  it("become violations rather than being dropped", () => {
    // Silent failure is a defect in its own right: a target the engine missed
    // reaches the user as "one colour looks a bit off" with nothing to point at.
    const r = validateTheme(doc({ anchors: { background: "#7f7f7f", foreground: "#ffffff" } }));
    expect(r.ok).toBe(false);
    expect(r.violations.some((v) => v.kind === "unreachable")).toBe(true);
  });
});
