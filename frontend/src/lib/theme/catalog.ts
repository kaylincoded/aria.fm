// The built-in themes (aria.fm-homx).
//
// TIER B, NOT TIER A — a reversal from the plan, made on measurement.
//
// The plan said every built-in would author all 24 tokens by hand so that,
// for example, Catppuccin's own surface0..2 were used rather than synthesised.
// Measured against Catppuccin's own base, that ramp is:
//
//     surface0  1.305     aria.fm's card          1.098
//     surface1  1.798     aria.fm's secondary     1.171
//     surface2  2.457     aria.fm's border        1.348
//     overlay0  3.358     aria.fm's border-hover  2.274
//
// Catppuccin's surfaces are built for an editor, where panels are meant to
// read as separate objects. aria.fm's are built to almost disappear. Shipping
// Catppuccin's ramp does not give you Catppuccin — it gives you a
// differently-proportioned aria.fm, and the proportions are aria.fm's design
// rather than the palette's to set.
//
// So a built-in supplies what is genuinely the theme's: its ground, its text,
// and its accent (kept, inert, for aria.fm-8tg5.1). derive() supplies the
// relationships, which are aria.fm's. Tier A stays in the schema for anyone
// who wants total control over their own theme.
//
// One thing the measurement did endorse: Catppuccin's subtext0 sits 7.367
// from its base and aria.fm's muted-foreground target is 7.370936. Two
// designers arrived at the same place independently.
//
// Every anchor below is sourced, not recalled. `sourcedFrom` says exactly
// where each pair came from, and docs/THEME-CREDITS.md is generated from it.

import type { ThemeDocument } from "./schema";

export interface CatalogEntry {
  doc: ThemeDocument;
  /** Upstream project, for attribution. */
  upstream: string;
  /** SPDX identifier, verified against the repo. */
  license: string;
  /** The exact file and field the anchors were read from. */
  sourcedFrom: string;
  /** Why this one is in the list, one line, shown nowhere — for the reader here. */
  note?: string;
}

const entry = (
  slug: string,
  name: string,
  background: string,
  foreground: string,
  accent: string,
  upstream: string,
  license: string,
  sourcedFrom: string,
  note?: string,
): CatalogEntry => ({
  doc: {
    schema: 1,
    slug,
    name,
    mode: "dark",
    tier: "B",
    source: "builtin",
    anchors: { background, foreground },
    accent,
  },
  upstream,
  license,
  sourcedFrom,
  note,
});

export const CATALOG: readonly CatalogEntry[] = [
  entry(
    "catppuccin-mocha",
    "Catppuccin Mocha",
    "#1e1e2e",
    "#cdd6f4",
    "#89b4fa",
    "catppuccin/catppuccin",
    "MIT",
    "catppuccin/palette palette.json — mocha base, text, blue",
  ),
  entry(
    "tokyo-night",
    "Tokyo Night",
    "#1a1b26",
    "#a9b1d6",
    "#7aa2f7",
    "tokyo-night/tokyo-night-vscode-theme",
    "MIT",
    "omarchy themes/tokyo-night/colors.toml — background, foreground, accent",
    "The org moved; the popular nvim port folke/tokyonight.nvim is Apache-2.0, not MIT.",
  ),
  entry(
    "nord",
    "Nord",
    "#2e3440",
    "#d8dee9",
    "#81a1c1",
    "nordtheme/nord",
    "MIT",
    "omarchy themes/nord/colors.toml — nord0, nord4, nord9",
  ),
  entry(
    "dracula",
    "Dracula",
    "#282a36",
    "#f8f8f2",
    "#bd93f9",
    "dracula/dracula-theme",
    "MIT",
    "dracula/dracula-theme README colour table — Background, Foreground, Purple",
    "Free palette only. Never ship a PRO variant or use the name.",
  ),
  entry(
    "gruvbox-dark",
    "Gruvbox Dark",
    "#282828",
    "#ebdbb2",
    "#83a598",
    "morhetz/gruvbox",
    "MIT/X11",
    "morhetz/gruvbox colors/gruvbox.vim — dark0, light1, bright_blue",
    "Declares MIT/X11 in its README and ships no LICENSE file. omarchy's rendition uses gruvbox-material's foreground (#d4be98); this is morhetz's own (#ebdbb2).",
  ),
  entry(
    "rose-pine",
    "Rosé Pine",
    "#191724",
    "#e0def4",
    "#9ccfd8",
    "rose-pine/neovim",
    "MIT",
    "rose-pine/neovim lua/rose-pine/palette.lua — main base, text, foam",
    "The dark variant. Dawn is light and waits on aria.fm-4vgw.",
  ),
  entry(
    "everforest",
    "Everforest",
    "#2d353b",
    "#d3c6aa",
    "#7fbbb3",
    "sainnhe/everforest",
    "MIT",
    "omarchy themes/everforest/colors.toml — background, foreground, accent",
  ),
  entry(
    "kanagawa",
    "Kanagawa",
    "#1f1f28",
    "#dcd7ba",
    "#7e9cd8",
    "rebelot/kanagawa.nvim",
    "MIT",
    "omarchy themes/kanagawa/colors.toml — background, foreground; crystalBlue for accent",
    "Its terminal accent is its foreground, a near-neutral beige. Only matters under aria.fm-8tg5.1.",
  ),
  entry(
    "solarized-dark",
    "Solarized Dark",
    "#002b36",
    "#93a1a1",
    "#268bd2",
    "altercation/solarized",
    "MIT",
    "altercation/solarized README — base03, base1, blue",
    "base1, not base0. Solarized is low-contrast by design: its dark body text (base0 #839496) is 4.75 against base03, which clears AA on the bare ground but only 4.33 against aria.fm's card, 1.098 above it. base1 is Solarized's own emphasised-content colour and reaches 5.11. The validator caught this on the catalog's first run; the bar did not move.",
  ),
  entry(
    "one-dark",
    "One Dark",
    "#282c34",
    "#abb2bf",
    "#61afef",
    "atom/one-dark-syntax",
    "MIT",
    "atom/one-dark-syntax styles/colors.less — @syntax-bg hsl(220,13%,18%), @mono-1 hsl(220,14%,71%)",
  ),
];

export function catalogEntry(slug: string): CatalogEntry | undefined {
  return CATALOG.find((e) => e.doc.slug === slug);
}
