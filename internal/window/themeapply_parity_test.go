package window

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"

	"aria.fm/internal/theme"
)

// Parity with lib/theme/apply.test.ts (aria.fm-86ex, aria.fm-cb0f.8).
//
// apply.ts writes --color-* onto a style target; here the target is s.k,
// written by paletteFrom through s.applyTheme. color-scheme is the
// engine's mode.
//
// N/A, all three about the View Transition crossfade, which the Go swap
// does not have (it is instant; the motion is aria.fm-epux.9's):
//   - it("routes the swap through a view transition when the engine has one")
//   - it("skips the transition when the caller asks it to")
//   - it("keeps the theme when the crossfade itself fails")

// themeParityTokensFor is tokensFor(slug): a built-in's derived palette.
func themeParityTokensFor(t *testing.T, slug string) map[string]string {
	t.Helper()
	e, ok := theme.CatalogBySlug(slug)
	if !ok {
		t.Fatalf("no built-in %s", slug)
	}
	tokens, _, err := theme.Derive(e.Doc)
	if err != nil {
		t.Fatal(err)
	}
	return tokens
}

// themeParityShell is a shell whose stored theme has already booted, so
// nothing reapplies it under the test.
func themeParityShell(t *testing.T) *Shell {
	t.Helper()
	s, tt, _ := newTestShell(t, 1280, 800, false)
	settle(tt)
	return s
}

// applyTokens

// it("writes every token in the vocabulary")
func TestApplyWritesEveryTokenInTheVocabulary(t *testing.T) {
	derived := themeParityTokensFor(t, "nord")
	k, err := theme.PaletteFrom(derived)
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range theme.ThemeTokens {
		if got := *theme.TokenFields[token](&k); got != style.Hex(derived[token]) {
			t.Errorf("--color-%s is %v, want %s", token, got, derived[token])
		}
	}
}

// it("refuses a palette with a hole in it")
func TestApplyRefusesAPaletteWithAHoleInIt(t *testing.T) {
	partial := themeParityTokensFor(t, "nord")
	delete(partial, "border")
	_, err := theme.PaletteFrom(partial)
	if err == nil || !strings.Contains(err.Error(), "--color-border") {
		t.Errorf("err %v, want one naming --color-border", err)
	}
}

// it("is idempotent, and switching leaves nothing of the old theme")
func TestApplyIsIdempotentAndSwitchingLeavesNothingOfTheOldTheme(t *testing.T) {
	s := themeParityShell(t)
	s.applyTheme("builtin:nord")
	once := s.k
	s.applyTheme("builtin:nord")
	if s.k != once {
		t.Error("applying Nord twice changed the palette")
	}
	s.applyTheme("builtin:gruvbox-dark")
	want, err := theme.PaletteFrom(themeParityTokensFor(t, "gruvbox-dark"))
	if err != nil {
		t.Fatal(err)
	}
	if s.k != want {
		t.Error("Gruvbox over Nord is not Gruvbox alone")
	}
	if s.k.Background != style.Hex("#282828") {
		t.Errorf("background %v", s.k.Background)
	}
}

// the native palette

// it("is selected by removing overrides, not by applying aria.fm as a theme")
func TestApplyNativeIsSelectedByRemovingOverrides(t *testing.T) {
	s := themeParityShell(t)
	s.applyTheme("builtin:dracula")
	if s.k == theme.AriaTokens {
		t.Fatal("Dracula left aria.fm's palette in place")
	}
	s.applyTheme(nativeTheme)
	if s.k != theme.AriaTokens {
		t.Error("the native palette is not globals.css's own")
	}
}

// it("clears color-scheme too")
//
// The native palette's scheme is globals.css's pinned dark.
func TestApplyNativeClearsColorSchemeToo(t *testing.T) {
	s := themeParityShell(t)
	light := themeParityCustom("pale", "Pale", "#101014")
	light.Mode = "light"
	s.theme().ctx = themeParityCustomCtx(light)
	s.applyTheme("custom:pale")
	if s.theme().mode != "light" {
		t.Fatalf("mode %s after a light theme", s.theme().mode)
	}
	s.applyTheme(nativeTheme)
	if s.theme().mode != "dark" {
		t.Errorf("mode %s after the native palette", s.theme().mode)
	}
}

// it("leaves nothing behind after clearTokens")
//
// There is no separate clearTokens: selecting the native palette is it.
func TestApplyLeavesNothingBehindAfterClearTokens(t *testing.T) {
	s := themeParityShell(t)
	s.applyTheme("builtin:one-dark")
	s.applyTheme(nativeTheme)
	if s.k != theme.AriaTokens {
		t.Error("One Dark left something behind")
	}
}

// color-scheme

// it("is set so native controls follow the palette")
func TestApplyColorSchemeIsSetSoNativeControlsFollow(t *testing.T) {
	nord, _ := theme.CatalogBySlug("nord")
	doc := nord.Doc
	doc.Slug, doc.Mode, doc.Source = "nord-light", "light", "custom"
	r := resolveTheme("custom:nord-light", themeParityCustomCtx(doc))
	if r.fallbackReason != "" {
		t.Fatal(r.fallbackReason)
	}
	if r.application.mode != "light" {
		t.Errorf("mode %s", r.application.mode)
	}
}

// applyTheme

// it("still swaps when the engine has none")
func TestApplyStillSwapsWhenTheEngineHasNoTransition(t *testing.T) {
	s := themeParityShell(t)
	s.applyTheme("builtin:kanagawa")
	if s.k.Background != style.Hex("#1f1f28") {
		t.Errorf("background %v", s.k.Background)
	}
}

// it("applies every catalog theme without throwing")
func TestApplyAppliesEveryCatalogThemeWithoutThrowing(t *testing.T) {
	s := themeParityShell(t)
	for _, e := range theme.Catalog {
		s.applyTheme("builtin:" + e.Doc.Slug)
		if s.theme().fallback != "" {
			t.Errorf("%s: %s", e.Doc.Name, s.theme().fallback)
		}
		if s.k.Background != style.Hex(e.Doc.Anchors.Background) {
			t.Errorf("%s background %v", e.Doc.Name, s.k.Background)
		}
	}
}
