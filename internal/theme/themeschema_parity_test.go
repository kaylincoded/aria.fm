package theme

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Parity with lib/theme/schema.test.ts (aria.fm-mr9y, aria.fm-cb0f.8): the
// parser never half-accepts a document, and every error names its field.

// themeParitySchemaTierA is schema.test.ts's tierA(over).
func themeParitySchemaTierA(over map[string]any) map[string]any {
	tokens := map[string]any{}
	for _, t := range ThemeTokens {
		tokens[t] = "#1e1e2e"
	}
	m := map[string]any{
		"schema": float64(SchemaVersion), "slug": "midnight-oil", "name": "Midnight Oil",
		"mode": "dark", "tier": "A", "source": "builtin", "tokens": tokens,
	}
	maps.Copy(m, over)
	return m
}

// themeParitySchemaTierB is schema.test.ts's tierB(over).
func themeParitySchemaTierB(over map[string]any) map[string]any {
	m := map[string]any{
		"schema": float64(SchemaVersion), "slug": "my-theme", "name": "My Theme",
		"mode": "dark", "tier": "B", "source": "custom",
		"anchors": map[string]any{"background": "#101014", "foreground": "#e8e8ef"},
	}
	maps.Copy(m, over)
	return m
}

// themeParitySchemaTokens is a copy of tierA().tokens to edit.
func themeParitySchemaTokens() map[string]any {
	return maps.Clone(themeParitySchemaTierA(nil)["tokens"].(map[string]any))
}

// themeParityErrorsOf is errorsOf: field → message, failing if the document
// parsed.
func themeParityErrorsOf(t *testing.T, input map[string]any) map[string]string {
	t.Helper()
	_, errs := ParseTheme(input)
	if len(errs) == 0 {
		t.Fatal("expected the document to be rejected, but it parsed")
	}
	out := map[string]string{}
	for _, e := range errs {
		out[e.Field] = e.Message
	}
	return out
}

func themeMatches(t *testing.T, what, got, pattern string) {
	t.Helper()
	if !regexp.MustCompile(pattern).MatchString(got) {
		t.Errorf("%s is %q, want it to match /%s/", what, got, pattern)
	}
}

// parseTheme

// it("accepts a complete tier A document")
func TestParseAcceptsACompleteTierADocument(t *testing.T) {
	doc, errs := ParseTheme(themeParitySchemaTierA(nil))
	if len(errs) != 0 {
		t.Fatalf("rejected: %+v", errs)
	}
	if doc.Slug != "midnight-oil" {
		t.Errorf("slug %q", doc.Slug)
	}
	if len(doc.Tokens) != len(ThemeTokens) {
		t.Errorf("%d tokens, want %d", len(doc.Tokens), len(ThemeTokens))
	}
	if doc.Anchors != (ThemeAnchors{}) {
		t.Errorf("anchors %+v, want none", doc.Anchors)
	}
}

// it("accepts a tier B document and leaves the ramp to derive()")
func TestParseAcceptsATierBDocument(t *testing.T) {
	doc, errs := ParseTheme(themeParitySchemaTierB(nil))
	if len(errs) != 0 {
		t.Fatalf("rejected: %+v", errs)
	}
	if want := (ThemeAnchors{Background: "#101014", Foreground: "#e8e8ef"}); doc.Anchors != want {
		t.Errorf("anchors %+v, want %+v", doc.Anchors, want)
	}
	if doc.Tokens != nil {
		t.Errorf("tokens %v, want none", doc.Tokens)
	}
}

// it("refuses a document that sets a brand token, and says why")
func TestParseRefusesADocumentThatSetsABrandToken(t *testing.T) {
	tokens := themeParitySchemaTokens()
	tokens["primary"] = "#89b4fa"
	e := themeParityErrorsOf(t, themeParitySchemaTierA(map[string]any{"tokens": tokens}))
	themeMatches(t, "tokens.primary", e["tokens.primary"], `(?i)brand`)
	themeMatches(t, "tokens.primary", e["tokens.primary"], `(?i)use the theme's accent`)
}

// it("catches a brand token written at the root too")
func TestParseCatchesABrandTokenWrittenAtTheRoot(t *testing.T) {
	e := themeParityErrorsOf(t, themeParitySchemaTierB(map[string]any{"ring": "#89b4fa"}))
	themeMatches(t, "ring", e["ring"], `(?i)brand`)
}

// it("keeps the palette's own accent without applying it")
func TestParseKeepsThePalettesOwnAccent(t *testing.T) {
	doc, errs := ParseTheme(themeParitySchemaTierB(map[string]any{"accent": "#89b4fa"}))
	if len(errs) != 0 {
		t.Fatalf("rejected: %+v", errs)
	}
	if doc.Accent != "#89b4fa" {
		t.Errorf("accent %q", doc.Accent)
	}
}

// it("requires every token at tier A and names the ones missing")
func TestParseRequiresEveryTokenAtTierA(t *testing.T) {
	tokens := themeParitySchemaTokens()
	delete(tokens, "card")
	delete(tokens, "border")
	e := themeParityErrorsOf(t, themeParitySchemaTierA(map[string]any{"tokens": tokens}))
	themeMatches(t, "tokens.card", e["tokens.card"], `hex colour`)
	themeMatches(t, "tokens.border", e["tokens.border"], `hex colour`)
}

// it("reports every bad field at once, not just the first")
func TestParseReportsEveryBadFieldAtOnce(t *testing.T) {
	e := themeParityErrorsOf(t, map[string]any{
		"schema": float64(SchemaVersion), "slug": "Not A Slug", "name": "",
		"mode": "sepia", "tier": "Z", "source": "nowhere",
	})
	got := slices.Sorted(maps.Keys(e))
	if want := []string{"mode", "name", "slug", "source", "tier"}; !slices.Equal(got, want) {
		t.Errorf("fields %v, want %v", got, want)
	}
}

// it("rejects a token name aria.fm does not have")
func TestParseRejectsATokenNameAriaDoesNotHave(t *testing.T) {
	tokens := themeParitySchemaTokens()
	tokens["card-borderr"] = "#fff"
	e := themeParityErrorsOf(t, themeParitySchemaTierA(map[string]any{"tokens": tokens}))
	themeMatches(t, "tokens.card-borderr", e["tokens.card-borderr"], `not a token`)
}

// it("rejects a colour that is not hex, and shows what it got")
func TestParseRejectsAColourThatIsNotHex(t *testing.T) {
	e := themeParityErrorsOf(t, themeParitySchemaTierB(map[string]any{
		"anchors": map[string]any{"background": "hsl(0 0% 0%)", "foreground": "#fff"},
	}))
	for _, want := range []string{"#1e1e2e", `"hsl(0 0% 0%)"`} {
		if !strings.Contains(e["anchors.background"], want) {
			t.Errorf("anchors.background is %q, want it to contain %s", e["anchors.background"], want)
		}
	}
}

// it("refuses tier B carrying tokens rather than quietly preferring one")
func TestParseRefusesTierBCarryingTokens(t *testing.T) {
	e := themeParityErrorsOf(t, themeParitySchemaTierB(map[string]any{"tokens": map[string]any{"card": "#111111"}}))
	themeMatches(t, "tokens", e["tokens"], `derives its tokens`)
}

// it("refuses a newer schema with an instruction, not a shrug")
func TestParseRefusesANewerSchemaWithAnInstruction(t *testing.T) {
	e := themeParityErrorsOf(t, themeParitySchemaTierB(map[string]any{"schema": float64(SchemaVersion + 1)}))
	themeMatches(t, "schema", e["schema"], `Update aria\.fm`)
}

// it("refuses anything that is not an object")
//
// As encoding/json decodes them: null, 42, "a theme" and []. A decoded
// document has no undefined; a nil map is the nearest thing, and reads as
// an object with nothing in it.
func TestParseRefusesAnythingThatIsNotAnObject(t *testing.T) {
	for _, bad := range []any{nil, float64(42), "a theme", []any{}, map[string]any(nil)} {
		if _, errs := ParseTheme(bad); len(errs) == 0 {
			t.Errorf("%#v parsed as a theme", bad)
		}
	}
}

// it("does not throw on hostile input")
func TestParseDoesNotThrowOnHostileInput(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("parseTheme panicked: %v", r)
		}
	}()
	ParseTheme(map[string]any{"schema": float64(1), "tokens": float64(5), "anchors": "no", "tier": map[string]any{}})
}

// inferMode

// it("is not called during parsing")
func TestInferModeIsNotCalledDuringParsing(t *testing.T) {
	e := themeParityErrorsOf(t, themeParitySchemaTierB(map[string]any{"mode": nil}))
	themeMatches(t, "mode", e["mode"], `inferMode`)
}

// it("reads real palette backgrounds the way a human would")
func TestInferModeReadsRealPaletteBackgrounds(t *testing.T) {
	for bg, want := range map[string]string{
		"#000000": "dark",
		"#1e1e2e": "dark",  // Catppuccin Mocha
		"#2d353b": "dark",  // Everforest, the lightest dark
		"#faf4ed": "light", // Rosé Pine Dawn
		"#ffffff": "light",
	} {
		if got := InferMode(bg); got != want {
			t.Errorf("%s reads %s, want %s", bg, got, want)
		}
	}
}

// it("expands three-digit hex")
func TestInferModeExpandsThreeDigitHex(t *testing.T) {
	if a, b := Luminance(ParseHex("#fff")), Luminance(ParseHex("#ffffff")); !themeCloseTo(a, b, 10) {
		t.Errorf("#fff is %v, #ffffff %v", a, b)
	}
	if got := InferMode("#000"); got != "dark" {
		t.Errorf("#000 reads %s", got)
	}
}

// parseTheme answers as schema.ts does, document for document
// (aria.fm-i24e.19.50). testdata/themeschema/parse_ts.json is what the
// TypeScript says: each case is a JSON text, put through JSON.parse and
// lib/theme/schema.ts's parseTheme under bun, with the ok, errors and doc it
// returned. To remake it, extract the TSX as PARITY.md's "Scripted checks"
// says and run each case's json through parseTheme again.
func TestParseThemeAnswersAsSchemaTS(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "themeschema", "parse_ts.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		JSON   string
		OK     bool
		Errors []struct{ Field, Message string }
		Doc    struct {
			Slug, Name, Author, Mode, Tier, Source, Accent string
			Tokens                                         map[string]string
			Anchors                                        struct{ Background, Foreground, Destructive, Warning string }
		}
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 100 {
		t.Fatalf("only %d cases in the TypeScript's answers", len(cases))
	}
	differ := 0
	for _, c := range cases {
		var input any
		if err := json.Unmarshal([]byte(c.JSON), &input); err != nil {
			t.Fatalf("%s: %v", c.JSON, err)
		}
		doc, errs := ParseTheme(input)
		var got, want []string
		for _, e := range errs {
			got = append(got, e.Field+": "+e.Message)
		}
		for _, e := range c.Errors {
			want = append(want, e.Field+": "+e.Message)
		}
		if !slices.Equal(got, want) {
			differ++
			t.Errorf("%s\n   ts %q\n   go %q", c.JSON, want, got)
			continue
		}
		if !c.OK {
			continue
		}
		d := c.Doc
		same := doc.Slug == d.Slug && doc.Name == d.Name && doc.Author == d.Author && doc.Mode == d.Mode &&
			doc.Tier == d.Tier && doc.Source == d.Source && doc.Accent == d.Accent &&
			doc.Anchors == ThemeAnchors{d.Anchors.Background, d.Anchors.Foreground, d.Anchors.Destructive, d.Anchors.Warning} &&
			maps.Equal(doc.Tokens, d.Tokens)
		if !same {
			differ++
			t.Errorf("%s\n   ts %+v\n   go %+v", c.JSON, d, doc)
		}
	}
	if differ > 0 {
		t.Errorf("%d of %d documents are answered differently from schema.ts", differ, len(cases))
	}
}
