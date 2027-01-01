package theme

// The built-in themes (lib/theme/catalog.ts, aria.fm-homx).
//
// Built-ins are tier B: they supply ground, text and accent (the accent
// kept inert for aria.fm-8tg5.1), and derive supplies the surface ramp.
// Editor palettes' own surfaces are far more separated than aria.fm's
// (Catppuccin's surface0 is 1.305 against its base; aria.fm's card is
// 1.098), so shipping them would change the app's proportions rather than
// its palette.
//
// sourcedFrom records where each anchor came from; docs/THEME-CREDITS.md is
// generated from it.

type catalogEntry struct {
	Doc ThemeDoc
	// Upstream is the project, for attribution; license its SPDX
	// identifier, verified against the repo; sourcedFrom the exact file and
	// field the anchors were read from.
	Upstream    string
	License     string
	SourcedFrom string
	// Held keeps the theme out of the picker until the built-ins have been
	// gone through (aria.fm-8tg5.3). A setting that names it still works.
	Held bool
	// Note is why this one is in the list, one line, shown nowhere — for
	// the reader here.
	Note string
}

func catalogThemeEntry(slug, name, background, foreground, accent, upstream, license, sourcedFrom, note string) catalogEntry {
	return catalogModeEntry("dark", slug, name, background, foreground, accent, upstream, license, sourcedFrom, note)
}

// catalogLightEntry is a light built-in: one of the seven official light
// siblings of a dark one (aria.fm-4nmh). derive walks its ramp down from
// the ground; the validator holds it to the same floors.
func catalogLightEntry(slug, name, background, foreground, accent, upstream, license, sourcedFrom, note string) catalogEntry {
	e := catalogModeEntry("light", slug, name, background, foreground, accent, upstream, license, sourcedFrom, note)
	e.Held = true
	return e
}

func catalogModeEntry(mode, slug, name, background, foreground, accent, upstream, license, sourcedFrom, note string) catalogEntry {
	return catalogEntry{
		Doc: ThemeDoc{
			Schema:  SchemaVersion,
			Slug:    slug,
			Name:    name,
			Mode:    mode,
			Tier:    "B",
			Source:  "builtin",
			Anchors: ThemeAnchors{Background: background, Foreground: foreground},
			Accent:  accent,
		},
		Upstream: upstream, License: license, SourcedFrom: sourcedFrom, Note: note,
	}
}

var Catalog = []catalogEntry{
	catalogThemeEntry("catppuccin-mocha", "Catppuccin Mocha", "#1e1e2e", "#cdd6f4", "#89b4fa",
		"catppuccin/catppuccin", "MIT",
		"catppuccin/palette palette.json — mocha base, text, blue", ""),
	catalogThemeEntry("tokyo-night", "Tokyo Night", "#1a1b26", "#a9b1d6", "#7aa2f7",
		"tokyo-night/tokyo-night-vscode-theme", "MIT",
		"omarchy themes/tokyo-night/colors.toml — background, foreground, accent",
		"The org moved; the popular nvim port folke/tokyonight.nvim is Apache-2.0, not MIT."),
	catalogThemeEntry("nord", "Nord", "#2e3440", "#d8dee9", "#81a1c1",
		"nordtheme/nord", "MIT",
		"omarchy themes/nord/colors.toml — nord0, nord4, nord9", ""),
	catalogThemeEntry("dracula", "Dracula", "#282a36", "#f8f8f2", "#bd93f9",
		"dracula/dracula-theme", "MIT",
		"dracula/dracula-theme README colour table — Background, Foreground, Purple",
		"Free palette only. Never ship a PRO variant or use the name."),
	catalogThemeEntry("gruvbox-dark", "Gruvbox Dark", "#282828", "#ebdbb2", "#83a598",
		"morhetz/gruvbox", "MIT/X11",
		"morhetz/gruvbox colors/gruvbox.vim — dark0, light1, bright_blue",
		"Declares MIT/X11 in its README and ships no LICENSE file. omarchy's rendition uses gruvbox-material's foreground (#d4be98); this is morhetz's own (#ebdbb2)."),
	catalogThemeEntry("rose-pine", "Rosé Pine", "#191724", "#e0def4", "#9ccfd8",
		"rose-pine/neovim", "MIT",
		"rose-pine/neovim lua/rose-pine/palette.lua — main base, text, foam",
		"The dark variant. Dawn is light and waits on aria.fm-4vgw."),
	catalogThemeEntry("everforest", "Everforest", "#2d353b", "#d3c6aa", "#7fbbb3",
		"sainnhe/everforest", "MIT",
		"omarchy themes/everforest/colors.toml — background, foreground, accent", ""),
	catalogThemeEntry("kanagawa", "Kanagawa", "#1f1f28", "#dcd7ba", "#7e9cd8",
		"rebelot/kanagawa.nvim", "MIT",
		"omarchy themes/kanagawa/colors.toml — background, foreground; crystalBlue for accent",
		"Its terminal accent is its foreground, a near-neutral beige. Only matters under aria.fm-8tg5.1."),
	catalogThemeEntry("solarized-dark", "Solarized Dark", "#002b36", "#93a1a1", "#268bd2",
		"altercation/solarized", "MIT",
		"altercation/solarized README — base03, base1, blue",
		"base1, not base0. Solarized is low-contrast by design: its dark body text (base0 #839496) is 4.75 against base03, which clears AA on the bare ground but only 4.33 against aria.fm's card, 1.098 above it. base1 is Solarized's own emphasised-content colour and reaches 5.11. The validator caught this on the catalog's first run; the bar did not move."),
	catalogThemeEntry("one-dark", "One Dark", "#282c34", "#abb2bf", "#61afef",
		"atom/one-dark-syntax", "MIT",
		"atom/one-dark-syntax styles/colors.less — @syntax-bg hsl(220,13%,18%), @mono-1 hsl(220,14%,71%)", ""),

	// The light siblings (aria.fm-4nmh), each read from its upstream's own
	// file. Nord, Dracula and Kanagawa have no official light variant, and
	// aria.fm does not invent one.
	catalogLightEntry("catppuccin-latte", "Catppuccin Latte", "#eff1f5", "#4c4f69", "#1e66f5",
		"catppuccin/catppuccin", "MIT",
		"catppuccin/palette palette.json — latte base, text, blue", ""),
	catalogLightEntry("tokyo-night-light", "Tokyo Night Light", "#e6e7ed", "#343b59", "#2959aa",
		"tokyo-night/tokyo-night-vscode-theme", "MIT",
		"tokyo-night/tokyo-night-vscode-theme themes/tokyo-night-light-color-theme.json — editor.background, editor.foreground, textLink.foreground",
		"Upstream names it Tokyo Night Light; the folke port's Day variant is Apache-2.0, not MIT."),
	catalogLightEntry("gruvbox-light", "Gruvbox Light", "#fbf1c7", "#3c3836", "#076678",
		"morhetz/gruvbox", "MIT/X11",
		"morhetz/gruvbox colors/gruvbox.vim — light0 (medium), dark1, faded_blue", ""),
	catalogLightEntry("rose-pine-dawn", "Rosé Pine Dawn", "#faf4ed", "#464261", "#56949f",
		"rose-pine/neovim", "MIT",
		"rose-pine/neovim lua/rose-pine/palette.lua — dawn base, text, foam", ""),
	catalogLightEntry("everforest-light", "Everforest Light", "#fffbef", "#5c6a72", "#3a94c5",
		"sainnhe/everforest", "MIT",
		"sainnhe/everforest autoload/everforest.vim — light palette, hard bg0, fg, blue",
		"The hard contrast's ground, not the medium one: medium's bg0 is #fdf6e3, Solarized Light's base3 exactly, and the two tiles would be twins. The light fg is the same for all three contrasts."),
	catalogLightEntry("solarized-light", "Solarized Light", "#fdf6e3", "#586e75", "#268bd2",
		"altercation/solarized", "MIT",
		"altercation/solarized README — base3, base01, blue",
		"base01, not base00, for the same reason as the dark variant's base1: base00 (#657b83) on base3 does not clear AA against aria.fm's card. base01 is Solarized's own emphasized-content color on a light ground."),
	catalogLightEntry("one-light", "One Light", "#fafafa", "#383a42", "#4078f2",
		"atom/one-light-syntax", "MIT",
		"atom/atom packages/one-light-syntax/styles/colors.less — @syntax-bg hsl(230,1%,98%), @mono-1 hsl(230,8%,24%), @hue-2 hsl(221,87%,60%)", ""),
}

func CatalogBySlug(slug string) (catalogEntry, bool) {
	for _, e := range Catalog {
		if e.Doc.Slug == slug {
			return e, true
		}
	}
	return catalogEntry{}, false
}
