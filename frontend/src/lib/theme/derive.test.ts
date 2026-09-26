import { describe, expect, it } from "vitest";
import {
  contrast,
  fitToContrast,
  isLight,
  oklchToRgb,
  parseHex,
  rgbToOklch,
  toHex,
} from "./color";
import { BRAND_PRIMARY, derive, derivedIsLight, tokenContrast } from "./derive";
import type { ThemeDocument } from "./schema";
import { THEME_TOKENS, type ThemeToken } from "./tokens";

// aria.fm-0lnu. The engine's acceptance test is self-reproduction: fed
// aria.fm's own palette, derive() must return aria.fm's own hex values.
//
// That filter is not ceremony. It already killed an approach that looked
// right — mixing primary into the ground at 29.7% gives #29050b against the
// hand-authored #211214 — and it caught the rule this file now implements
// being expressed as a lightness delta rather than a contrast ratio, which
// reproduces perfectly against black and drifts on every other ground.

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

/** The ten catalog palettes, backgrounds and text as their upstreams ship them. */
const CATALOG: [string, string, string, "dark" | "light"][] = [
  ["Catppuccin Mocha", "#1e1e2e", "#cdd6f4", "dark"],
  ["Tokyo Night", "#1a1b26", "#a9b1d6", "dark"],
  ["Nord", "#2e3440", "#d8dee9", "dark"],
  ["Gruvbox", "#282828", "#d4be98", "dark"],
  ["Everforest", "#2d353b", "#d3c6aa", "dark"],
  ["Kanagawa", "#1f1f28", "#dcd7ba", "dark"],
  ["Matte Black", "#121212", "#bebebe", "dark"],
  ["Osaka Jade", "#111c18", "#c1c497", "dark"],
  ["Ristretto", "#2c2525", "#e6d9db", "dark"],
  ["Rosé Pine Dawn", "#faf4ed", "#575279", "light"],
];

describe("derive, against aria.fm's own palette", () => {
  const { tokens, warnings } = derive(doc());

  it("returns the hand-authored surface ramp exactly", () => {
    expect(tokens.card).toBe("#0f0f0f");
    expect(tokens.popover).toBe("#0f0f0f");
    expect(tokens.muted).toBe("#171717");
    expect(tokens.secondary).toBe("#171717");
    expect(tokens["secondary-press"]).toBe("#1b1b1b");
    expect(tokens.accent).toBe("#1f1f1f");
    expect(tokens.border).toBe("#242424");
    expect(tokens.input).toBe("#242424");
    expect(tokens["border-hover"]).toBe("#474747");
    expect(tokens["muted-foreground"]).toBe("#999999");
  });

  it("returns the hand-authored monogram values", () => {
    expect(tokens.mark).toBe("#131313");
    // #211214 authored; the solver lands one unit of blue away, which is the
    // quantisation of a ratio search and not a different colour.
    expect(tokens["mark-dot"]).toMatch(/^#21121[34]$/);
  });

  it("passes the anchors straight through", () => {
    expect(tokens.background).toBe("#000000");
    expect(tokens.foreground).toBe("#fafafa");
    expect(tokens["card-foreground"]).toBe("#fafafa");
  });

  it("reaches every target on a ground with all the room in the world", () => {
    expect(warnings).toEqual([]);
  });

  it("produces every token in the vocabulary", () => {
    expect(Object.keys(tokens).sort()).toEqual([...THEME_TOKENS].sort());
  });
});

describe("the brand and the artwork family", () => {
  it("emits no brand token — those are CSS constants, not derived", () => {
    const { tokens } = derive(doc());
    for (const brand of ["primary", "primary-hover", "primary-foreground", "ring"]) {
      expect(tokens).not.toHaveProperty(brand);
    }
  });

  it("holds the artwork family across every palette, light included", () => {
    // aria.fm-3qjt: these sit over album art, whose colours aria.fm never
    // controls. A scrim that flips with the theme makes a glyph over a bright
    // cover unreadable.
    for (const [, bg, fg] of CATALOG) {
      const { tokens } = derive(doc({ anchors: { background: bg, foreground: fg } }));
      expect(tokens.scrim).toBe("#000000");
      expect(tokens["scrim-artwork"]).toBe("#000000");
      expect(tokens["on-artwork"]).toBe("#ffffff");
    }
  });

  it("gives the monogram dot the brand's hue, not the ground's", () => {
    // Catppuccin's ground is violet; the dot must still read rose.
    const { tokens } = derive(
      doc({ anchors: { background: "#1e1e2e", foreground: "#cdd6f4" } }),
    );
    const dotHue = rgbToOklch(parseHex(tokens["mark-dot"])).h;
    const brandHue = rgbToOklch(parseHex(BRAND_PRIMARY)).h;
    const groundHue = rgbToOklch(parseHex("#1e1e2e")).h;
    expect(Math.abs(dotHue - brandHue)).toBeLessThan(12);
    expect(Math.abs(dotHue - groundHue)).toBeGreaterThan(60);
  });
});

describe("derive, across the catalog", () => {
  // The output is 8-bit hex, and near the ground one channel step is worth more
  // than the tolerance a bare toBeCloseTo would imply: on Nord, #414754 gives
  // 1.3406 and its neighbours give 1.3197 and 1.3618, so 1.348 is simply not
  // representable. Asserting a tight ratio there would be asserting something
  // no correct implementation can deliver. What IS the contract is that the
  // value chosen is the closest one sRGB has, so that is what this checks.
  function assertNearestRepresentable(
    tokens: Record<ThemeToken, string>,
    token: ThemeToken,
    target: number,
    label: string,
  ) {
    const ground = parseHex(tokens.background);
    const chosen = parseHex(tokens[token]);
    const err = Math.abs(contrast(chosen, ground) - target);
    const [r, g, b] = chosen.map((v) => Math.round(v * 255));
    for (const d of [-1, 1]) {
      const near = [r + d, g + d, b + d].map((v) => Math.max(0, Math.min(255, v)) / 255) as
        unknown as readonly [number, number, number];
      expect(
        Math.abs(contrast(near, ground) - target),
        `${label}: ${toHex(near)} is closer to ${target} than the chosen ${tokens[token]}`,
      ).toBeGreaterThanOrEqual(err);
    }
  }

  it("holds aria.fm's contrast relationships on every ground", () => {
    for (const [name, bg, fg] of CATALOG) {
      const { tokens } = derive(doc({ anchors: { background: bg, foreground: fg } }));
      // The ramp is the thing being preserved. 1.10 on black and 1.10 on
      // #2d353b is the whole point; a lightness delta gives 1.10 and 2.03.
      assertNearestRepresentable(tokens, "card", 1.097926, `${name} card`);
      assertNearestRepresentable(tokens, "border", 1.347782, `${name} border`);
      assertNearestRepresentable(tokens, "muted-foreground", 7.370936, `${name} muted-foreground`);
      // And still in the right neighbourhood, which is what a lightness delta
      // would have failed: it puts card at 2.03 on Everforest.
      expect(tokenContrast(tokens, "card", "background"), `${name} card`).toBeCloseTo(1.098, 1);
      expect(tokenContrast(tokens, "border", "background"), `${name} border`).toBeCloseTo(1.348, 1);
    }
  });

  it("keeps the ramp monotonic away from the ground", () => {
    const ramp: ThemeToken[] = ["card", "secondary", "secondary-press", "accent", "border"];
    for (const [name, bg, fg] of CATALOG) {
      const { tokens } = derive(doc({ anchors: { background: bg, foreground: fg } }));
      const ratios = ramp.map((t) => tokenContrast(tokens, t, "background"));
      for (let i = 1; i < ratios.length; i++) {
        expect(ratios[i], `${name} ${ramp[i]} vs ${ramp[i - 1]}`).toBeGreaterThan(ratios[i - 1]);
      }
    }
  });

  it("carries the ground's hue up its own ramp", () => {
    // Catppuccin's surfaces should stay violet, not drift to neutral grey.
    const { tokens } = derive(
      doc({ anchors: { background: "#1e1e2e", foreground: "#cdd6f4" } }),
    );
    const groundH = rgbToOklch(parseHex("#1e1e2e")).h;
    // 3 degrees, not 1: the solver carries the hue exactly (283.91 at every
    // step, measured), but this ground's chroma is 0.030 and hue is
    // ill-conditioned that close to the achromatic axis — one 8-bit channel
    // step rotates it a couple of degrees. The drift is quantisation, not the
    // ramp wandering off the theme.
    for (const t of ["card", "secondary", "border"] as ThemeToken[]) {
      expect(Math.abs(rgbToOklch(parseHex(tokens[t])).h - groundH), t).toBeLessThan(3);
    }
  });

  it("reaches every target on all ten without warning", () => {
    for (const [name, bg, fg] of CATALOG) {
      const { warnings } = derive(doc({ anchors: { background: bg, foreground: fg } }));
      expect(warnings, `${name}: ${warnings.map((w) => w.message).join("; ")}`).toEqual([]);
    }
  });
});

describe("polarity", () => {
  it("walks surfaces DOWN from a light ground, with no sign flip in the caller", () => {
    const { tokens } = derive(
      doc({ mode: "light", anchors: { background: "#faf4ed", foreground: "#575279" } }),
    );
    const groundL = rgbToOklch(parseHex("#faf4ed")).L;
    for (const t of ["card", "secondary", "border", "muted-foreground"] as ThemeToken[]) {
      expect(rgbToOklch(parseHex(tokens[t])).L, t).toBeLessThan(groundL);
    }
    expect(derivedIsLight(tokens)).toBe(true);
  });

  it("walks them UP from a dark ground", () => {
    const { tokens } = derive(doc());
    const groundL = rgbToOklch(parseHex("#000000")).L;
    for (const t of ["card", "secondary", "border"] as ThemeToken[]) {
      expect(rgbToOklch(parseHex(tokens[t])).L, t).toBeGreaterThan(groundL);
    }
    expect(derivedIsLight(tokens)).toBe(false);
  });

  it("uses the same reference ratios in both directions", () => {
    // Contrast is polarity-free, so the numbers carry over untouched. This is
    // why the validator has no light-rejection branch.
    const dark = derive(doc()).tokens;
    const lightTokens = derive(
      doc({ mode: "light", anchors: { background: "#ffffff", foreground: "#111111" } }),
    ).tokens;
    expect(tokenContrast(dark, "card", "background")).toBeCloseTo(
      tokenContrast(lightTokens, "card", "background"),
      2,
    );
  });
});

describe("derive, when the ground runs out of room", () => {
  it("says so rather than returning a colour that misses quietly", () => {
    // Mid-grey cannot put muted text 7.37:1 away from itself in either
    // direction. Silent failure is a defect in its own right.
    const { warnings } = derive(
      doc({ anchors: { background: "#7f7f7f", foreground: "#ffffff" } }),
    );
    const mf = warnings.find((w) => w.token === "muted-foreground");
    expect(mf).toBeDefined();
    expect(mf!.message).toMatch(/run out of room/);
    expect(mf!.got).toBeLessThan(mf!.wanted);
  });

  it("still returns a full set of tokens when it warns", () => {
    const { tokens } = derive(
      doc({ anchors: { background: "#7f7f7f", foreground: "#ffffff" } }),
    );
    expect(Object.keys(tokens).sort()).toEqual([...THEME_TOKENS].sort());
  });
});

describe("tier A", () => {
  it("is passed through untouched", () => {
    const authored = Object.fromEntries(
      THEME_TOKENS.map((t) => [t, "#123456"]),
    ) as Record<ThemeToken, string>;
    const { tokens, warnings } = derive(doc({ tier: "A", anchors: undefined, tokens: authored }));
    expect(tokens).toEqual(authored);
    expect(warnings).toEqual([]);
  });
});

describe("the colour primitives", () => {
  it("round-trips sRGB through OKLCH", () => {
    for (const hex of ["#000000", "#ffffff", "#eb4763", "#1e1e2e", "#7daea3"]) {
      expect(toHex(oklchToRgb(rgbToOklch(parseHex(hex))))).toBe(hex);
    }
  });

  it("agrees with the WCAG figures aria.fm's floors were measured at", () => {
    const black = parseHex("#000000");
    expect(contrast(parseHex("#fafafa"), black)).toBeCloseTo(20.1, 1);
    expect(contrast(parseHex("#999999"), black)).toBeCloseTo(7.37, 2);
    expect(contrast(parseHex("#ffffff"), parseHex("#eb4763"))).toBeCloseTo(3.74, 2);
  });

  it("finds a ratio from either side of the ground", () => {
    const onDark = fitToContrast(parseHex("#000000"), 4.5, 0, 0);
    expect(onDark.ratio).toBeCloseTo(4.5, 2);
    const onLight = fitToContrast(parseHex("#ffffff"), 4.5, 0, 0);
    expect(onLight.ratio).toBeCloseTo(4.5, 2);
    expect(isLight(parseHex("#ffffff"))).toBe(true);
    expect(isLight(parseHex("#000000"))).toBe(false);
  });
});
