// Turning the stored ui.theme string into something to apply (aria.fm-dxxs).
//
// One self-describing value:
//
//   "aria"              the native palette — globals.css's own, not derived
//   "builtin:<slug>"    a shipped theme
//   "custom:<slug>"     a user's theme, from <config>/aria.fm/themes/
//   "omarchy"           follow the desktop (Linux, aria.fm-q6ub)
//
// Nothing here throws and nothing falls back in silence. A reference that
// cannot be resolved returns the native palette AND says why, because the
// alternative is a user who picked a theme, got aria.fm's, and has nothing to
// read. That happens for real: a settings file written by a newer build,
// a custom theme file deleted from under the preference, or omarchy selected
// on a machine that no longer has it.

import type { ThemeApplication } from "./apply";
import { CATALOG } from "./catalog";
import { BRAND_PRIMARY, derive } from "./derive";
import type { ThemeDocument } from "./schema";

export const NATIVE_THEME = "aria";

export interface Resolution {
  application: ThemeApplication;
  /** The theme actually in use, which may not be the one asked for. */
  resolved: string;
  /** Set only when `resolved` differs from the reference. Shown to the user. */
  fallbackReason?: string;
}

export interface ResolveContext {
  /** Parsed custom themes, by slug. */
  custom?: ReadonlyMap<string, ThemeDocument>;
  /** The live omarchy palette, once aria.fm-q6ub supplies one. */
  omarchy?: ThemeDocument;
}

const native = (resolved: string, fallbackReason?: string): Resolution => ({
  application: { kind: "native" },
  resolved,
  fallbackReason,
});

function fromDocument(doc: ThemeDocument, ref: string): Resolution {
  const { tokens, warnings } = derive(doc);
  if (warnings.length) {
    // derive() could not place every token. Rendering it anyway would show a
    // palette with a hole in it and no explanation.
    return native(
      NATIVE_THEME,
      `${doc.name} could not be rendered: ${warnings[0].message}`,
    );
  }
  return { application: { kind: "tokens", tokens, mode: doc.mode }, resolved: ref };
}

export function resolveTheme(
  ref: string | undefined,
  ctx: ResolveContext = {},
): Resolution {
  if (!ref || ref === NATIVE_THEME) return native(NATIVE_THEME);

  if (ref === "omarchy") {
    if (!ctx.omarchy) {
      return native(
        NATIVE_THEME,
        "Omarchy is selected but no desktop theme was found. Using aria.fm's palette.",
      );
    }
    return fromDocument(ctx.omarchy, ref);
  }

  const colon = ref.indexOf(":");
  const provider = colon === -1 ? "" : ref.slice(0, colon);
  const slug = colon === -1 ? "" : ref.slice(colon + 1);

  if (provider === "builtin") {
    const entry = CATALOG.find((e) => e.doc.slug === slug);
    if (!entry) {
      return native(
        NATIVE_THEME,
        `This build has no built-in theme called "${slug}". Using aria.fm's palette.`,
      );
    }
    return fromDocument(entry.doc, ref);
  }

  if (provider === "custom") {
    const doc = ctx.custom?.get(slug);
    if (!doc) {
      return native(
        NATIVE_THEME,
        `Your theme "${slug}" is no longer on disk. Using aria.fm's palette.`,
      );
    }
    return fromDocument(doc, ref);
  }

  return native(NATIVE_THEME, `"${ref}" is not a theme aria.fm understands.`);
}

/**
 * Everything a preview tile needs to look like a tiny aria.fm.
 *
 * NOT the surface ramp as a row of cells (aria.fm-gqjo). Four of those five
 * sit between 1.098 and 1.348 contrast of the ground by design — aria.fm's
 * surfaces are meant to be nearly invisible — so a legend of them is the same
 * five dark squares on every theme, and Catppuccin, Nord and Dracula become
 * indistinguishable. What separates palettes at a glance is the ground, the
 * TEXT on it, and the accent.
 */
export interface ThemePreview {
  background: string;
  /** The sidebar/card block. */
  card: string;
  secondary: string;
  border: string;
  foreground: string;
  mutedForeground: string;
  /** Always the brand rose — it is in every theme, which is the point. */
  primary: string;
}

export interface ThemeChoice {
  ref: string;
  name: string;
  mode: "dark" | "light";
  preview: ThemePreview;
}

/** Every theme the picker should offer, in display order. */
export function themeChoices(ctx: ResolveContext = {}): ThemeChoice[] {
  const rows: ThemeChoice[] = [
    {
      ref: NATIVE_THEME,
      name: "aria.fm",
      mode: "dark",
      // The native palette is globals.css's, not derive()'s, so it is named
      // here rather than computed — same reason resolveTheme returns "native".
      preview: {
        background: "#000000",
        card: "#0f0f0f",
        secondary: "#171717",
        border: "#242424",
        foreground: "#fafafa",
        mutedForeground: "#999999",
        primary: BRAND_PRIMARY,
      },
    },
  ];

  for (const e of CATALOG) {
    rows.push({ ref: `builtin:${e.doc.slug}`, name: e.doc.name, mode: e.doc.mode, preview: previewFor(e.doc) });
  }
  for (const [slug, doc] of ctx.custom ?? []) {
    rows.push({ ref: `custom:${slug}`, name: doc.name, mode: doc.mode, preview: previewFor(doc) });
  }
  // Only when a desktop theme was actually detected, and never selected for
  // anyone: opting out is free because it is opting IN (docs/theming.md).
  if (ctx.omarchy) {
    rows.push({
      ref: "omarchy",
      name: `Omarchy: ${ctx.omarchy.name}`,
      mode: ctx.omarchy.mode,
      preview: previewFor(ctx.omarchy),
    });
  }
  return rows;
}

function previewFor(doc: ThemeDocument): ThemePreview {
  const { tokens } = derive(doc);
  return {
    background: tokens.background,
    card: tokens.card,
    secondary: tokens.secondary,
    border: tokens.border,
    foreground: tokens.foreground,
    mutedForeground: tokens["muted-foreground"],
    primary: BRAND_PRIMARY,
  };
}
