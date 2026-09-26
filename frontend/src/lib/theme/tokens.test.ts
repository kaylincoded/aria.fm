import { describe, expect, it } from "vitest";
import {
  BRAND_TOKENS,
  THEME_TOKENS,
  TOKEN_POLARITY,
  isBrandToken,
  isThemeToken,
} from "./tokens";

// aria.fm-mr9y. tokens.ts is a contract with globals.css, and nothing else
// enforces it.
//
// The failure this prevents is silent in both directions. A token declared in
// CSS but missing here can never be themed — it keeps aria.fm's value under
// every theme, and the only symptom is one stubborn colour nobody can explain.
// A token here but not in CSS is a field the editor offers, the validator
// checks and derive() computes, writing into a custom property no rule reads.
// Neither shows up on the default palette, which is where the work is done.
//
// The comparison against globals.css itself lives in
// scripts/check-theme-tokens.sh, not here: reading the stylesheet needs either
// node:fs (the frontend has no @types/node of its own — the one in the tree
// belongs to node-vibrant) or a ?raw import, which the Tailwind plugin
// consumes and returns empty. Shell has the file either way. What is left here
// is everything that does not need the CSS.

describe("the token vocabulary", () => {
  it("keeps the brand out of the themeable set", () => {
    for (const brand of BRAND_TOKENS) {
      expect(THEME_TOKENS).not.toContain(brand);
    }
  });

  it("classifies every themeable token's polarity", () => {
    // A token added to THEME_TOKENS without a polarity is a token derive()
    // will not know which way to walk on a light ground.
    expect(Object.keys(TOKEN_POLARITY).sort()).toEqual([...THEME_TOKENS].sort());
  });

  it("holds the artwork family fixed against the mode", () => {
    // aria.fm-3qjt. These sit over album art, whose colours aria.fm never
    // controls. Flip them with the theme and a glyph over a bright cover
    // becomes unreadable — the whole reason the scrim families are separate.
    expect(TOKEN_POLARITY["scrim-artwork"]).toBe("fixed");
    expect(TOKEN_POLARITY["on-artwork"]).toBe("fixed");
    // The modal backdrop is the other family and DOES follow the theme.
    expect(TOKEN_POLARITY.scrim).toBe("follows");
  });

  it("recognises its own members and nothing else", () => {
    expect(isThemeToken("card")).toBe(true);
    expect(isThemeToken("primary")).toBe(false);
    expect(isBrandToken("primary")).toBe(true);
    expect(isBrandToken("card")).toBe(false);
    expect(isThemeToken("carde")).toBe(false);
  });
});
