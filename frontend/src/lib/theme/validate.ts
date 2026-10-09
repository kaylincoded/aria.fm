// Does this palette hold up (aria.fm-l0cr).
//
// Runs over the OUTPUT of derive(), so a hand-authored tier-A theme is held
// to the same bar as a pasted one.
//
// aria.fm's measured values are two kinds of number (docs/theming.md):
//
//   TARGETS are relationships derive() reproduces on every ground (card sits
//   1.0979 from any background), so they are asserted tightly.
//
//   FLOORS are accessibility minima for pairs a theme CHOOSES, above all its
//   foreground. aria.fm's own 20.12 is near-white on pure black, not a bar
//   other palettes can meet; the floor is WCAG AA.

import { contrast, parseHex } from "./color";
import { derive, type DeriveWarning } from "./derive";
import type { ThemeDocument } from "./schema";
import { BRAND_TOKENS, THEME_TOKENS, type ThemeToken } from "./tokens";

/** WCAG 2.1 AA, normal text. The bar for anything that has to be read. */
export const AA_TEXT = 4.5;

/** Pairs a theme's own choices can break. */
const TEXT_PAIRS: [ThemeToken, ThemeToken, string][] = [
  ["foreground", "background", "body text on the page"],
  ["foreground", "card", "body text on a card"],
  ["muted-foreground", "background", "secondary text on the page"],
  ["muted-foreground", "card", "secondary text on a card"],
  ["destructive-foreground", "destructive", "text on a destructive control"],
  ["on-artwork", "scrim-artwork", "a glyph over album art"],
];

/** Relationships derive() reproduces on every ground, to four decimals. */
const STRUCTURAL: [ThemeToken, number][] = [
  ["card", 1.097926],
  ["popover", 1.097926],
  ["muted", 1.170808],
  ["secondary", 1.170808],
  ["secondary-press", 1.216328],
  ["accent", 1.268235],
  ["border", 1.347782],
  ["input", 1.347782],
  ["border-hover", 2.274476],
  ["muted-foreground", 7.370936],
];

/** 8-bit sRGB cannot always land on a target; near the ground one channel step
 *  is worth ~0.02 of ratio. */
const STRUCTURAL_EPSILON = 0.05;

/** The ramp, in the order it must move away from the ground. */
const RAMP: ThemeToken[] = ["card", "secondary", "secondary-press", "accent", "border"];

export type ViolationKind =
  | "missing"
  | "unparseable"
  | "brand"
  | "contrast"
  | "structure"
  | "unreachable";

export interface Violation {
  kind: ViolationKind;
  /** Dotted path the editor keys inline errors off, matching ThemeError. */
  field: string;
  message: string;
}

export interface ValidationResult {
  ok: boolean;
  violations: Violation[];
}

const HEX = /^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$/;

/**
 * Validate a derived palette.
 *
 * `warnings` are derive()'s own (a ground that could not reach a target); they
 * become violations rather than being dropped.
 */
export function validateTokens(
  tokens: Record<ThemeToken, string>,
  warnings: readonly DeriveWarning[] = [],
): ValidationResult {
  const v: Violation[] = [];

  for (const t of THEME_TOKENS) {
    const value = tokens[t];
    if (value === undefined) {
      v.push({ kind: "missing", field: `tokens.${t}`, message: `${t} was never produced` });
    } else if (!HEX.test(value)) {
      v.push({
        kind: "unparseable",
        field: `tokens.${t}`,
        message: `${t} is ${JSON.stringify(value)}, which is not a hex colour`,
      });
    }
  }
  for (const b of BRAND_TOKENS) {
    if (b in tokens) {
      v.push({
        kind: "brand",
        field: `tokens.${b}`,
        message: `${b} is a brand constant and must not appear in a derived palette`,
      });
    }
  }
  // Everything below reads colors; bail rather than throw on a broken set.
  if (v.length) return { ok: false, violations: v };

  for (const [a, b, what] of TEXT_PAIRS) {
    const ratio = contrast(parseHex(tokens[a]), parseHex(tokens[b]));
    if (ratio < AA_TEXT) {
      v.push({
        kind: "contrast",
        field: `tokens.${a}`,
        message: `${what} is ${ratio.toFixed(2)}:1 against ${b}, below the ${AA_TEXT}:1 needed to read it`,
      });
    }
  }

  const ground = parseHex(tokens.background);
  for (const [token, target] of STRUCTURAL) {
    const got = contrast(parseHex(tokens[token]), ground);
    if (Math.abs(got - target) > STRUCTURAL_EPSILON) {
      v.push({
        kind: "structure",
        field: `tokens.${token}`,
        message: `${token} sits ${got.toFixed(3)}:1 from the background; aria.fm's ramp puts it at ${target.toFixed(3)}:1`,
      });
    }
  }

  let previous = 1;
  for (const token of RAMP) {
    const got = contrast(parseHex(tokens[token]), ground);
    if (got <= previous) {
      v.push({
        kind: "structure",
        field: `tokens.${token}`,
        message: `the surface ramp stops rising at ${token} (${got.toFixed(3)}:1, after ${previous.toFixed(3)}:1) — surfaces would stack in the wrong order`,
      });
    }
    previous = got;
  }

  for (const w of warnings) {
    v.push({ kind: "unreachable", field: `tokens.${w.token}`, message: w.message });
  }

  return { ok: v.length === 0, violations: v };
}

/** Derive a document and validate the result in one step. */
export function validateTheme(doc: ThemeDocument): ValidationResult {
  const { tokens, warnings } = derive(doc);
  return validateTokens(tokens, warnings);
}
