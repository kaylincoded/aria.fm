package main

import (
	"regexp"
	"strings"
	"testing"
)

// Parity with lib/theme/catalog.test.ts (aria.fm-homx, aria.fm-cb0f.8):
// every built-in passes the same parser and validator as a pasted palette.

// themeParityDocMap is a document as parseTheme receives it: the decoded JSON
// object the TS catalog's doc literal would be.
func themeParityDocMap(doc themeDoc) map[string]any {
	m := map[string]any{
		"schema": float64(doc.schema),
		"slug":   doc.slug,
		"name":   doc.name,
		"mode":   doc.mode,
		"tier":   doc.tier,
		"source": doc.source,
	}
	if doc.author != "" {
		m["author"] = doc.author
	}
	if doc.tokens != nil {
		tokens := map[string]any{}
		for k, v := range doc.tokens {
			tokens[k] = v
		}
		m["tokens"] = tokens
	}
	if doc.anchors.background != "" || doc.anchors.foreground != "" {
		anchors := map[string]any{"background": doc.anchors.background, "foreground": doc.anchors.foreground}
		if doc.anchors.destructive != "" {
			anchors["destructive"] = doc.anchors.destructive
		}
		if doc.anchors.warning != "" {
			anchors["warning"] = doc.anchors.warning
		}
		m["anchors"] = anchors
	}
	if doc.accent != "" {
		m["accent"] = doc.accent
	}
	return m
}

// every built-in

// it.each(CATALOG)("%s parses")
func TestCatalogEveryBuiltInParses(t *testing.T) {
	for _, e := range catalog {
		t.Run(e.doc.name, func(t *testing.T) {
			if _, errs := parseTheme(themeParityDocMap(e.doc)); len(errs) != 0 {
				var msgs []string
				for _, x := range errs {
					msgs = append(msgs, x.field+": "+x.message)
				}
				t.Error(strings.Join(msgs, "; "))
			}
		})
	}
}

// it.each(CATALOG)("%s validates")
func TestCatalogEveryBuiltInValidates(t *testing.T) {
	for _, e := range catalog {
		t.Run(e.doc.name, func(t *testing.T) {
			v, err := validateTheme(e.doc)
			if err != nil {
				t.Fatal(err)
			}
			var msgs []string
			for _, x := range v {
				msgs = append(msgs, x.field+": "+x.message)
			}
			if got := strings.Join(msgs, "; "); got != "" {
				t.Error(got)
			}
		})
	}
}

// it.each(CATALOG)("%s derives without warning")
func TestCatalogEveryBuiltInDerivesWithoutWarning(t *testing.T) {
	for _, e := range catalog {
		t.Run(e.doc.name, func(t *testing.T) {
			if _, warnings := themeParityDerive(t, e.doc); len(warnings) != 0 {
				t.Errorf("warnings %+v", warnings)
			}
		})
	}
}

// the catalog as a whole

// it("has ten themes")
func TestCatalogHasTenThemes(t *testing.T) {
	if len(catalog) != 10 {
		t.Errorf("%d themes, want 10", len(catalog))
	}
}

// it("has unique slugs, and finds them")
func TestCatalogHasUniqueSlugsAndFindsThem(t *testing.T) {
	seen := map[string]bool{}
	for _, e := range catalog {
		if seen[e.doc.slug] {
			t.Errorf("%s appears twice", e.doc.slug)
		}
		seen[e.doc.slug] = true
	}
	if e, ok := catalogBySlug("nord"); !ok || e.doc.name != "Nord" {
		t.Errorf("nord found %v as %q", ok, e.doc.name)
	}
	if _, ok := catalogBySlug("no-such-theme"); ok {
		t.Error("no-such-theme was found")
	}
}

// it("is dark-only until aria.fm-4vgw lands")
func TestCatalogIsDarkOnlyUntil4vgwLands(t *testing.T) {
	for _, e := range catalog {
		if e.doc.mode != "dark" {
			t.Errorf("%s is %s", e.doc.name, e.doc.mode)
		}
	}
}

// it("ships tier B — the ramp is aria.fm's, not the palette's")
func TestCatalogShipsTierB(t *testing.T) {
	for _, e := range catalog {
		if e.doc.tier != "B" {
			t.Errorf("%s is tier %s", e.doc.name, e.doc.tier)
		}
		if e.doc.tokens != nil {
			t.Errorf("%s carries tokens", e.doc.name)
		}
		// toBeDefined: the anchors struct is always there in Go, so
		// "defined" means it carries a ground and text.
		if e.doc.anchors.background == "" || e.doc.anchors.foreground == "" {
			t.Errorf("%s has no anchors", e.doc.name)
		}
	}
}

// it("keeps each palette's accent without applying it")
func TestCatalogKeepsEachPalettesAccentWithoutApplyingIt(t *testing.T) {
	accentPattern := regexp.MustCompile(`^#[0-9a-f]{6}$`)
	for _, e := range catalog {
		if !accentPattern.MatchString(e.doc.accent) {
			t.Errorf("%s accent is %q", e.doc.name, e.doc.accent)
		}
		tokens, _ := themeParityDerive(t, e.doc)
		for token, v := range tokens {
			if v == e.doc.accent {
				t.Errorf("%s's derived %s is its accent %s", e.doc.name, token, v)
			}
		}
	}
}

// it("carries attribution for every theme")
func TestCatalogCarriesAttributionForEveryTheme(t *testing.T) {
	upstream := regexp.MustCompile(`\S+/\S+`)
	license := regexp.MustCompile(`^MIT(/X11)?$`)
	for _, e := range catalog {
		if !upstream.MatchString(e.upstream) {
			t.Errorf("%s upstream %q", e.doc.name, e.upstream)
		}
		if !license.MatchString(e.license) {
			t.Errorf("%s license %q", e.doc.name, e.license)
		}
		if len(e.sourcedFrom) <= 20 {
			t.Errorf("%s sourcedFrom %q", e.doc.name, e.sourcedFrom)
		}
	}
}
