// The token vocabulary a theme document speaks (aria.fm-mr9y).
//
// This list is a CONTRACT with globals.css, not a copy of it. tokens.test.ts
// reads the @theme block and fails if the two drift, because a token that
// exists in CSS but not here can never be themed, and one that exists here but
// not in CSS is a field the engine writes into the void. Neither failure is
// visible on the default palette, which is exactly why it is gated.

/** Tokens a theme document may set. */
export const THEME_TOKENS = [
  "background",
  "foreground",
  "card",
  "card-foreground",
  "popover",
  "popover-foreground",
  "muted",
  "muted-foreground",
  "secondary",
  "secondary-foreground",
  "secondary-press",
  "accent",
  "accent-foreground",
  "border",
  "border-hover",
  "input",
  "warning",
  "destructive",
  "destructive-foreground",
  "scrim",
  "scrim-artwork",
  "on-artwork",
  "mark",
  "mark-dot",
] as const;

/**
 * Tokens a theme may NOT set. The rose is aria.fm's identity, in the same
 * category as the Spotify green (docs/theming.md, "The brand is not
 * themeable"). Held fixed it cleared the 3:1 floor on all ten catalog
 * palettes; adapting it clipped six of them out of sRGB gamut, silently.
 *
 * A document naming one of these is rejected rather than ignored — a theme
 * author who wrote it meant it, and silence would leave them guessing.
 * aria.fm-8tg5.1 is the opt-in switch that lets the theme's accent through.
 */
export const BRAND_TOKENS = [
  "primary",
  "primary-hover",
  "primary-foreground",
  "ring",
] as const;

export type ThemeToken = (typeof THEME_TOKENS)[number];
export type BrandToken = (typeof BRAND_TOKENS)[number];

/**
 * Whether a token flips when the theme's mode does.
 *
 * "follows" — walks the other way on a light ground, like every surface.
 * "fixed"   — does not, because what sits behind it is not the page
 *             (aria.fm-3qjt). scrim-artwork darkens album art, whose colours
 *             aria.fm never controls, and on-artwork is the glyph drawn on top
 *             of that scrim. Flip either with the theme and a glyph over a
 *             bright cover becomes unreadable.
 */
export type Polarity = "follows" | "fixed";

export const TOKEN_POLARITY: Readonly<Record<ThemeToken, Polarity>> = {
  background: "follows",
  foreground: "follows",
  card: "follows",
  "card-foreground": "follows",
  popover: "follows",
  "popover-foreground": "follows",
  muted: "follows",
  "muted-foreground": "follows",
  secondary: "follows",
  "secondary-foreground": "follows",
  "secondary-press": "follows",
  accent: "follows",
  "accent-foreground": "follows",
  border: "follows",
  "border-hover": "follows",
  input: "follows",
  warning: "follows",
  destructive: "follows",
  "destructive-foreground": "follows",
  scrim: "follows",
  "scrim-artwork": "fixed",
  "on-artwork": "fixed",
  mark: "follows",
  "mark-dot": "follows",
};

const THEME_SET: ReadonlySet<string> = new Set(THEME_TOKENS);
const BRAND_SET: ReadonlySet<string> = new Set(BRAND_TOKENS);

export function isThemeToken(name: string): name is ThemeToken {
  return THEME_SET.has(name);
}

export function isBrandToken(name: string): name is BrandToken {
  return BRAND_SET.has(name);
}
