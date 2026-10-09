import { describe, expect, it } from "vitest";
import {
  BRAND_TOKENS,
  THEME_TOKENS,
  TOKEN_POLARITY,
  isBrandToken,
  isThemeToken,
} from "./tokens";

// aria.fm-mr9y. tokens.ts is a contract with globals.css.
//
// The comparison against globals.css itself is scripts/check-theme-tokens.sh:
// the frontend has no @types/node for node:fs, and a ?raw import comes back
// empty through the Tailwind plugin.

describe("the token vocabulary", () => {
  it("keeps the brand out of the themeable set", () => {
    for (const brand of BRAND_TOKENS) {
      expect(THEME_TOKENS).not.toContain(brand);
    }
  });

  it("classifies every themeable token's polarity", () => {
    // derive() needs a polarity to know which way to walk on a light ground.
    expect(Object.keys(TOKEN_POLARITY).sort()).toEqual([...THEME_TOKENS].sort());
  });

  it("holds the artwork family fixed against the mode", () => {
    // aria.fm-3qjt. These sit over album art, so they don't flip with the
    // theme.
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
