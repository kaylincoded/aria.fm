// The theme document: one shape for every provider and every fidelity tier
// (aria.fm-mr9y).
//
// The on-disk format for a custom theme (<config>/aria.fm/themes/<slug>.json)
// and the import/export format, hence the version field.
//
// parseTheme never throws and never half-accepts. It returns every problem,
// each naming its field, so the editor can show it by the control that caused
// it (aria.fm-prdz).

import {
  BRAND_TOKENS,
  THEME_TOKENS,
  isBrandToken,
  type ThemeToken,
} from "./tokens";

export const SCHEMA_VERSION = 1;

export type ThemeMode = "dark" | "light";

/**
 * How much of the palette the document specifies.
 *
 * A — every themeable token, authored by hand, for total control.
 * B — anchors only; derive() fills the rest. Every built-in ships this way
 *     (see catalog.ts), and it is the custom editor's default.
 * C — an imported palette (Omarchy, base16, a pasted terminal theme), fully
 *     derived. Same as B to the parser; the tier records where it came from.
 */
export type ThemeTier = "A" | "B" | "C";

export type ThemeSource = "builtin" | "custom" | "omarchy" | "import";

export interface ThemeAnchors {
  background: string;
  foreground: string;
  /** Optional: derive() has defaults for both. */
  destructive?: string;
  warning?: string;
}

export interface ThemeDocument {
  schema: number;
  slug: string;
  name: string;
  author?: string;
  mode: ThemeMode;
  tier: ThemeTier;
  source: ThemeSource;
  /** Tier A only: every themeable token. */
  tokens?: Record<ThemeToken, string>;
  /** Tier B and C only. */
  anchors?: ThemeAnchors;
  /**
   * The palette's own accent, kept but NOT applied until aria.fm-8tg5.1, so
   * turning that on doesn't mean re-reading the source.
   */
  accent?: string;
}

export interface ThemeError {
  /** Dotted path, e.g. "tokens.card" — the editor keys its inline errors off this. */
  field: string;
  message: string;
}

export type ParseResult =
  | { ok: true; doc: ThemeDocument }
  | { ok: false; errors: ThemeError[] };

/** #rgb, #rrggbb or #rrggbbaa, the only accepted form: every palette aria.fm
 *  ingests is already hex. */
const HEX = /^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$/;
const SLUG = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

/**
 * Relative luminance of a hex color, per WCAG 2.1.
 */
export function luminance(hex: string): number {
  const h = hex.replace("#", "");
  const full =
    h.length === 3
      ? h
          .split("")
          .map((c) => c + c)
          .join("")
      : h.slice(0, 6);
  const [r, g, b] = [0, 2, 4].map((i) => {
    const v = parseInt(full.slice(i, i + 2), 16) / 255;
    return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/**
 * A guess at a palette's mode from its background.
 *
 * NOT called during parsing, where `mode` is required. For the import path
 * (aria.fm-1hdg), where a pasted palette never declared one.
 */
export function inferMode(background: string): ThemeMode {
  return luminance(background) > 0.18 ? "light" : "dark";
}

function checkColour(
  value: unknown,
  field: string,
  errors: ThemeError[],
): string | undefined {
  if (typeof value !== "string" || !HEX.test(value)) {
    errors.push({
      field,
      message: `expected a hex colour like #1e1e2e, got ${describe(value)}`,
    });
    return undefined;
  }
  return value;
}

function describe(v: unknown): string {
  if (typeof v === "string") return JSON.stringify(v);
  if (v === undefined) return "nothing";
  if (v === null) return "null";
  if (Array.isArray(v)) return "an array";
  if (typeof v === "object") return "an object";
  return String(v);
}

export function parseTheme(input: unknown): ParseResult {
  const errors: ThemeError[] = [];

  if (!isRecord(input)) {
    return {
      ok: false,
      errors: [{ field: "", message: `expected an object, got ${describe(input)}` }],
    };
  }

  // Version first: everything below assumes this shape, so a future document
  // must be refused rather than misread as a broken current one.
  if (input.schema !== SCHEMA_VERSION) {
    return {
      ok: false,
      errors: [
        {
          field: "schema",
          message:
            typeof input.schema === "number" && input.schema > SCHEMA_VERSION
              ? `written for schema ${input.schema}; this build understands ${SCHEMA_VERSION}. Update aria.fm.`
              : `expected schema ${SCHEMA_VERSION}, got ${describe(input.schema)}`,
        },
      ],
    };
  }

  const slug = typeof input.slug === "string" ? input.slug : "";
  if (!SLUG.test(slug)) {
    errors.push({
      field: "slug",
      message: `expected lowercase words joined by hyphens, got ${describe(input.slug)}`,
    });
  }

  const name = typeof input.name === "string" ? input.name.trim() : "";
  if (!name) {
    errors.push({ field: "name", message: "a theme needs a name to appear in the list" });
  }

  const mode = input.mode;
  if (mode !== "dark" && mode !== "light") {
    errors.push({
      field: "mode",
      message: `expected "dark" or "light", got ${describe(mode)}. inferMode() can guess it from a background.`,
    });
  }

  const tier = input.tier;
  if (tier !== "A" && tier !== "B" && tier !== "C") {
    errors.push({ field: "tier", message: `expected "A", "B" or "C", got ${describe(tier)}` });
  }

  const source = input.source;
  const SOURCES: ThemeSource[] = ["builtin", "custom", "omarchy", "import"];
  if (typeof source !== "string" || !SOURCES.includes(source as ThemeSource)) {
    errors.push({
      field: "source",
      message: `expected one of ${SOURCES.join(", ")}, got ${describe(source)}`,
    });
  }

  // Brand constants, wherever they were written. Checked before the tier split
  // so the message is the same whether they landed in tokens or at the root.
  for (const brand of BRAND_TOKENS) {
    const inTokens = isRecord(input.tokens) && brand in input.tokens;
    const atRoot = brand in input;
    if (inTokens || atRoot) {
      errors.push({
        field: inTokens ? `tokens.${brand}` : brand,
        message: `${brand} is aria.fm's brand and is not themeable. Turn on "use the theme's accent" in Appearance to let a palette drive it.`,
      });
    }
  }

  let tokens: Record<ThemeToken, string> | undefined;
  let anchors: ThemeAnchors | undefined;

  if (tier === "A") {
    if (!isRecord(input.tokens)) {
      errors.push({
        field: "tokens",
        message: `tier A specifies every token, so tokens is required; got ${describe(input.tokens)}`,
      });
    } else {
      const out = {} as Record<ThemeToken, string>;
      for (const t of THEME_TOKENS) {
        const v = checkColour(input.tokens[t], `tokens.${t}`, errors);
        if (v) out[t] = v;
      }
      for (const key of Object.keys(input.tokens)) {
        if (!THEME_TOKENS.includes(key as ThemeToken) && !isBrandToken(key)) {
          errors.push({ field: `tokens.${key}`, message: "not a token aria.fm has" });
        }
      }
      tokens = out;
    }
  } else if (tier === "B" || tier === "C") {
    if (!isRecord(input.anchors)) {
      errors.push({
        field: "anchors",
        message: `tier ${tier} derives the palette from anchors, so anchors is required; got ${describe(input.anchors)}`,
      });
    } else {
      const bg = checkColour(input.anchors.background, "anchors.background", errors);
      const fg = checkColour(input.anchors.foreground, "anchors.foreground", errors);
      const a: Partial<ThemeAnchors> = {};
      if (input.anchors.destructive !== undefined)
        a.destructive = checkColour(input.anchors.destructive, "anchors.destructive", errors);
      if (input.anchors.warning !== undefined)
        a.warning = checkColour(input.anchors.warning, "anchors.warning", errors);
      if (bg && fg) anchors = { background: bg, foreground: fg, ...a };
    }
    if (isRecord(input.tokens)) {
      errors.push({
        field: "tokens",
        message: `tier ${tier} derives its tokens; move them to anchors or declare tier A`,
      });
    }
  }

  let accent: string | undefined;
  if (input.accent !== undefined) {
    accent = checkColour(input.accent, "accent", errors);
  }

  const author = typeof input.author === "string" ? input.author : undefined;

  if (errors.length) return { ok: false, errors };

  return {
    ok: true,
    doc: {
      schema: SCHEMA_VERSION,
      slug,
      name,
      author,
      mode: mode as ThemeMode,
      tier: tier as ThemeTier,
      source: source as ThemeSource,
      tokens,
      anchors,
      accent,
    },
  };
}
