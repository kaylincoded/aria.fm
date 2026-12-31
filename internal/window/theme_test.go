package window

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"

	"aria.fm/internal/theme"
)

// ariaDoc is aria.fm's own palette as a tier-B document — the
// self-reproduction case, not a theme the app ships.
var ariaDoc = theme.ThemeDoc{
	Schema: theme.SchemaVersion, Slug: "aria", Name: "aria.fm", Mode: "dark", Tier: "B", Source: "builtin",
	Anchors: theme.ThemeAnchors{Background: "#000000", Foreground: "#fafafa"},
}

// The acceptance test for the solver: fed aria.fm's own palette it returns
// the values a human already chose (docs/theming.md). A rule that cannot
// regenerate them is not a candidate.
func TestDeriveReproducesTheNativePalette(t *testing.T) {
	got, warnings, err := theme.Derive(ariaDoc)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) > 0 {
		t.Errorf("aria.fm's own ground could not place every token: %+v", warnings)
	}
	for token, want := range map[string]string{
		"card":             "#0f0f0f",
		"popover":          "#0f0f0f",
		"muted":            "#171717",
		"secondary":        "#171717",
		"secondary-press":  "#1b1b1b",
		"accent":           "#1f1f1f",
		"border":           "#242424",
		"input":            "#242424",
		"muted-foreground": "#999999",
	} {
		if got[token] != want {
			t.Errorf("%s derived %s, want globals.css's %s", token, got[token], want)
		}
	}
}

// Every shipped built-in is held to the same bar as something a user
// pasted in: one that fails is invisible until somebody selects it.
func TestCatalogValidates(t *testing.T) {
	if len(theme.Catalog) != 17 {
		t.Errorf("the catalog has %d themes, docs/theming.md lists seventeen", len(theme.Catalog))
	}
	for _, e := range theme.Catalog {
		v, err := theme.ValidateTheme(e.Doc)
		if err != nil {
			t.Fatalf("%s: %v", e.Doc.Slug, err)
		}
		for _, violation := range v {
			t.Errorf("%s: %s — %s", e.Doc.Slug, violation.Field, violation.Message)
		}
		if e.License == "" || e.Upstream == "" || e.SourcedFrom == "" {
			t.Errorf("%s ships without attribution; docs/THEME-CREDITS.md is generated from it", e.Doc.Slug)
		}
	}
}

// The gate demonstrated failing: a ground with no room under it cannot
// carry aria.fm's ramp, and the validator says so rather than shipping a
// palette with a hole in it.
func TestValidatorRefusesAnUnreachableGround(t *testing.T) {
	// #0b0b0b is dark enough that `muted-foreground` at 7.37:1 still fits,
	// but a near-white ground cannot place a ramp that must walk further
	// from it than the colour space allows.
	bad := theme.ThemeDoc{
		Schema: theme.SchemaVersion, Slug: "bad", Name: "Bad", Mode: "dark", Tier: "B", Source: "custom",
		Anchors: theme.ThemeAnchors{Background: "#1a1a1a", Foreground: "#242424"},
	}
	v, err := theme.ValidateTheme(bad)
	if err != nil {
		t.Fatal(err)
	}
	if len(v) == 0 {
		t.Fatal("a palette whose text is 1.1:1 on its ground passed the validator")
	}
	var kinds []string
	for _, violation := range v {
		kinds = append(kinds, violation.Kind)
	}
	if !theme.Contains(kinds, "contrast") {
		t.Errorf("no contrast violation among %v", kinds)
	}
	// And the same shape of document, with readable text, passes.
	if v, _ := theme.ValidateTheme(ariaDoc); len(v) != 0 {
		t.Errorf("aria.fm's own palette fails its own validator: %+v", v)
	}
}

// The brand is not themeable: a document naming one of the four is
// rejected, not ignored.
func TestParseRefusesBrandTokens(t *testing.T) {
	_, errs := theme.ParseTheme(map[string]any{
		"schema": float64(1), "slug": "mine", "name": "Mine", "mode": "dark",
		"tier": "B", "source": "custom",
		"anchors": map[string]any{"background": "#101010", "foreground": "#fafafa"},
		"primary": "#00ff00",
	})
	if len(errs) != 1 || errs[0].Field != "primary" {
		t.Fatalf("a document setting primary gave %+v", errs)
	}
	if !strings.Contains(errs[0].Message, "not themeable") {
		t.Errorf("the message doesn't say why: %q", errs[0].Message)
	}
	// Without it the same document parses.
	doc, errs := theme.ParseTheme(map[string]any{
		"schema": float64(1), "slug": "mine", "name": "Mine", "mode": "dark",
		"tier": "B", "source": "custom",
		"anchors": map[string]any{"background": "#101010", "foreground": "#fafafa"},
	})
	if len(errs) != 0 {
		t.Fatalf("a clean document gave %+v", errs)
	}
	if doc.Slug != "mine" || doc.Anchors.Background != "#101010" {
		t.Errorf("parsed %+v", doc)
	}
}

// A newer schema is refused rather than misread as a broken current one,
// and every other problem comes back at once with its field.
func TestParseReportsEveryProblem(t *testing.T) {
	_, errs := theme.ParseTheme(map[string]any{"schema": float64(2)})
	if len(errs) != 1 || errs[0].Field != "schema" || !strings.Contains(errs[0].Message, "Update aria.fm") {
		t.Fatalf("a future document gave %+v", errs)
	}
	_, errs = theme.ParseTheme(map[string]any{
		"schema": float64(1), "slug": "Not A Slug", "name": "", "mode": "beige", "tier": "Z", "source": "nowhere",
	})
	fields := map[string]bool{}
	for _, e := range errs {
		fields[e.Field] = true
	}
	for _, want := range []string{"slug", "name", "mode", "tier", "source"} {
		if !fields[want] {
			t.Errorf("no complaint about %s among %+v", want, errs)
		}
	}
}

// An unresolvable reference falls back to the native palette AND says why.
func TestResolveFallsBackLoudly(t *testing.T) {
	for _, tc := range []struct{ ref, says string }{
		{"builtin:nonesuch", `no built-in theme called "nonesuch"`},
		{"custom:gone", `"gone" is no longer on disk`},
		{"omarchy", "no desktop theme was found"},
		{"gibberish", "is not a theme aria.fm understands"},
	} {
		r := resolveTheme(tc.ref, resolveContext{})
		if !r.application.native || r.resolved != nativeTheme {
			t.Errorf("%s resolved to %+v", tc.ref, r.resolved)
		}
		if !strings.Contains(r.fallbackReason, tc.says) {
			t.Errorf("%s said %q, want it to mention %q", tc.ref, r.fallbackReason, tc.says)
		}
	}
	// And a theme that does resolve says nothing.
	r := resolveTheme("builtin:nord", resolveContext{})
	if r.fallbackReason != "" || r.resolved != "builtin:nord" {
		t.Errorf("Nord resolved to %+v", r)
	}
	if r.application.k.Background != theme.AriaTokens.Background {
		return // the palette moved, which is the point
	}
	t.Error("Nord left the background on aria.fm's")
}

// derive's output replaces the palette the app draws with, and the brand
// four plus the Spotify green survive it (docs/theming.md).
func TestApplyingTokensKeepsTheBrand(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.update(func() { s.applyTheme("builtin:catppuccin-mocha") })
	settle(tt)
	if got := s.k.Background; got != style.Hex("#1e1e2e") {
		t.Errorf("the ground is %v, want Catppuccin's base", got)
	}
	for name, pair := range map[string][2]style.Color{
		"primary":       {s.k.Primary, theme.AriaTokens.Primary},
		"primary-hover": {s.k.PrimaryHover, theme.AriaTokens.PrimaryHover},
		"primary-fg":    {s.k.PrimaryFg, theme.AriaTokens.PrimaryFg},
		"ring":          {s.k.Ring, theme.AriaTokens.Ring},
		"success":       {s.k.Success, theme.AriaTokens.Success},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s moved with the theme", name)
		}
	}
	s.update(func() { s.applyTheme(nativeTheme) })
	settle(tt)
	if s.k != theme.AriaTokens {
		t.Error("selecting aria.fm did not restore globals.css's own palette")
	}
}

// Every token the vocabulary has writes a field, so a token nothing draws
// with is a build-time name and not a silently missing colour.
func TestEveryTokenWritesAField(t *testing.T) {
	for _, token := range theme.ThemeTokens {
		if theme.TokenFields[token] == nil {
			t.Errorf("%s has no field in tokens", token)
		}
	}
	if len(theme.TokenFields) != len(theme.ThemeTokens) {
		t.Errorf("tokenFields has %d entries for %d tokens", len(theme.TokenFields), len(theme.ThemeTokens))
	}
	// A palette missing one is refused rather than left half-applied.
	derived, _, _ := theme.Derive(ariaDoc)
	delete(derived, "border")
	if _, err := theme.PaletteFrom(derived); err == nil {
		t.Error("a palette with no border was applied anyway")
	}
}

// The ratio fit is a ratio, not a lightness delta: the same ΔL lands much
// further away in contrast terms on a lighter ground (docs/theming.md).
func TestRampIsFittedByRatio(t *testing.T) {
	for _, ground := range []string{"#000000", "#1e1e2e", "#2d353b"} {
		doc := ariaDoc
		doc.Anchors.Background = ground
		doc.Anchors.Foreground = "#e8e8e8"
		tokens, _, err := theme.Derive(doc)
		if err != nil {
			t.Fatal(err)
		}
		got := theme.TokenContrast(tokens, "card", "background")
		if math.Abs(got-1.097926) > theme.StructuralEpsilon {
			t.Errorf("on %s, card sits %.3f:1 from the ground, want 1.098", ground, got)
		}
	}
}

// Detection is file presence AND linux; nothing selects Omarchy on its own.
// The desktop theme is one the test stages, not the one this machine wears
// (aria.fm-i24e.19.50).
func TestOmarchyIsOfferedOnlyWhenDetected(t *testing.T) {
	if got := themeChoices(resolveContext{}); got[len(got)-1].ref == "omarchy" {
		t.Error("Omarchy is offered with no desktop theme detected")
	}
	if runtime.GOOS != "linux" {
		if _, ok := readOmarchy(); ok {
			t.Error("a desktop theme was read off something that is not linux")
		}
		return
	}
	set, clear := fakeDesktop(t)
	if doc, ok := readOmarchy(); ok {
		t.Fatalf("a desktop theme was read with none staged: %+v", doc)
	}
	set("tokyo-night", tokyoNightBG, tokyoNightFG)
	doc, ok := readOmarchy()
	if !ok {
		t.Fatal("the staged desktop theme was not read")
	}
	if doc.Anchors.Background != tokyoNightBG || doc.Anchors.Foreground != tokyoNightFG ||
		doc.Name != "Tokyo Night" || doc.Mode != "dark" || doc.Tier != "C" || doc.Source != "omarchy" {
		t.Fatalf("the desktop theme read as %+v", doc)
	}
	v, err := theme.ValidateTheme(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, violation := range v {
		t.Errorf("the staged desktop palette fails: %s — %s", violation.Field, violation.Message)
	}
	choices := themeChoices(resolveContext{omarchy: &doc})
	last := choices[len(choices)-1]
	if last.ref != "omarchy" || last.name != "Omarchy: Tokyo Night" {
		t.Errorf("the detected theme is listed as %+v", last)
	}
	clear()
	if _, ok := readOmarchy(); ok {
		t.Error("a desktop theme is still read after it went away")
	}
}

// The parser reads the flat `key = "value"` table colors.toml is.
func TestParseOmarchyColors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "colors.toml")
	body := "# Generated by Aether for Omarchy v4.\nmode = \"dark\"\n\n" +
		"accent = \"#657ea7\"\nbackground = \"#000107\"\nforeground = '#cadbe1'\n" +
		"[section]\nignored = \"#ffffff\"\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got := parseOmarchyColors(path)
	for key, want := range map[string]string{"mode": "dark", "accent": "#657ea7", "background": "#000107", "foreground": "#cadbe1"} {
		if got[key] != want {
			t.Errorf("%s read as %q, want %q", key, got[key], want)
		}
	}
}
