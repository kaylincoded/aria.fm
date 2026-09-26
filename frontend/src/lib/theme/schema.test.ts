import { describe, expect, it } from "vitest";
import { SCHEMA_VERSION, inferMode, luminance, parseTheme } from "./schema";
import { THEME_TOKENS } from "./tokens";

// aria.fm-mr9y. The theme document is what lands on disk in
// <config>/aria.fm/themes/<slug>.json and what crosses the wire on import, so
// the parser is the only thing standing between a hand-edited file and a
// palette the app cannot render.
//
// Two failures it exists to prevent. A document that is half-accepted — some
// fields taken, others silently dropped — leaves the user staring at a theme
// that is almost right with nothing to correct. And "invalid theme" next to
// twenty inputs is not a message: every error names its field so the editor
// can render it against the control that caused it.

const tierA = (over: Record<string, unknown> = {}) => ({
  schema: SCHEMA_VERSION,
  slug: "midnight-oil",
  name: "Midnight Oil",
  mode: "dark",
  tier: "A",
  source: "builtin",
  tokens: Object.fromEntries(THEME_TOKENS.map((t) => [t, "#1e1e2e"])),
  ...over,
});

const tierB = (over: Record<string, unknown> = {}) => ({
  schema: SCHEMA_VERSION,
  slug: "my-theme",
  name: "My Theme",
  mode: "dark",
  tier: "B",
  source: "custom",
  anchors: { background: "#101014", foreground: "#e8e8ef" },
  ...over,
});

function errorsOf(input: unknown): Record<string, string> {
  const r = parseTheme(input);
  if (r.ok) throw new Error("expected the document to be rejected, but it parsed");
  return Object.fromEntries(r.errors.map((e) => [e.field, e.message]));
}

describe("parseTheme", () => {
  it("accepts a complete tier A document", () => {
    const r = parseTheme(tierA());
    expect(r.ok).toBe(true);
    if (!r.ok) return;
    expect(r.doc.slug).toBe("midnight-oil");
    expect(Object.keys(r.doc.tokens!)).toHaveLength(THEME_TOKENS.length);
    expect(r.doc.anchors).toBeUndefined();
  });

  it("accepts a tier B document and leaves the ramp to derive()", () => {
    const r = parseTheme(tierB());
    expect(r.ok).toBe(true);
    if (!r.ok) return;
    expect(r.doc.anchors).toEqual({ background: "#101014", foreground: "#e8e8ef" });
    expect(r.doc.tokens).toBeUndefined();
  });

  it("refuses a document that sets a brand token, and says why", () => {
    // docs/theming.md: the rose is aria.fm's identity, not a theme's to set.
    // Rejected rather than ignored — an author who wrote it meant it, and
    // dropping it silently leaves them guessing why the pill stayed pink.
    const e = errorsOf(tierA({ tokens: { ...tierA().tokens, primary: "#89b4fa" } }));
    expect(e["tokens.primary"]).toMatch(/brand/i);
    expect(e["tokens.primary"]).toMatch(/use the theme's accent/i);
  });

  it("catches a brand token written at the root too", () => {
    const e = errorsOf(tierB({ ring: "#89b4fa" }));
    expect(e.ring).toMatch(/brand/i);
  });

  it("keeps the palette's own accent without applying it", () => {
    // Omarchy's colors.toml and every base16 palette carry one. Throwing it
    // away at parse time would mean re-reading the source to turn
    // aria.fm-8tg5.1 on later.
    const r = parseTheme(tierB({ accent: "#89b4fa" }));
    expect(r.ok).toBe(true);
    if (!r.ok) return;
    expect(r.doc.accent).toBe("#89b4fa");
  });

  it("requires every token at tier A and names the ones missing", () => {
    const { card, border, ...rest } = tierA().tokens as Record<string, string>;
    void card;
    void border;
    const e = errorsOf(tierA({ tokens: rest }));
    expect(e["tokens.card"]).toMatch(/hex colour/);
    expect(e["tokens.border"]).toMatch(/hex colour/);
  });

  it("reports every bad field at once, not just the first", () => {
    // The editor renders these inline; returning one at a time would make
    // fixing a theme a guessing game played one save at a time.
    const e = errorsOf({
      schema: SCHEMA_VERSION,
      slug: "Not A Slug",
      name: "",
      mode: "sepia",
      tier: "Z",
      source: "nowhere",
    });
    expect(Object.keys(e).sort()).toEqual(["mode", "name", "slug", "source", "tier"]);
  });

  it("rejects a token name aria.fm does not have", () => {
    const e = errorsOf(tierA({ tokens: { ...tierA().tokens, "card-borderr": "#fff" } }));
    expect(e["tokens.card-borderr"]).toMatch(/not a token/);
  });

  it("rejects a colour that is not hex, and shows what it got", () => {
    const e = errorsOf(tierB({ anchors: { background: "hsl(0 0% 0%)", foreground: "#fff" } }));
    expect(e["anchors.background"]).toContain("#1e1e2e");
    expect(e["anchors.background"]).toContain('"hsl(0 0% 0%)"');
  });

  it("refuses tier B carrying tokens rather than quietly preferring one", () => {
    const e = errorsOf(tierB({ tokens: { card: "#111111" } }));
    expect(e.tokens).toMatch(/derives its tokens/);
  });

  it("refuses a newer schema with an instruction, not a shrug", () => {
    const e = errorsOf({ ...tierB(), schema: SCHEMA_VERSION + 1 });
    expect(e.schema).toMatch(/Update aria\.fm/);
  });

  it("refuses anything that is not an object", () => {
    for (const bad of [null, 42, "a theme", [], undefined]) {
      const r = parseTheme(bad);
      expect(r.ok).toBe(false);
    }
  });

  it("does not throw on hostile input", () => {
    // A theme file is user-editable and import accepts a pasted blob.
    expect(() => parseTheme({ schema: 1, tokens: 5, anchors: "no", tier: {} })).not.toThrow();
  });
});

describe("inferMode", () => {
  it("is not called during parsing", () => {
    // mode is required, so a parsed document always states what it is and two
    // runs of the parser cannot disagree about it. Inference belongs to the
    // import path, where a pasted palette never declared one.
    const e = errorsOf({ ...tierB(), mode: undefined });
    expect(e.mode).toMatch(/inferMode/);
  });

  it("reads real palette backgrounds the way a human would", () => {
    expect(inferMode("#000000")).toBe("dark");
    expect(inferMode("#1e1e2e")).toBe("dark"); // Catppuccin Mocha
    expect(inferMode("#2d353b")).toBe("dark"); // Everforest, the lightest dark
    expect(inferMode("#faf4ed")).toBe("light"); // Rosé Pine Dawn
    expect(inferMode("#ffffff")).toBe("light");
  });

  it("expands three-digit hex", () => {
    expect(luminance("#fff")).toBeCloseTo(luminance("#ffffff"), 10);
    expect(inferMode("#000")).toBe("dark");
  });
});
