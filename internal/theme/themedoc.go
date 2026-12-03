package theme

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// The token vocabulary a theme document speaks (lib/theme/tokens.ts,
// aria.fm-mr9y) and the document itself (lib/theme/schema.ts): one shape
// for every provider and every fidelity tier.
//
// parseTheme never throws and never half-accepts. It returns every problem,
// each naming its field, so the editor can show it by the control that
// caused it (aria.fm-prdz).

// SchemaVersion is the on-disk format of <config>/aria.fm/themes/<slug>.json
// and of an import or export.
const SchemaVersion = 1

// ThemeTokens are the tokens a theme document may set, in the order the
// derived palette is written.
var ThemeTokens = []string{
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

// BrandTokens are the tokens a theme may NOT set (docs/theming.md, "The
// brand is not themeable"). Held fixed, the rose clears 3:1 on every
// catalog palette. A document naming one is rejected, not ignored;
// aria.fm-8tg5.1 is the opt-in that lets the theme's accent through.
var BrandTokens = []string{"primary", "primary-hover", "primary-foreground", "ring"}

func IsThemeToken(name string) bool { return Contains(ThemeTokens, name) }
func IsBrandToken(name string) bool { return Contains(BrandTokens, name) }

func Contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// ThemeAnchors is what a tier B or C document gives derive to work from.
// destructive and warning are optional: derive has defaults for both.
type ThemeAnchors struct {
	Background  string
	Foreground  string
	Destructive string
	Warning     string
}

// ThemeDoc is one theme, whatever supplied it.
//
//   - tier "A" authored every token by hand, for total control.
//   - tier "B" gives anchors only and derive fills the rest. Every built-in
//     ships this way (themecatalog.go), and it is the custom editor's
//     default.
//   - tier "C" is an imported palette (Omarchy, base16, a pasted terminal
//     theme), fully derived. Same as B to the parser; the tier records
//     where it came from.
type ThemeDoc struct {
	Schema int
	Slug   string
	Name   string
	Author string
	Mode   string // "dark" | "light"
	Tier   string // "A" | "B" | "C"
	Source string // "builtin" | "custom" | "omarchy" | "import"
	// Tokens is tier A's whole palette; anchors is tier B's and C's.
	Tokens  map[string]string
	Anchors ThemeAnchors
	// Accent is the palette's own, kept but NOT applied until
	// aria.fm-8tg5.1, so turning that on doesn't mean re-reading the source.
	Accent string
}

// themeError is one problem with a document. field is a dotted path, as
// "tokens.card", which the editor keys its inline errors off.
type themeError struct {
	Field   string
	Message string
}

// HexPattern is the only accepted form: every palette aria.fm ingests is
// already hex.
var (
	HexPattern  = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
	slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
)

// InferMode guesses a palette's mode from its background.
//
// NOT called while parsing, where mode is required. For the import path
// (aria.fm-1hdg), where a pasted palette never declared one.
func InferMode(background string) string {
	if Luminance(ParseHex(background)) > 0.18 {
		return "light"
	}
	return "dark"
}

// themeSources is every provider a document may name.
var themeSources = []string{"builtin", "custom", "omarchy", "import"}

// ParseTheme checks a decoded document, reporting every problem rather than
// the first, and answers as lib/theme/schema.ts's ParseTheme does, message
// for message (aria.fm-i24e.19.50). input is what encoding/json decodes a
// document into, which is what JSON.parse handed schema.ts: an object is a
// map[string]any, and anything else is refused by name.
//
// One thing the decoded map cannot carry is the order of an object's keys,
// so tier A's "not a token aria.fm has" errors come in no fixed order where
// schema.ts reported them in the document's.
func ParseTheme(input any) (ThemeDoc, []themeError) {
	var errs []themeError

	doc0, ok := input.(map[string]any)
	if !ok {
		return ThemeDoc{}, []themeError{{Field: "", Message: "expected an object, got " + jsValue{input, true}.describe()}}
	}
	field := func(key string) jsValue { return fieldOf(doc0, key) }

	// Version first: everything below assumes this shape, so a future
	// document must be refused rather than misread as a broken current one.
	// Strictly the number 1, as `input.schema !== SCHEMA_VERSION` is: 1.5
	// is a newer schema, not this one rounded.
	if n, isNumber := field("schema").v.(float64); !isNumber || n != SchemaVersion {
		msg := fmt.Sprintf("expected schema %d, got %s", SchemaVersion, field("schema").describe())
		if isNumber && n > SchemaVersion {
			msg = fmt.Sprintf("written for schema %s; this build understands %d. Update aria.fm.", jsNumber(n), SchemaVersion)
		}
		return ThemeDoc{}, []themeError{{Field: "schema", Message: msg}}
	}

	slug, _ := field("slug").v.(string)
	if !slugPattern.MatchString(slug) {
		errs = append(errs, themeError{"slug", "expected lowercase words joined by hyphens, got " + field("slug").describe()})
	}
	name, _ := field("name").v.(string)
	name = strings.TrimSpace(name)
	if name == "" {
		errs = append(errs, themeError{"name", "a theme needs a name to appear in the list"})
	}
	mode, _ := field("mode").v.(string)
	if mode != "dark" && mode != "light" {
		errs = append(errs, themeError{"mode", `expected "dark" or "light", got ` + field("mode").describe() + ". inferMode() can guess it from a background."})
	}
	tier, _ := field("tier").v.(string)
	if tier != "A" && tier != "B" && tier != "C" {
		errs = append(errs, themeError{"tier", `expected "A", "B" or "C", got ` + field("tier").describe()})
	}
	source, _ := field("source").v.(string)
	if !Contains(themeSources, source) {
		errs = append(errs, themeError{"source", "expected one of " + strings.Join(themeSources, ", ") + ", got " + field("source").describe()})
	}

	rawTokens, hasTokens := field("tokens").v.(map[string]any)
	// Brand constants, wherever they were written. Checked before the tier
	// split so the message is the same whether they landed in tokens or at
	// the root.
	for _, brand := range BrandTokens {
		_, inTokens := rawTokens[brand]
		_, atRoot := doc0[brand]
		if inTokens || atRoot {
			where := brand
			if inTokens {
				where = "tokens." + brand
			}
			errs = append(errs, themeError{where, brand + ` is aria.fm's brand and is not themeable. Turn on "use the theme's accent" in Appearance to let a palette drive it.`})
		}
	}

	doc := ThemeDoc{Schema: SchemaVersion, Slug: slug, Name: name, Mode: mode, Tier: tier, Source: source}
	if a, ok := field("author").v.(string); ok {
		doc.Author = a
	}

	switch tier {
	case "A":
		if !hasTokens {
			errs = append(errs, themeError{"tokens", "tier A specifies every token, so tokens is required; got " + field("tokens").describe()})
			break
		}
		out := map[string]string{}
		for _, t := range ThemeTokens {
			if v, err := checkColor(fieldOf(rawTokens, t), "tokens."+t); err != nil {
				errs = append(errs, *err)
			} else {
				out[t] = v
			}
		}
		for key := range rawTokens {
			if !IsThemeToken(key) && !IsBrandToken(key) {
				errs = append(errs, themeError{"tokens." + key, "not a token aria.fm has"})
			}
		}
		doc.Tokens = out
	case "B", "C":
		raw, ok := field("anchors").v.(map[string]any)
		if !ok {
			errs = append(errs, themeError{"anchors", "tier " + tier + " derives the palette from anchors, so anchors is required; got " + field("anchors").describe()})
		} else {
			bg, bgErr := checkColor(fieldOf(raw, "background"), "anchors.background")
			fg, fgErr := checkColor(fieldOf(raw, "foreground"), "anchors.foreground")
			var a ThemeAnchors
			if bgErr != nil {
				errs = append(errs, *bgErr)
			}
			if fgErr != nil {
				errs = append(errs, *fgErr)
			}
			// Optional, but only by being left out: a null is a value, and
			// not a colour (`!== undefined`).
			for _, opt := range []struct {
				key   string
				field *string
			}{{"destructive", &a.Destructive}, {"warning", &a.Warning}} {
				value := fieldOf(raw, opt.key)
				if !value.defined {
					continue
				}
				v, err := checkColor(value, "anchors."+opt.key)
				if err != nil {
					errs = append(errs, *err)
					continue
				}
				*opt.field = v
			}
			if bgErr == nil && fgErr == nil {
				a.Background, a.Foreground = bg, fg
				doc.Anchors = a
			}
		}
		if hasTokens {
			errs = append(errs, themeError{"tokens", "tier " + tier + " derives its tokens; move them to anchors or declare tier A"})
		}
	}

	if accent := field("accent"); accent.defined {
		v, err := checkColor(accent, "accent")
		if err != nil {
			errs = append(errs, *err)
		} else {
			doc.Accent = v
		}
	}

	if len(errs) > 0 {
		return ThemeDoc{}, errs
	}
	return doc, nil
}

func checkColor(value jsValue, field string) (string, *themeError) {
	s, ok := value.v.(string)
	if !ok || !HexPattern.MatchString(s) {
		return "", &themeError{field, "expected a hex colour like #1e1e2e, got " + value.describe()}
	}
	return s, nil
}

// jsValue is a field as schema.ts saw it: undefined when the object has no
// such key, which is not the same answer as a null.
type jsValue struct {
	v       any
	defined bool
}

func fieldOf(object map[string]any, key string) jsValue {
	v, ok := object[key]
	return jsValue{v, ok}
}

// describe names a value the way the message reads best, as schema.ts's
// describe does.
func (j jsValue) describe() string {
	if !j.defined {
		return "nothing"
	}
	switch t := j.v.(type) {
	case string:
		return jsQuote(t)
	case nil:
		return "null"
	case []any:
		return "an array"
	case map[string]any:
		return "an object"
	case float64:
		return jsNumber(t)
	}
	return fmt.Sprintf("%v", j.v)
}

// jsQuote is JSON.stringify of a string: the quote, the backslash and the
// control characters escaped, and nothing else.
func jsQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// jsNumber is String(n) for a finite number: the shortest digits that read
// back as n, written out in full from 1e-6 up to 1e21 and with an exponent
// outside that.
func jsNumber(n float64) string {
	if n == 0 {
		return "0"
	}
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	// d.ddde±xx: the digits, and the place of the decimal point after the
	// first of them.
	mantissa, exponent, _ := strings.Cut(strconv.FormatFloat(n, 'e', -1, 64), "e")
	digits := strings.Replace(mantissa, ".", "", 1)
	exp, _ := strconv.Atoi(exponent)
	point := exp + 1 // digits before the decimal point
	switch {
	case len(digits) <= point && point <= 21:
		return sign + digits + strings.Repeat("0", point-len(digits))
	case 0 < point && point <= 21:
		return sign + digits[:point] + "." + digits[point:]
	case -6 < point && point <= 0:
		return sign + "0." + strings.Repeat("0", -point) + digits
	}
	out := digits[:1]
	if len(digits) > 1 {
		out += "." + digits[1:]
	}
	if exp < 0 {
		return sign + out + "e-" + strconv.Itoa(-exp)
	}
	return sign + out + "e+" + strconv.Itoa(exp)
}
