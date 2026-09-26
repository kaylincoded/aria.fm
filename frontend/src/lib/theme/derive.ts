// A theme document in, twenty-four CSS values out (aria.fm-0lnu).
//
// The design principle is re-derive, do not substitute (docs/theming.md).
// aria.fm's palette is not a set of colours, it is a set of contrast
// relationships to the ground. A theme supplies the ground, the text and its
// hue; the relationships are aria.fm's and do not move.
//
// The acceptance test for every rule in this file is self-reproduction: fed
// aria.fm's own palette it must return aria.fm's own hex values. A rule that
// cannot regenerate the value a human already chose is not a candidate — that
// filter already killed one approach (mixing primary into the ground at 29.7%
// gives #29050b against the hand-authored #211214).
//
// Pure: no DOM, no I/O, no clock.

import {
  contrast,
  fitToContrast,
  isLight,
  parseHex,
  rgbToOklch,
  toHex,
} from "./color";
import type { ThemeDocument } from "./schema";
import { THEME_TOKENS, type ThemeToken } from "./tokens";

/**
 * The brand. Not themeable, not derived — see docs/theming.md. Held here
 * because mark-dot takes its hue, so the mark follows the brand rather than
 * drifting from it.
 */
export const BRAND_PRIMARY = "#eb4763";

/**
 * Measured from aria.fm's own palette against its own background, at full
 * precision. Two decimals is not enough: rounding alone moved `card` off
 * #0f0f0f by one unit the first time this was fitted.
 */
const RATIO: Readonly<Partial<Record<ThemeToken, number>>> = {
  card: 1.097926,
  popover: 1.097926,
  muted: 1.170808,
  secondary: 1.170808,
  "secondary-press": 1.216328,
  accent: 1.268235,
  border: 1.347782,
  input: 1.347782,
  "border-hover": 2.274476,
  "muted-foreground": 7.370936,
  mark: 1.131428,
  "mark-dot": 1.161105,
};

/** mark-dot's chroma as a fraction of the brand's — "a trace of rose". */
const MARK_DOT_CHROMA_OF_PRIMARY = 0.130192;

/** Sit over album art, whose colours aria.fm never controls, so they do not
 *  move with the theme or its mode (aria.fm-3qjt). */
const FIXED: Readonly<Partial<Record<ThemeToken, string>>> = {
  scrim: "#000000",
  "scrim-artwork": "#000000",
  "on-artwork": "#ffffff",
};

/** Semantic, not decorative. A document may override them; most will not. */
const STATUS_DEFAULTS = {
  destructive: "#d92626",
  warning: "#f6a823",
  "destructive-foreground": "#fafafa",
} as const;

export interface DeriveWarning {
  token: ThemeToken;
  wanted: number;
  got: number;
  message: string;
}

export interface DeriveResult {
  tokens: Record<ThemeToken, string>;
  /**
   * Targets the ground could not reach. Empty for every palette in the
   * catalog. Never silently swallowed: a ground so light that muted text
   * cannot reach 7.37 against it is a real problem with the theme, and the
   * validator and the editor both surface these.
   */
  warnings: DeriveWarning[];
}

/** How far off a fitted ratio may land before it is worth saying so. */
const RATIO_EPSILON = 0.02;

export function derive(doc: ThemeDocument): DeriveResult {
  // Tier A authored every value by hand; there is nothing to derive, and
  // second-guessing a human's palette is not this function's job.
  if (doc.tier === "A") {
    if (!doc.tokens) {
      throw new Error("derive: tier A document reached derive() without tokens");
    }
    return { tokens: { ...doc.tokens }, warnings: [] };
  }

  if (!doc.anchors) {
    throw new Error(`derive: tier ${doc.tier} document reached derive() without anchors`);
  }

  const ground = parseHex(doc.anchors.background);
  const { C: groundC, h: groundH } = rgbToOklch(ground);
  const brand = rgbToOklch(parseHex(BRAND_PRIMARY));

  const tokens = {} as Record<ThemeToken, string>;
  const warnings: DeriveWarning[] = [];

  tokens.background = doc.anchors.background;
  tokens.foreground = doc.anchors.foreground;
  // A surface's own foreground is the page's: aria.fm's card-foreground,
  // popover-foreground, secondary-foreground and accent-foreground are all
  // #fafafa, the same value as foreground.
  tokens["card-foreground"] = doc.anchors.foreground;
  tokens["popover-foreground"] = doc.anchors.foreground;
  tokens["secondary-foreground"] = doc.anchors.foreground;
  tokens["accent-foreground"] = doc.anchors.foreground;

  for (const [token, value] of Object.entries(FIXED)) {
    tokens[token as ThemeToken] = value;
  }
  tokens.destructive = doc.anchors.destructive ?? STATUS_DEFAULTS.destructive;
  tokens.warning = doc.anchors.warning ?? STATUS_DEFAULTS.warning;
  tokens["destructive-foreground"] = STATUS_DEFAULTS["destructive-foreground"];

  for (const [token, target] of Object.entries(RATIO) as [ThemeToken, number][]) {
    // Surfaces carry the GROUND's hue and chroma, so a tinted theme stays
    // tinted all the way up its ramp. mark-dot is the exception: it takes the
    // brand's hue at a fraction of its chroma, which is what makes the
    // monogram's dot read as a trace of rose rather than as more of the page.
    const isMarkDot = token === "mark-dot";
    const fit = fitToContrast(
      ground,
      target,
      isMarkDot ? brand.C * MARK_DOT_CHROMA_OF_PRIMARY : groundC,
      isMarkDot ? brand.h : groundH,
    );
    tokens[token] = toHex(fit.rgb);
    if (Math.abs(fit.ratio - target) > RATIO_EPSILON) {
      warnings.push({
        token,
        wanted: target,
        got: fit.ratio,
        message: `${token} could only reach ${fit.ratio.toFixed(2)}:1 against this background, not ${target.toFixed(2)}:1 — the ground has run out of room`,
      });
    }
  }

  // Cheap insurance against a token being added to the vocabulary and never
  // wired up here: the caller writes these straight onto :root, where a
  // missing one is invisible until someone looks at the wrong screen.
  for (const t of THEME_TOKENS) {
    if (tokens[t] === undefined) {
      throw new Error(`derive: no rule produces ${t}; add it to derive.ts`);
    }
  }

  return { tokens, warnings };
}

/**
 * Contrast between two derived tokens, for the validator and the editor's
 * inline hints. Here rather than in color.ts because it speaks in token names.
 */
export function tokenContrast(
  tokens: Record<ThemeToken, string>,
  a: ThemeToken,
  b: ThemeToken,
): number {
  return contrast(parseHex(tokens[a]), parseHex(tokens[b]));
}

/** Whether a derived palette is a light one. */
export function derivedIsLight(tokens: Record<ThemeToken, string>): boolean {
  return isLight(parseHex(tokens.background));
}
