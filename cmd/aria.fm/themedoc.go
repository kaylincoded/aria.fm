package main

import (
	"fmt"
	"regexp"
	"strings"
)

// The token vocabulary a theme document speaks (lib/theme/tokens.ts,
// aria.fm-mr9y) and the document itself (lib/theme/schema.ts): one shape
// for every provider and every fidelity tier.
//
// parseTheme never throws and never half-accepts. It returns every problem,
// each naming its field, so the editor can show it by the control that
// caused it (aria.fm-prdz).

// schemaVersion is the on-disk format of <config>/aria.fm/themes/<slug>.json
// and of an import or export.
const schemaVersion = 1

// themeTokens are the tokens a theme document may set, in the order the
// derived palette is written.
var themeTokens = []string{
	"background",
	"foreground",
	"card",
	"card-foreground",
	"popover",
	"popover-foreground",
	"muted",
	"muted-foreground",
	"secondary",
	"secondary-foreground",
	"secondary-press",
	"accent",
	"accent-foreground",
	"border",
	"border-hover",
	"input",
	"warning",
	"destructive",
	"destructive-foreground",
	"scrim",
	"scrim-artwork",
	"on-artwork",
	"mark",
	"mark-dot",
}

// brandTokens are the tokens a theme may NOT set (docs/theming.md, "The
// brand is not themeable"). Held fixed, the rose clears 3:1 on every
// catalog palette. A document naming one is rejected, not ignored;
// aria.fm-8tg5.1 is the opt-in that lets the theme's accent through.
var brandTokens = []string{"primary", "primary-hover", "primary-foreground", "ring"}

func isThemeToken(name string) bool { return contains(themeTokens, name) }
func isBrandToken(name string) bool { return contains(brandTokens, name) }

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// themeAnchors is what a tier B or C document gives derive to work from.
// destructive and warning are optional: derive has defaults for both.
type themeAnchors struct {
	background  string
	foreground  string
	destructive string
	warning     string
}

// themeDoc is one theme, whatever supplied it.
//
//   - tier "A" authored every token by hand, for total control.
//   - tier "B" gives anchors only and derive fills the rest. Every built-in
//     ships this way (themecatalog.go), and it is the custom editor's
//     default.
//   - tier "C" is an imported palette (Omarchy, base16, a pasted terminal
//     theme), fully derived. Same as B to the parser; the tier records
//     where it came from.
type themeDoc struct {
	schema int
	slug   string
	name   string
	author string
	mode   string // "dark" | "light"
	tier   string // "A" | "B" | "C"
	source string // "builtin" | "custom" | "omarchy" | "import"
	// tokens is tier A's whole palette; anchors is tier B's and C's.
	tokens  map[string]string
	anchors themeAnchors
	// accent is the palette's own, kept but NOT applied until
	// aria.fm-8tg5.1, so turning that on doesn't mean re-reading the source.
	accent string
}

// themeError is one problem with a document. field is a dotted path, as
// "tokens.card", which the editor keys its inline errors off.
type themeError struct {
	field   string
	message string
}

// hexPattern is the only accepted form: every palette aria.fm ingests is
// already hex.
var (
	hexPattern  = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
	slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
)

// inferMode guesses a palette's mode from its background.
//
// NOT called while parsing, where mode is required. For the import path
// (aria.fm-1hdg), where a pasted palette never declared one.
func inferMode(background string) string {
	if luminance(parseHex(background)) > 0.18 {
		return "light"
	}
	return "dark"
}

// themeSources is every provider a document may name.
var themeSources = []string{"builtin", "custom", "omarchy", "import"}

// parseTheme checks a decoded document, reporting every problem rather than
// the first. Go decodes JSON into the map below, so a missing field and a
// field of the wrong type both arrive here as "nothing" or a value that
// isn't a string, exactly as the TS sees them.
func parseTheme(input map[string]any) (themeDoc, []themeError) {
	var errs []themeError

	// Version first: everything below assumes this shape, so a future
	// document must be refused rather than misread as a broken current one.
	if n, ok := number(input["schema"]); !ok || int(n) != schemaVersion {
		msg := fmt.Sprintf("expected schema %d, got %s", schemaVersion, describe(input["schema"]))
		if ok && int(n) > schemaVersion {
			msg = fmt.Sprintf("written for schema %d; this build understands %d. Update aria.fm.", int(n), schemaVersion)
		}
		return themeDoc{}, []themeError{{field: "schema", message: msg}}
	}

	slug, _ := input["slug"].(string)
	if !slugPattern.MatchString(slug) {
		errs = append(errs, themeError{"slug", "expected lowercase words joined by hyphens, got " + describe(input["slug"])})
	}
	name, _ := input["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		errs = append(errs, themeError{"name", "a theme needs a name to appear in the list"})
	}
	mode, _ := input["mode"].(string)
	if mode != "dark" && mode != "light" {
		errs = append(errs, themeError{"mode", `expected "dark" or "light", got ` + describe(input["mode"]) + ". inferMode can guess it from a background."})
	}
	tier, _ := input["tier"].(string)
	if tier != "A" && tier != "B" && tier != "C" {
		errs = append(errs, themeError{"tier", `expected "A", "B" or "C", got ` + describe(input["tier"])})
	}
	source, _ := input["source"].(string)
	if !contains(themeSources, source) {
		errs = append(errs, themeError{"source", "expected one of " + strings.Join(themeSources, ", ") + ", got " + describe(input["source"])})
	}

	rawTokens, hasTokens := input["tokens"].(map[string]any)
	// Brand constants, wherever they were written. Checked before the tier
	// split so the message is the same whether they landed in tokens or at
	// the root.
	for _, brand := range brandTokens {
		_, inTokens := rawTokens[brand]
		_, atRoot := input[brand]
		if inTokens || atRoot {
			field := brand
			if inTokens {
				field = "tokens." + brand
			}
			errs = append(errs, themeError{field, brand + ` is aria.fm's brand and is not themeable. Turn on "use the theme's accent" in Appearance to let a palette drive it.`})
		}
	}

	doc := themeDoc{schema: schemaVersion, slug: slug, name: name, mode: mode, tier: tier, source: source}
	if a, ok := input["author"].(string); ok {
		doc.author = a
	}

	switch tier {
	case "A":
		if !hasTokens {
			errs = append(errs, themeError{"tokens", "tier A specifies every token, so tokens is required; got " + describe(input["tokens"])})
			break
		}
		out := map[string]string{}
		for _, t := range themeTokens {
			if v, err := checkColor(rawTokens[t], "tokens."+t); err != nil {
				errs = append(errs, *err)
			} else {
				out[t] = v
			}
		}
		for key := range rawTokens {
			if !isThemeToken(key) && !isBrandToken(key) {
				errs = append(errs, themeError{"tokens." + key, "not a token aria.fm has"})
			}
		}
		doc.tokens = out
	case "B", "C":
		raw, ok := input["anchors"].(map[string]any)
		if !ok {
			errs = append(errs, themeError{"anchors", "tier " + tier + " derives the palette from anchors, so anchors is required; got " + describe(input["anchors"])})
		} else {
			bg, bgErr := checkColor(raw["background"], "anchors.background")
			fg, fgErr := checkColor(raw["foreground"], "anchors.foreground")
			var a themeAnchors
			if bgErr != nil {
				errs = append(errs, *bgErr)
			}
			if fgErr != nil {
				errs = append(errs, *fgErr)
			}
			for _, opt := range []struct {
				key   string
				field *string
			}{{"destructive", &a.destructive}, {"warning", &a.warning}} {
				if raw[opt.key] == nil {
					continue
				}
				v, err := checkColor(raw[opt.key], "anchors."+opt.key)
				if err != nil {
					errs = append(errs, *err)
					continue
				}
				*opt.field = v
			}
			if bgErr == nil && fgErr == nil {
				a.background, a.foreground = bg, fg
				doc.anchors = a
			}
		}
		if hasTokens {
			errs = append(errs, themeError{"tokens", "tier " + tier + " derives its tokens; move them to anchors or declare tier A"})
		}
	}

	if input["accent"] != nil {
		v, err := checkColor(input["accent"], "accent")
		if err != nil {
			errs = append(errs, *err)
		} else {
			doc.accent = v
		}
	}

	if len(errs) > 0 {
		return themeDoc{}, errs
	}
	return doc, nil
}

func checkColor(value any, field string) (string, *themeError) {
	s, ok := value.(string)
	if !ok || !hexPattern.MatchString(s) {
		return "", &themeError{field, "expected a hex colour like #1e1e2e, got " + describe(value)}
	}
	return s, nil
}

// describe names a value the way the message reads best, as the TS's does.
func describe(v any) string {
	switch t := v.(type) {
	case string:
		return `"` + t + `"`
	case nil:
		return "nothing"
	case []any:
		return "an array"
	case map[string]any:
		return "an object"
	case float64:
		return strings.TrimSuffix(fmt.Sprintf("%v", t), ".0")
	}
	return fmt.Sprintf("%v", v)
}

func number(v any) (float64, bool) {
	n, ok := v.(float64)
	return n, ok
}
