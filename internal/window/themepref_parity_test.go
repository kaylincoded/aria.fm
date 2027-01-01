package window

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"

	"aria.fm/internal/theme"
)

// Parity with lib/theme/preference.test.ts (aria.fm-dxxs, aria.fm-cb0f.8):
// every fallback carries a reason, never happens silently.

// themeParityCustom is preference.test.ts's custom(slug, name, bg).
func themeParityCustom(slug, name, bg string) theme.ThemeDoc {
	return theme.ThemeDoc{
		Schema: 1, Slug: slug, Name: name, Mode: "dark", Tier: "B", Source: "custom",
		Anchors: theme.ThemeAnchors{Background: bg, Foreground: "#e8e8ef"},
	}
}

func themeParityCustomCtx(docs ...theme.ThemeDoc) resolveContext {
	ctx := resolveContext{custom: map[string]theme.ThemeDoc{}}
	for _, d := range docs {
		ctx.custom[d.Slug] = d
	}
	return ctx
}

// themeColorRGB reads a ui.Color back into the engine's sRGB.
func themeColorRGB(c s.Color) theme.RGB {
	return theme.RGB{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255}
}

// resolveTheme

// it("treats the native palette as an absence of overrides")
//
// The TS also passes undefined; a Go string has no undefined, so "" is it.
func TestResolveTreatsTheNativePaletteAsAnAbsenceOfOverrides(t *testing.T) {
	for _, ref := range []string{"aria", ""} {
		r := resolveTheme(ref, resolveContext{})
		if !r.application.native || r.resolved != nativeTheme || r.fallbackReason != "" {
			t.Errorf("%q resolved to native=%v %q, reason %q", ref, r.application.native, r.resolved, r.fallbackReason)
		}
	}
}

// it("resolves every built-in")
func TestResolveResolvesEveryBuiltIn(t *testing.T) {
	for _, e := range theme.Catalog {
		r := resolveTheme("builtin:"+e.Doc.Slug, resolveContext{})
		if r.fallbackReason != "" {
			t.Errorf("%s: %s", e.Doc.Name, r.fallbackReason)
		}
		if r.application.native {
			t.Errorf("%s resolved to the native palette", e.Doc.Name)
			continue
		}
		if r.application.k.Background != s.Hex(e.Doc.Anchors.Background) {
			t.Errorf("%s background %v, want %s", e.Doc.Name, r.application.k.Background, e.Doc.Anchors.Background)
		}
		if r.application.mode != e.Doc.Mode {
			t.Errorf("%s mode %s", e.Doc.Name, r.application.mode)
		}
	}
}

// it("resolves a custom theme from the map it is given")
func TestResolveResolvesACustomThemeFromTheMap(t *testing.T) {
	r := resolveTheme("custom:mine", themeParityCustomCtx(themeParityCustom("mine", "Mine", "#0a0a12")))
	if r.fallbackReason != "" {
		t.Errorf("fell back: %s", r.fallbackReason)
	}
	if r.application.native {
		t.Fatal("expected tokens")
	}
	if r.application.k.Background != s.Hex("#0a0a12") {
		t.Errorf("background %v", r.application.k.Background)
	}
}

// every fallback says why

func themeParityFallsBack(t *testing.T, ref string, ctx resolveContext, says string) resolution {
	t.Helper()
	r := resolveTheme(ref, ctx)
	if !strings.Contains(r.fallbackReason, says) {
		t.Errorf("%s said %q, want it to mention %q", ref, r.fallbackReason, says)
	}
	return r
}

// it("when a built-in slug is unknown to this build")
func TestResolveFallbackWhenABuiltInSlugIsUnknown(t *testing.T) {
	r := themeParityFallsBack(t, "builtin:some-future-theme", resolveContext{}, `no built-in theme called "some-future-theme"`)
	if !r.application.native {
		t.Error("did not fall back to the native palette")
	}
}

// it("when a custom theme has been deleted")
func TestResolveFallbackWhenACustomThemeHasBeenDeleted(t *testing.T) {
	themeParityFallsBack(t, "custom:gone", themeParityCustomCtx(), "no longer on disk")
}

// it("when omarchy is selected but not present")
func TestResolveFallbackWhenOmarchyIsNotPresent(t *testing.T) {
	themeParityFallsBack(t, "omarchy", resolveContext{}, "no desktop theme was found")
}

// it("when the reference is nonsense")
func TestResolveFallbackWhenTheReferenceIsNonsense(t *testing.T) {
	themeParityFallsBack(t, "wallpaper:blue", resolveContext{}, "not a theme aria.fm understands")
}

// it("when the palette resolves but cannot be rendered")
func TestResolveFallbackWhenThePaletteCannotBeRendered(t *testing.T) {
	r := themeParityFallsBack(t, "custom:grey", themeParityCustomCtx(themeParityCustom("grey", "Grey", "#7f7f7f")), "could not be rendered")
	if !r.application.native {
		t.Error("did not fall back to the native palette")
	}
}

// themeChoices

// it("puts aria.fm first and offers every built-in"), the light ones apart,
// which are held back (aria.fm-8tg5.3).
func TestThemeChoicesPutsAriaFirstAndOffersTheBuiltIns(t *testing.T) {
	rows := themeChoices(resolveContext{})
	if rows[0].ref != "aria" {
		t.Errorf("first is %s", rows[0].ref)
	}
	// Ours are two since aria.fm (light) (aria.fm-kw5t.7).
	if rows[1].ref != "aria-light" || rows[1].name != "aria.fm" || rows[1].mode != "light" {
		t.Errorf("second is %s, %q, %s", rows[1].ref, rows[1].name, rows[1].mode)
	}
	offered := map[string]bool{}
	for _, r := range rows[2:] {
		offered[r.ref] = true
	}
	for _, e := range theme.Catalog {
		if ref := "builtin:" + e.Doc.Slug; offered[ref] != (e.Doc.Mode == "dark") {
			t.Errorf("%s (%s) offered: %v", ref, e.Doc.Mode, offered[ref])
		}
	}
	if len(rows) != 12 {
		t.Errorf("%d rows, want ours and the ten dark ones", len(rows))
	}
}

// it("does not offer omarchy unless a desktop theme was detected")
func TestThemeChoicesOffersOmarchyOnlyWhenDetected(t *testing.T) {
	for _, r := range themeChoices(resolveContext{}) {
		if r.ref == "omarchy" {
			t.Error("omarchy offered with none detected")
		}
	}
	kanso := themeParityCustom("kanso", "Kanso", "#090e13")
	var found bool
	for _, r := range themeChoices(resolveContext{omarchy: &kanso}) {
		if r.ref == "omarchy" {
			found = true
			if r.name != "Omarchy: Kanso" {
				t.Errorf("named %q", r.name)
			}
		}
	}
	if !found {
		t.Error("omarchy not offered when detected")
	}
}

// it("lists custom themes after the built-ins")
func TestThemeChoicesListsCustomThemesAfterTheBuiltIns(t *testing.T) {
	rows := themeChoices(themeParityCustomCtx(themeParityCustom("mine", "Mine", "#101014")))
	if last := rows[len(rows)-1].ref; last != "custom:mine" {
		t.Errorf("last is %s", last)
	}
}

// it("gives every tile enough contrast to actually show a palette")
func TestThemeChoicesGivesEveryTileEnoughContrast(t *testing.T) {
	for _, row := range themeChoices(themeParityCustomCtx(themeParityCustom("mine", "Mine", "#101014"))) {
		p := row.preview
		// The TS matches each value against #rrggbb; a ui.Color always is
		// one, so what is checked is that every field was set (opaque).
		for k, v := range map[string]s.Color{
			"background": p.background, "card": p.card, "secondary": p.secondary, "border": p.border,
			"foreground": p.foreground, "mutedForeground": p.mutedForeground, "primary": p.primary,
		} {
			if v.A != 255 {
				t.Errorf("%s.%s is unset", row.name, k)
			}
		}
		// The brand's rose in every tile, a notch deeper in aria.fm
		// (light)'s, as the theme wears it (aria.fm-kw5t.7).
		rose := s.Hex("#eb4763")
		if row.ref == nativeLightTheme {
			rose = theme.AriaLightTokens.Primary
		}
		if p.primary != rose {
			t.Errorf("%s primary %v", row.name, p.primary)
		}
		if c := theme.Contrast(themeColorRGB(p.foreground), themeColorRGB(p.background)); c < theme.AAText {
			t.Errorf("%s: the tile's text on its ground is %.2f:1", row.name, c)
		}
	}
}

// it("gives the themes visibly different grounds")
func TestThemeChoicesGivesTheThemesDifferentGrounds(t *testing.T) {
	seen := map[s.Color]string{}
	for _, row := range themeChoices(resolveContext{}) {
		if other, ok := seen[row.preview.background]; ok {
			t.Errorf("%s and %s share a ground", row.name, other)
		}
		seen[row.preview.background] = row.name
	}
}

// it("every offered row resolves without falling back")
func TestThemeChoicesEveryOfferedRowResolves(t *testing.T) {
	ctx := themeParityCustomCtx(themeParityCustom("mine", "Mine", "#101014"))
	for _, row := range themeChoices(ctx) {
		if r := resolveTheme(row.ref, ctx); r.fallbackReason != "" {
			t.Errorf("%s: %s", row.name, r.fallbackReason)
		}
	}
}
