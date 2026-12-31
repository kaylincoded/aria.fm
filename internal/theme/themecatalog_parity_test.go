package theme

import (
	"regexp"
	"strings"
	"testing"
)

// Parity with lib/theme/catalog.test.ts (aria.fm-homx, aria.fm-cb0f.8):
// every built-in passes the same parser and validator as a pasted palette.

// themeParityDocMap is a document as parseTheme receives it: the decoded JSON
// object the TS catalog's doc literal would be.
func themeParityDocMap(doc ThemeDoc) map[string]any {
	m := map[string]any{
		"schema": float64(doc.Schema),
		"slug":   doc.Slug,
		"name":   doc.Name,
		"mode":   doc.Mode,
		"tier":   doc.Tier,
		"source": doc.Source,
	}
	if doc.Author != "" {
		m["author"] = doc.Author
	}
	if doc.Tokens != nil {
		tokens := map[string]any{}
		for k, v := range doc.Tokens {
			tokens[k] = v
		}
		m["tokens"] = tokens
	}
	if doc.Anchors.Background != "" || doc.Anchors.Foreground != "" {
		anchors := map[string]any{"background": doc.Anchors.Background, "foreground": doc.Anchors.Foreground}
		if doc.Anchors.Destructive != "" {
			anchors["destructive"] = doc.Anchors.Destructive
		}
		if doc.Anchors.Warning != "" {
			anchors["warning"] = doc.Anchors.Warning
		}
		m["anchors"] = anchors
	}
	if doc.Accent != "" {
		m["accent"] = doc.Accent
	}
	return m
}

// every built-in

// it.each(CATALOG)("%s parses")
func TestCatalogEveryBuiltInParses(t *testing.T) {
	for _, e := range Catalog {
		t.Run(e.Doc.Name, func(t *testing.T) {
			if _, errs := ParseTheme(themeParityDocMap(e.Doc)); len(errs) != 0 {
				var msgs []string
				for _, x := range errs {
					msgs = append(msgs, x.Field+": "+x.Message)
				}
				t.Error(strings.Join(msgs, "; "))
			}
		})
	}
}

// it.each(CATALOG)("%s validates")
func TestCatalogEveryBuiltInValidates(t *testing.T) {
	for _, e := range Catalog {
		t.Run(e.Doc.Name, func(t *testing.T) {
			v, err := ValidateTheme(e.Doc)
			if err != nil {
				t.Fatal(err)
			}
			var msgs []string
			for _, x := range v {
				msgs = append(msgs, x.Field+": "+x.Message)
			}
			if got := strings.Join(msgs, "; "); got != "" {
				t.Error(got)
			}
		})
	}
}

// it.each(CATALOG)("%s derives without warning")
func TestCatalogEveryBuiltInDerivesWithoutWarning(t *testing.T) {
	for _, e := range Catalog {
		t.Run(e.Doc.Name, func(t *testing.T) {
			if _, warnings := themeParityDerive(t, e.Doc); len(warnings) != 0 {
				t.Errorf("warnings %+v", warnings)
			}
		})
	}
}

// the catalog as a whole

// it("has ten themes"), and since light mode (aria.fm-4nmh) the seven
// official light siblings beside them: seventeen.
func TestCatalogHasSeventeenThemes(t *testing.T) {
	if len(Catalog) != 17 {
		t.Errorf("%d themes, want 17", len(Catalog))
	}
}

// it("has unique slugs, and finds them")
func TestCatalogHasUniqueSlugsAndFindsThem(t *testing.T) {
	seen := map[string]bool{}
	for _, e := range Catalog {
		if seen[e.Doc.Slug] {
			t.Errorf("%s appears twice", e.Doc.Slug)
		}
		seen[e.Doc.Slug] = true
	}
	if e, ok := CatalogBySlug("nord"); !ok || e.Doc.Name != "Nord" {
		t.Errorf("nord found %v as %q", ok, e.Doc.Name)
	}
	if _, ok := CatalogBySlug("no-such-theme"); ok {
		t.Error("no-such-theme was found")
	}
}

// it("is dark-only until aria.fm-4vgw lands"). It has landed: the ten
// stay dark, and the light ones are exactly the seven with an official
// light sibling under the same license. Nord, Dracula and Kanagawa have
// none, and aria.fm does not invent one (aria.fm-4nmh).
func TestCatalogIsLightOnlyWhereUpstreamIs(t *testing.T) {
	light := map[string]bool{
		"catppuccin-latte": true, "tokyo-night-light": true, "gruvbox-light": true, "rose-pine-dawn": true,
		"everforest-light": true, "solarized-light": true, "one-light": true,
	}
	for _, e := range Catalog {
		if want := map[bool]string{true: "light", false: "dark"}[light[e.Doc.Slug]]; e.Doc.Mode != want {
			t.Errorf("%s is %s, want %s", e.Doc.Name, e.Doc.Mode, want)
		}
		if e.Doc.Mode == "light" && !DerivedIsLight(map[string]string{"background": e.Doc.Anchors.Background}) {
			t.Errorf("%s says light over a dark ground %s", e.Doc.Name, e.Doc.Anchors.Background)
		}
	}
	for _, none := range []string{"nord", "dracula", "kanagawa"} {
		for _, e := range Catalog {
			if e.Doc.Mode == "light" && strings.HasPrefix(e.Doc.Slug, none) {
				t.Errorf("%s has no official light variant, and %s is one", none, e.Doc.Slug)
			}
		}
	}
}

// it("ships tier B — the ramp is aria.fm's, not the palette's")
func TestCatalogShipsTierB(t *testing.T) {
	for _, e := range Catalog {
		if e.Doc.Tier != "B" {
			t.Errorf("%s is tier %s", e.Doc.Name, e.Doc.Tier)
		}
		if e.Doc.Tokens != nil {
			t.Errorf("%s carries tokens", e.Doc.Name)
		}
		// toBeDefined: the anchors struct is always there in Go, so
		// "defined" means it carries a ground and text.
		if e.Doc.Anchors.Background == "" || e.Doc.Anchors.Foreground == "" {
			t.Errorf("%s has no anchors", e.Doc.Name)
		}
	}
}

// it("keeps each palette's accent without applying it")
func TestCatalogKeepsEachPalettesAccentWithoutApplyingIt(t *testing.T) {
	accentPattern := regexp.MustCompile(`^#[0-9a-f]{6}$`)
	for _, e := range Catalog {
		if !accentPattern.MatchString(e.Doc.Accent) {
			t.Errorf("%s accent is %q", e.Doc.Name, e.Doc.Accent)
		}
		tokens, _ := themeParityDerive(t, e.Doc)
		for token, v := range tokens {
			if v == e.Doc.Accent {
				t.Errorf("%s's derived %s is its accent %s", e.Doc.Name, token, v)
			}
		}
	}
}

// it("carries attribution for every theme")
func TestCatalogCarriesAttributionForEveryTheme(t *testing.T) {
	upstream := regexp.MustCompile(`\S+/\S+`)
	license := regexp.MustCompile(`^MIT(/X11)?$`)
	for _, e := range Catalog {
		if !upstream.MatchString(e.Upstream) {
			t.Errorf("%s upstream %q", e.Doc.Name, e.Upstream)
		}
		if !license.MatchString(e.License) {
			t.Errorf("%s license %q", e.Doc.Name, e.License)
		}
		if len(e.SourcedFrom) <= 20 {
			t.Errorf("%s sourcedFrom %q", e.Doc.Name, e.SourcedFrom)
		}
	}
}
