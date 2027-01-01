<!-- Generated from internal/theme/themecatalog.go. Do not edit by hand:
     go test ./internal/theme -run TestThemeCreditsAreCurrent -update-credits -->

# Theme credits

aria.fm's built-in themes take a **palette and a name** from the projects
below. It hand-authors its own token sets rather than vendoring anyone's theme
files, and color values are not copyrightable in the first place — these
licenses cover the theme *files* and the *names*, which is what this notice is
for.

Each entry records the exact upstream file and field the anchors were read
from, so any value here can be checked against its source rather than taken on
trust. Every upstream is MIT, or the MIT/X11 wording of it.

### Catppuccin Mocha

- **Upstream:** `catppuccin/catppuccin`
- **License:** MIT
- **Anchors read from:** catppuccin/palette palette.json — mocha base, text, blue
- **Values:** background `#1e1e2e`, foreground `#cdd6f4`, accent `#89b4fa`

### Tokyo Night

- **Upstream:** `tokyo-night/tokyo-night-vscode-theme`
- **License:** MIT
- **Anchors read from:** omarchy themes/tokyo-night/colors.toml — background, foreground, accent
- **Values:** background `#1a1b26`, foreground `#a9b1d6`, accent `#7aa2f7`
- **Note:** The org moved; the popular nvim port folke/tokyonight.nvim is Apache-2.0, not MIT.

### Nord

- **Upstream:** `nordtheme/nord`
- **License:** MIT
- **Anchors read from:** omarchy themes/nord/colors.toml — nord0, nord4, nord9
- **Values:** background `#2e3440`, foreground `#d8dee9`, accent `#81a1c1`

### Dracula

- **Upstream:** `dracula/dracula-theme`
- **License:** MIT
- **Anchors read from:** dracula/dracula-theme README colour table — Background, Foreground, Purple
- **Values:** background `#282a36`, foreground `#f8f8f2`, accent `#bd93f9`
- **Note:** Free palette only. Never ship a PRO variant or use the name.

### Gruvbox Dark

- **Upstream:** `morhetz/gruvbox`
- **License:** MIT/X11
- **Anchors read from:** morhetz/gruvbox colors/gruvbox.vim — dark0, light1, bright_blue
- **Values:** background `#282828`, foreground `#ebdbb2`, accent `#83a598`
- **Note:** Declares MIT/X11 in its README and ships no LICENSE file. omarchy's rendition uses gruvbox-material's foreground (#d4be98); this is morhetz's own (#ebdbb2).

### Rosé Pine

- **Upstream:** `rose-pine/neovim`
- **License:** MIT
- **Anchors read from:** rose-pine/neovim lua/rose-pine/palette.lua — main base, text, foam
- **Values:** background `#191724`, foreground `#e0def4`, accent `#9ccfd8`
- **Note:** The dark variant. Dawn is light and waits on aria.fm-4vgw.

### Everforest

- **Upstream:** `sainnhe/everforest`
- **License:** MIT
- **Anchors read from:** omarchy themes/everforest/colors.toml — background, foreground, accent
- **Values:** background `#2d353b`, foreground `#d3c6aa`, accent `#7fbbb3`

### Kanagawa

- **Upstream:** `rebelot/kanagawa.nvim`
- **License:** MIT
- **Anchors read from:** omarchy themes/kanagawa/colors.toml — background, foreground; crystalBlue for accent
- **Values:** background `#1f1f28`, foreground `#dcd7ba`, accent `#7e9cd8`
- **Note:** Its terminal accent is its foreground, a near-neutral beige. Only matters under aria.fm-8tg5.1.

### Solarized Dark

- **Upstream:** `altercation/solarized`
- **License:** MIT
- **Anchors read from:** altercation/solarized README — base03, base1, blue
- **Values:** background `#002b36`, foreground `#93a1a1`, accent `#268bd2`
- **Note:** base1, not base0. Solarized is low-contrast by design: its dark body text (base0 #839496) is 4.75 against base03, which clears AA on the bare ground but only 4.33 against aria.fm's card, 1.098 above it. base1 is Solarized's own emphasised-content colour and reaches 5.11. The validator caught this on the catalog's first run; the bar did not move.

### One Dark

- **Upstream:** `atom/one-dark-syntax`
- **License:** MIT
- **Anchors read from:** atom/one-dark-syntax styles/colors.less — @syntax-bg hsl(220,13%,18%), @mono-1 hsl(220,14%,71%)
- **Values:** background `#282c34`, foreground `#abb2bf`, accent `#61afef`

### Catppuccin Latte

- **Upstream:** `catppuccin/catppuccin`
- **License:** MIT
- **Anchors read from:** catppuccin/palette palette.json — latte base, text, blue
- **Values:** background `#eff1f5`, foreground `#4c4f69`, accent `#1e66f5`

### Tokyo Night Light

- **Upstream:** `tokyo-night/tokyo-night-vscode-theme`
- **License:** MIT
- **Anchors read from:** tokyo-night/tokyo-night-vscode-theme themes/tokyo-night-light-color-theme.json — editor.background, editor.foreground, textLink.foreground
- **Values:** background `#e6e7ed`, foreground `#343b59`, accent `#2959aa`
- **Note:** Upstream names it Tokyo Night Light; the folke port's Day variant is Apache-2.0, not MIT.

### Gruvbox Light

- **Upstream:** `morhetz/gruvbox`
- **License:** MIT/X11
- **Anchors read from:** morhetz/gruvbox colors/gruvbox.vim — light0 (medium), dark1, faded_blue
- **Values:** background `#fbf1c7`, foreground `#3c3836`, accent `#076678`

### Rosé Pine Dawn

- **Upstream:** `rose-pine/neovim`
- **License:** MIT
- **Anchors read from:** rose-pine/neovim lua/rose-pine/palette.lua — dawn base, text, foam
- **Values:** background `#faf4ed`, foreground `#464261`, accent `#56949f`

### Everforest Light

- **Upstream:** `sainnhe/everforest`
- **License:** MIT
- **Anchors read from:** sainnhe/everforest autoload/everforest.vim — light palette, hard bg0, fg, blue
- **Values:** background `#fffbef`, foreground `#5c6a72`, accent `#3a94c5`
- **Note:** The hard contrast's ground, not the medium one: medium's bg0 is #fdf6e3, Solarized Light's base3 exactly, and the two tiles would be twins. The light fg is the same for all three contrasts.

### Solarized Light

- **Upstream:** `altercation/solarized`
- **License:** MIT
- **Anchors read from:** altercation/solarized README — base3, base01, blue
- **Values:** background `#fdf6e3`, foreground `#586e75`, accent `#268bd2`
- **Note:** base01, not base00, for the same reason as the dark variant's base1: base00 (#657b83) on base3 does not clear AA against aria.fm's card. base01 is Solarized's own emphasized-content color on a light ground.

### One Light

- **Upstream:** `atom/one-light-syntax`
- **License:** MIT
- **Anchors read from:** atom/atom packages/one-light-syntax/styles/colors.less — @syntax-bg hsl(230,1%,98%), @mono-1 hsl(230,8%,24%), @hue-2 hsl(221,87%,60%)
- **Values:** background `#fafafa`, foreground `#383a42`, accent `#4078f2`

## Not shipped, and why

- **Monokai** — the classic palette is unencumbered, but the name carries the
  Monokai Pro trademark.
- **Light variants of Nord, Dracula and Kanagawa** — they have no official
  light sibling, and aria.fm does not invent one. The other seven ship theirs
  (aria.fm-4nmh).
