package window

import (
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/settings"
	"aria.fm/internal/theme"
)

// Turning the stored ui.theme string into something to apply
// (lib/theme/preference.ts, aria.fm-dxxs).
//
// One self-describing value:
//
//	"aria"              the native palette — globals.css's own, not derived
//	"aria-light"        our own light palette, aria.fm (light) (aria.fm-kw5t.7)
//	"builtin:<slug>"    a shipped theme
//	"custom:<slug>"     a user's theme, from <config>/aria.fm/themes/
//	"omarchy"           follow the desktop (Linux, aria.fm-q6ub)
//
// Nothing here fails silently: an unresolvable reference (a newer build's
// setting, a deleted custom theme, omarchy gone) returns the native palette
// AND says why.

const (
	nativeTheme      = "aria"
	nativeLightTheme = "aria-light"
)

// themeApplication is what a caller wants applied: a theme's palette. native
// says it is one of aria.fm's own two, which are the ones that wear color
// from the cover (aria.fm-kw5t.7).
type themeApplication struct {
	native bool
	k      theme.Tokens
	mode   string // "dark" | "light"
}

type resolution struct {
	application themeApplication
	// resolved is the theme actually in use, which may not be the one
	// asked for; fallbackReason is set only when the two differ, and is
	// shown to the user.
	resolved       string
	fallbackReason string
}

// resolveContext is what a build can offer past the catalog: the parsed
// custom themes by slug, and the live Omarchy palette.
type resolveContext struct {
	custom  map[string]theme.ThemeDoc
	omarchy *theme.ThemeDoc
}

func nativeResolution(resolved, fallbackReason string) resolution {
	return resolution{
		application:    themeApplication{native: true, k: theme.AriaTokens, mode: "dark"},
		resolved:       resolved,
		fallbackReason: fallbackReason,
	}
}

func fromDocument(doc theme.ThemeDoc, ref string) resolution {
	derived, warnings, err := theme.Derive(doc)
	if err != nil {
		return nativeResolution(nativeTheme, doc.Name+" could not be rendered: "+err.Error())
	}
	if len(warnings) > 0 {
		// derive could not place every token; don't render a palette with a
		// hole in it.
		return nativeResolution(nativeTheme, doc.Name+" could not be rendered: "+warnings[0].Message)
	}
	k, err := theme.PaletteFrom(derived)
	if err != nil {
		return nativeResolution(nativeTheme, doc.Name+" could not be rendered: "+err.Error())
	}
	return resolution{application: themeApplication{k: k, mode: doc.Mode}, resolved: ref}
}

func resolveTheme(ref string, ctx resolveContext) resolution {
	if ref == "" || ref == nativeTheme {
		return nativeResolution(nativeTheme, "")
	}
	if ref == nativeLightTheme {
		return resolution{application: themeApplication{native: true, k: theme.AriaLightTokens, mode: "light"}, resolved: ref}
	}
	if ref == "omarchy" {
		if ctx.omarchy == nil {
			return nativeResolution(nativeTheme, "Omarchy is selected but no desktop theme was found. Using aria.fm's palette.")
		}
		return fromDocument(*ctx.omarchy, ref)
	}

	provider, slug, ok := strings.Cut(ref, ":")
	if !ok {
		provider, slug = "", ""
	}
	switch provider {
	case "builtin":
		entry, found := theme.CatalogBySlug(slug)
		if !found {
			return nativeResolution(nativeTheme, `This build has no built-in theme called "`+slug+`". Using aria.fm's palette.`)
		}
		return fromDocument(entry.Doc, ref)
	case "custom":
		doc, found := ctx.custom[slug]
		if !found {
			return nativeResolution(nativeTheme, `Your theme "`+slug+`" is no longer on disk. Using aria.fm's palette.`)
		}
		return fromDocument(doc, ref)
	}
	return nativeResolution(nativeTheme, `"`+ref+`" is not a theme aria.fm understands.`)
}

// themePreview is everything a preview tile needs to look like a tiny
// aria.fm.
//
// NOT the surface ramp as a row of cells (aria.fm-gqjo): the surfaces are
// nearly invisible by design, so every theme would look the same. What
// separates palettes is the ground, the text on it, and the accent.
type themePreview struct {
	background      style.Color
	card            style.Color
	secondary       style.Color
	border          style.Color
	foreground      style.Color
	mutedForeground style.Color
	// primary is always the brand rose — it is in every theme, which is
	// the point. aria.fm (light) wears it a notch deeper, and its tile too.
	primary style.Color
}

type themeChoice struct {
	ref     string
	name    string
	mode    string
	preview themePreview
}

// label is what the choice is called aloud. The two of ours share a name,
// told apart on screen by the badge, which a button's label does not read.
func (c themeChoice) label() string {
	if c.ref == nativeLightTheme {
		return c.name + ", light"
	}
	return c.name
}

// themeChoices is every theme the picker should offer, in display order:
// aria.fm's own two first, then the built-ins, then anything the user authored, then
// Omarchy only when a desktop theme was detected (docs/theming.md).
func themeChoices(ctx resolveContext) []themeChoice {
	rows := []themeChoice{{
		ref:  nativeTheme,
		name: "aria.fm",
		mode: "dark",
		// The native palette is globals.css's, not derive's, so it is
		// listed here rather than computed.
		preview: themePreview{
			background:      style.Hex("#000000"),
			card:            style.Hex("#0f0f0f"),
			secondary:       style.Hex("#171717"),
			border:          style.Hex("#242424"),
			foreground:      style.Hex("#fafafa"),
			mutedForeground: style.Hex("#999999"),
			primary:         style.Hex(theme.BrandPrimary),
		},
	}, {
		ref:  nativeLightTheme,
		name: "aria.fm",
		mode: "light",
		preview: themePreview{
			background:      theme.AriaLightTokens.Background,
			card:            theme.AriaLightTokens.Chrome,
			secondary:       theme.AriaLightTokens.Secondary,
			border:          theme.AriaLightTokens.Border,
			foreground:      theme.AriaLightTokens.Foreground,
			mutedForeground: theme.AriaLightTokens.MutedForeground,
			primary:         theme.AriaLightTokens.Primary,
		},
	}}
	for _, e := range theme.Catalog {
		if e.Held {
			continue
		}
		rows = append(rows, themeChoice{ref: "builtin:" + e.Doc.Slug, name: e.Doc.Name, mode: e.Doc.Mode, preview: previewFor(e.Doc)})
	}
	// Sorted, so the list does not reorder itself between reads.
	for _, slug := range slices.Sorted(maps.Keys(ctx.custom)) {
		doc := ctx.custom[slug]
		rows = append(rows, themeChoice{ref: "custom:" + slug, name: doc.Name, mode: doc.Mode, preview: previewFor(doc)})
	}
	// Only when a desktop theme was detected, and never selected by default
	// (docs/theming.md).
	if ctx.omarchy != nil {
		rows = append(rows, themeChoice{
			ref:     "omarchy",
			name:    "Omarchy: " + ctx.omarchy.Name,
			mode:    ctx.omarchy.Mode,
			preview: previewFor(*ctx.omarchy),
		})
	}
	return rows
}

func previewFor(doc theme.ThemeDoc) themePreview {
	derived, _, err := theme.Derive(doc)
	if err != nil {
		// A document the picker lists but derive refuses: show the ground
		// it claimed rather than a blank tile.
		return themePreview{background: style.Hex(doc.Anchors.Background), primary: style.Hex(theme.BrandPrimary)}
	}
	return themePreview{
		background:      style.Hex(derived["background"]),
		card:            style.Hex(derived["card"]),
		secondary:       style.Hex(derived["secondary"]),
		border:          style.Hex(derived["border"]),
		foreground:      style.Hex(derived["foreground"]),
		mutedForeground: style.Hex(derived["muted-foreground"]),
		primary:         style.Hex(theme.BrandPrimary),
	}
}

// themeEngine is the live side of the engine: what is selected, what a
// build can offer past the catalog, and the follower that runs while
// Omarchy is selected. It is featureState rather than a shell field, so a
// theme is one new file and no edit to the shared shell.
type themeEngine struct {
	// fade is a picked theme's cross-fade in flight, and fadeLoop the
	// frame loop that moves it (themefade.go).
	fade     *themeFade
	fadeLoop *ui.FrameLoop
	ref      string
	ctx      resolveContext
	mode     string
	// fallback is resolveTheme's reason, when the theme in use is not the
	// one stored. Appearance shows it rather than leaving the list looking
	// like nothing is selected.
	fallback string
	booted   bool
	// base is the theme's own palette, before color from the cover tints
	// it (covercolor.go): what the window wears with the feature off.
	base theme.Tokens
	// native is whether base is one of aria.fm's own palettes, which are
	// the ones color from the cover tints (aria.fm-kw5t.7).
	native bool
	// stopOmarchy ends the desktop follower; nil when it is not running.
	stopOmarchy chan struct{}
}

func (s *Shell) theme() *themeEngine {
	return featureState(s, "theme", func() *themeEngine {
		return &themeEngine{ref: nativeTheme, mode: "dark", base: theme.AriaTokens, native: true}
	})
}

// applyTheme resolves a reference and puts the palette on the window —
// derive's output replacing s.k, which lib/theme/apply.ts does by writing
// --color-* onto :root. The swap here is instant; a theme picked in
// Preferences cross-fades around it (fadeTheme, themefade.go).
//
// A fade in flight (a song's colors changing) is turned toward the new
// palette rather than left to land on the old one.
func (s *Shell) applyTheme(ref string) {
	to := s.themeTarget(ref)
	if f := s.theme().fade; f != nil {
		f.to = to
		return
	}
	s.k = to
}

// themeTarget resolves a reference, makes it the theme in use, and returns
// the palette the window should wear for it.
func (s *Shell) themeTarget(ref string) theme.Tokens {
	t := s.theme()
	r := resolveTheme(ref, t.ctx)
	t.ref, t.mode, t.fallback = ref, r.application.mode, r.fallbackReason
	t.base, t.native = r.application.k, r.application.native
	s.followDesktop(ref == "omarchy")
	return s.withCover(t.base)
}

// followDesktop starts or stops the Omarchy follower, which runs only
// while Omarchy is selected.
func (s *Shell) followDesktop(on bool) {
	t := s.theme()
	switch {
	case on && t.stopOmarchy == nil:
		stop := make(chan struct{})
		t.stopOmarchy = stop
		applied := ""
		if t.ctx.omarchy != nil {
			applied = omarchyKey(*t.ctx.omarchy)
		}
		go s.followOmarchy(stop, applied)
	case !on && t.stopOmarchy != nil:
		close(t.stopOmarchy)
		t.stopOmarchy = nil
	}
}

// bootTheme applies the stored theme once the settings have landed. The
// root calls it once, before anything reads the tokens and whoever is
// signed in, because the theme is the app's and not the modal's: the modal
// is only where it is chosen, and the stages wear it too. Until the
// settings land it follows the revision their load bumps, and applies the
// theme with the write that brings them (aria.fm-gt8g).
func (s *Shell) bootTheme() {
	t := s.theme()
	if t.booted {
		return
	}
	settingsLoad := func() (settings.Settings, bool) {
		cfg, done, _ := load(s, "settings", func(b Backend) (settings.Settings, error) {
			return b.GetSettings(), nil
		})
		return cfg, done
	}
	// Applied as the root is made, before anything reads the tokens, the
	// theme needs no revision to show it.
	mounting := true
	ui.Watch(s.when(func() bool {
		if t.booted {
			return true
		}
		_, done := settingsLoad()
		return done
	}), func(done, _ bool) {
		if !done || t.booted {
			return
		}
		cfg, _ := settingsLoad()
		s.bootThemeFrom(cfg)
		if !mounting {
			s.touch()
		}
	})
	mounting = false
}

// bootThemeFrom applies the stored theme from settings already in hand.
// The live shell calls it before the window exists, the settings being a
// read of memory, so the window is made on the theme's ground and the
// first frame wears it: a light theme opened on black for a moment while
// the settings were read beside the main thread (aria.fm-4vgw.1).
func (s *Shell) bootThemeFrom(cfg settings.Settings) {
	t := s.theme()
	if t.booted {
		return
	}
	t.booted = true
	if doc, ok := readOmarchy(); ok {
		t.ctx.omarchy = &doc
	}
	s.cover().off = cfg.UI.CoverColorOff
	s.applyTheme(cfg.UI.Theme)
}
