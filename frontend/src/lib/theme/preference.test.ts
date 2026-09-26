import { describe, expect, it } from "vitest";
import { CATALOG } from "./catalog";
import { contrast, parseHex } from "./color";
import { AA_TEXT } from "./validate";
import { NATIVE_THEME, resolveTheme, themeChoices } from "./preference";
import type { ThemeDocument } from "./schema";

// aria.fm-dxxs. Resolving the stored preference.
//
// The failure these exist to prevent is a silent fallback: a user picks a
// theme, gets aria.fm's, and has nothing to read. It happens for real — a
// settings file written by a newer build, a custom theme deleted from under
// the preference, omarchy selected on a machine that no longer has it. Every
// fallback here carries a reason.

const custom = (slug: string, name: string, bg = "#101014"): ThemeDocument => ({
  schema: 1,
  slug,
  name,
  mode: "dark",
  tier: "B",
  source: "custom",
  anchors: { background: bg, foreground: "#e8e8ef" },
});

describe("resolveTheme", () => {
  it("treats the native palette as an absence of overrides", () => {
    // Not aria.fm's palette run through the engine — globals.css owns it.
    for (const ref of ["aria", undefined, ""]) {
      const r = resolveTheme(ref);
      expect(r.application.kind).toBe("native");
      expect(r.resolved).toBe(NATIVE_THEME);
      expect(r.fallbackReason).toBeUndefined();
    }
  });

  it("resolves every built-in", () => {
    for (const e of CATALOG) {
      const r = resolveTheme(`builtin:${e.doc.slug}`);
      expect(r.fallbackReason, e.doc.name).toBeUndefined();
      expect(r.application.kind).toBe("tokens");
      if (r.application.kind !== "tokens") continue;
      expect(r.application.tokens.background).toBe(e.doc.anchors!.background);
      expect(r.application.mode).toBe("dark");
    }
  });

  it("resolves a custom theme from the map it is given", () => {
    const ctx = { custom: new Map([["mine", custom("mine", "Mine", "#0a0a12")]]) };
    const r = resolveTheme("custom:mine", ctx);
    expect(r.fallbackReason).toBeUndefined();
    if (r.application.kind !== "tokens") throw new Error("expected tokens");
    expect(r.application.tokens.background).toBe("#0a0a12");
  });
});

describe("every fallback says why", () => {
  it("when a built-in slug is unknown to this build", () => {
    // A settings file written by a newer build. Go deliberately accepts the
    // shape without knowing the slug, so this is the layer that notices.
    const r = resolveTheme("builtin:some-future-theme");
    expect(r.application.kind).toBe("native");
    expect(r.fallbackReason).toMatch(/no built-in theme called "some-future-theme"/);
  });

  it("when a custom theme has been deleted", () => {
    const r = resolveTheme("custom:gone", { custom: new Map() });
    expect(r.fallbackReason).toMatch(/no longer on disk/);
  });

  it("when omarchy is selected but not present", () => {
    const r = resolveTheme("omarchy");
    expect(r.fallbackReason).toMatch(/no desktop theme was found/);
  });

  it("when the reference is nonsense", () => {
    const r = resolveTheme("wallpaper:blue");
    expect(r.fallbackReason).toMatch(/not a theme aria\.fm understands/);
  });

  it("when the palette resolves but cannot be rendered", () => {
    // Mid-grey cannot put muted text 7.37:1 from itself. Showing it anyway
    // would be a palette with a hole in it and no explanation.
    const ctx = { custom: new Map([["grey", custom("grey", "Grey", "#7f7f7f")]]) };
    const r = resolveTheme("custom:grey", ctx);
    expect(r.application.kind).toBe("native");
    expect(r.fallbackReason).toMatch(/could not be rendered/);
  });
});

describe("themeChoices", () => {
  it("puts aria.fm first and offers every built-in", () => {
    const rows = themeChoices();
    expect(rows[0].ref).toBe("aria");
    expect(rows).toHaveLength(1 + CATALOG.length);
  });

  it("does not offer omarchy unless a desktop theme was detected", () => {
    // Opting out is free because it is opting IN.
    expect(themeChoices().some((r) => r.ref === "omarchy")).toBe(false);
    const omarchy = custom("kanso", "Kanso", "#090e13");
    const rows = themeChoices({ omarchy });
    const row = rows.find((r) => r.ref === "omarchy");
    expect(row!.name).toBe("Omarchy: Kanso");
  });

  it("lists custom themes after the built-ins", () => {
    const rows = themeChoices({ custom: new Map([["mine", custom("mine", "Mine")]]) });
    expect(rows[rows.length - 1].ref).toBe("custom:mine");
  });

  it("gives every tile enough contrast to actually show a palette", () => {
    // THE regression (aria.fm-gqjo). The old swatch was five cells of the
    // surface ramp, which sits between 1.098 and 1.348 of the ground BY
    // DESIGN — so every theme rendered as the same row of near-identical
    // darks and Catppuccin, Nord and Dracula were indistinguishable.
    //
    // A tile has to carry the ground AND the text on it. Asserting that pair
    // is legible is what stops the preview collapsing back into a legend of
    // the one part of a palette engineered not to vary.
    for (const row of themeChoices({ custom: new Map([["mine", custom("mine", "Mine")]]) })) {
      const p = row.preview;
      for (const [k, v] of Object.entries(p)) {
        expect(v, `${row.name}.${k}`).toMatch(/^#[0-9a-fA-F]{6}$/);
      }
      expect(p.primary, row.name).toBe("#eb4763");
      expect(
        contrast(parseHex(p.foreground), parseHex(p.background)),
        `${row.name}: the tile's text on its ground`,
      ).toBeGreaterThanOrEqual(AA_TEXT);
    }
  });

  it("gives the themes visibly different grounds", () => {
    // Two themes that preview identically are two themes nobody can choose
    // between.
    const grounds = themeChoices().map((r) => r.preview.background);
    expect(new Set(grounds).size).toBe(grounds.length);
  });

  it("every offered row resolves without falling back", () => {
    // A picker that lists something it cannot apply is worse than one that
    // does not list it.
    const ctx = { custom: new Map([["mine", custom("mine", "Mine")]]) };
    for (const row of themeChoices(ctx)) {
      expect(resolveTheme(row.ref, ctx).fallbackReason, row.name).toBeUndefined();
    }
  });
});
