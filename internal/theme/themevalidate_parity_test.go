package theme

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Parity with lib/theme/validate.test.ts (aria.fm-l0cr, aria.fm-cb0f.8):
// targets are asserted tightly, text pairs only against WCAG AA.

// themeParityValidate is validateTheme(doc), failing on a derive fault.
func themeParityValidate(t *testing.T, doc ThemeDoc) []Violation {
	t.Helper()
	v, err := ValidateTheme(doc)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// themeParityDerivedWith is { ...derive(doc()).tokens, ...over }.
func themeParityDerivedWith(t *testing.T, over map[string]string) map[string]string {
	t.Helper()
	tokens, _ := themeParityDerive(t, themeParityDoc())
	tokens = maps.Clone(tokens)
	maps.Copy(tokens, over)
	return tokens
}

func themeFindViolation(v []Violation, kind string) (Violation, bool) {
	i := slices.IndexFunc(v, func(x Violation) bool { return x.Kind == kind })
	if i < 0 {
		return Violation{}, false
	}
	return v[i], true
}

func themeViolationMessages(v []Violation) string {
	var msgs []string
	for _, x := range v {
		msgs = append(msgs, x.Message)
	}
	return strings.Join(msgs, "; ")
}

// the catalog

// it("passes on every palette, dark and light")
func TestValidatePassesOnEveryPaletteDarkAndLight(t *testing.T) {
	for _, p := range themeParityCatalog {
		if v := themeParityValidate(t, themeParityDocOn(p.bg, p.fg)); len(v) != 0 {
			t.Errorf("%s: %s", p.name, themeViolationMessages(v))
		}
	}
}

// it("passes on aria.fm's own palette")
func TestValidatePassesOnAriasOwnPalette(t *testing.T) {
	if v := themeParityValidate(t, themeParityDoc()); len(v) != 0 {
		t.Error(themeViolationMessages(v))
	}
}

// floors are accessibility minima, not aria.fm's own numbers

// it("does not demand aria.fm's 20.12 foreground contrast of anyone")
func TestValidateDoesNotDemandAriasForegroundContrast(t *testing.T) {
	for _, p := range []struct{ name, bg, fg string }{
		{"Everforest", "#2d353b", "#d3c6aa"},
		{"Rosé Pine Dawn", "#faf4ed", "#575279"},
	} {
		if v := themeParityValidate(t, themeParityDocOn(p.bg, p.fg)); len(v) != 0 {
			t.Errorf("%s: %s", p.name, themeViolationMessages(v))
		}
	}
}

// it("refuses a foreground that genuinely cannot be read")
func TestValidateRefusesAForegroundThatCannotBeRead(t *testing.T) {
	v := themeParityValidate(t, themeParityDocOn("#1e1e2e", "#2a2a3a"))
	if len(v) == 0 {
		t.Fatal("an unreadable foreground passed")
	}
	c, ok := themeFindViolation(v, "contrast")
	if !ok {
		t.Fatalf("no contrast violation among %+v", v)
	}
	themeMatches(t, "message", c.Message, `body text on the page`)
	// new RegExp(`${AA_TEXT}:1`): the dot is any character, as in the TS.
	themeMatches(t, "message", c.Message, `4.5:1`)
	if c.Field != "tokens.foreground" {
		t.Errorf("field %q", c.Field)
	}
}

// it("checks text on cards separately from text on the page")
func TestValidateChecksTextOnCardsSeparately(t *testing.T) {
	v := ValidateTokens(themeParityDerivedWith(t, map[string]string{"foreground": "#3a3a3a"}), nil)
	if !slices.ContainsFunc(v, func(x Violation) bool { return strings.Contains(x.Message, "on a card") }) {
		t.Errorf("no card violation among: %s", themeViolationMessages(v))
	}
}

// structural targets are held tightly

// it("refuses a ramp that has drifted off aria.fm's relationships")
func TestValidateRefusesARampThatHasDrifted(t *testing.T) {
	v := ValidateTokens(themeParityDerivedWith(t, map[string]string{"card": "#3a3a3a"}), nil)
	s, ok := themeFindViolation(v, "structure")
	if !ok {
		t.Fatalf("no structure violation among %+v", v)
	}
	themeMatches(t, "message", s.Message, regexp.QuoteMeta("aria.fm's ramp puts it at 1.098"))
}

// it("tolerates what 8-bit sRGB cannot represent exactly")
func TestValidateToleratesWhat8BitSRGBCannotRepresent(t *testing.T) {
	if v := themeParityValidate(t, themeParityDocOn("#2e3440", "#d8dee9")); len(v) != 0 {
		t.Error(themeViolationMessages(v))
	}
}

// it("refuses a ramp that stops rising")
func TestValidateRefusesARampThatStopsRising(t *testing.T) {
	v := ValidateTokens(themeParityDerivedWith(t, map[string]string{"accent": "#101010"}), nil)
	if !slices.ContainsFunc(v, func(x Violation) bool { return strings.Contains(x.Message, "stops rising") }) {
		t.Errorf("no ramp-order violation among: %s", themeViolationMessages(v))
	}
}

// the brand and completeness

// it("refuses a brand token in a derived palette")
func TestValidateRefusesABrandTokenInADerivedPalette(t *testing.T) {
	v := ValidateTokens(themeParityDerivedWith(t, map[string]string{"primary": "#89b4fa"}), nil)
	b, ok := themeFindViolation(v, "brand")
	if !ok || b.Field != "tokens.primary" {
		t.Errorf("brand violation %+v (found %v)", b, ok)
	}
}

// it("names a token that was never produced")
func TestValidateNamesATokenThatWasNeverProduced(t *testing.T) {
	tokens := themeParityDerivedWith(t, nil)
	delete(tokens, "border")
	m, ok := themeFindViolation(ValidateTokens(tokens, nil), "missing")
	if !ok {
		t.Fatal("no missing violation")
	}
	themeMatches(t, "message", m.Message, `border`)
}

// it("refuses a value that is not a colour without trying to read it")
func TestValidateRefusesAValueThatIsNotAColour(t *testing.T) {
	v := ValidateTokens(themeParityDerivedWith(t, map[string]string{"card": "rebeccapurple"}), nil)
	if len(v) != 1 || v[0].Kind != "unparseable" {
		t.Errorf("violations %+v, want one unparseable", v)
	}
}

// it("covers every token in the vocabulary")
func TestValidateCoversEveryTokenInTheVocabulary(t *testing.T) {
	tokens, _ := themeParityDerive(t, themeParityDoc())
	if got, want := themeParityKeys(tokens), themeParitySortedTokens(); !slices.Equal(got, want) {
		t.Errorf("derived %v, want %v", got, want)
	}
}

// derive's own warnings

// it("become violations rather than being dropped")
func TestValidateDeriveWarningsBecomeViolations(t *testing.T) {
	v := themeParityValidate(t, themeParityDocOn("#7f7f7f", "#ffffff"))
	if len(v) == 0 {
		t.Fatal("mid-gray passed")
	}
	if _, ok := themeFindViolation(v, "unreachable"); !ok {
		t.Errorf("no unreachable violation among %+v", v)
	}
}
