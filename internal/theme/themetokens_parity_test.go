package theme

import "testing"

// Parity with lib/theme/tokens.test.ts (aria.fm-mr9y, aria.fm-cb0f.8).
//
// N/A: it("classifies every themeable token's polarity"). TOKEN_POLARITY is
// metadata nothing in the TS reads; the Go port has no such table, and
// fitToContrast picks the direction from the ground's lightness.

// it("keeps the brand out of the themeable set")
func TestTokensKeepTheBrandOutOfTheThemeableSet(t *testing.T) {
	for _, brand := range BrandTokens {
		if Contains(ThemeTokens, brand) {
			t.Errorf("%s is themeable", brand)
		}
	}
}

// it("holds the artwork family fixed against the mode")
//
// The polarity table is not ported (above); what it means for derive is
// that the artwork family is written as a constant on every ground, which
// is fixedTokens. scrim's "follows" has no counterpart: derive.ts's FIXED
// and fixedTokens both hold it at #000000.
func TestTokensHoldTheArtworkFamilyFixedAgainstTheMode(t *testing.T) {
	for _, token := range []string{"scrim-artwork", "on-artwork"} {
		if _, ok := FixedTokens[token]; !ok {
			t.Errorf("%s is not fixed", token)
		}
	}
}

// it("recognises its own members and nothing else")
func TestTokensRecognizeTheirOwnMembersAndNothingElse(t *testing.T) {
	for _, c := range []struct {
		got, want bool
		what      string
	}{
		{IsThemeToken("card"), true, `isThemeToken("card")`},
		{IsThemeToken("primary"), false, `isThemeToken("primary")`},
		{IsBrandToken("primary"), true, `isBrandToken("primary")`},
		{IsBrandToken("card"), false, `isBrandToken("card")`},
		{IsThemeToken("carde"), false, `isThemeToken("carde")`},
	} {
		if c.got != c.want {
			t.Errorf("%s is %v", c.what, c.got)
		}
	}
}
