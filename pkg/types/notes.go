package types

import (
	"encoding/json"
	"html"
	"regexp"
	"strings"
)

// What a podcast or an episode says of itself comes twice: as text on one
// line, and as HTML, which alone has the line breaks (aria.fm-4ppe.3).
// Description is made of the HTML where there is any.

var (
	noteTag   = regexp.MustCompile(`(?is)<!--.*?-->|<(/?)([a-z][a-z0-9]*)((?:"[^"]*"|'[^']*'|[^'">])*)>`)
	noteHref  = regexp.MustCompile(`(?is)(?:^|\s)href\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	noteSpace = regexp.MustCompile(`[\s\x{00a0}]+`)
	noteEmpty = regexp.MustCompile(`(?is)<p\b[^>]*>(?:\s|&nbsp;|<br\s*/?>)*</p>`)
	noteGaps  = regexp.MustCompile(`\n{3,}`)
)

// notesText is a description in HTML as text with its lines. A link is
// followed by its address, unless its words are the address.
//
// Some write each line as a paragraph and leave empty ones between the
// parts, others write paragraphs. An empty one tells the first kind, whose
// lines are kept together.
func notesText(s string) string {
	para := "\n\n"
	if noteEmpty.MatchString(s) {
		para = "\n"
	}
	var out strings.Builder
	words := func(t string) { out.WriteString(noteSpace.ReplaceAllString(html.UnescapeString(t), " ")) }
	at, href, from := 0, "", 0
	for _, m := range noteTag.FindAllStringSubmatchIndex(s, -1) {
		words(s[at:m[0]])
		at = m[1]
		if m[4] < 0 {
			continue // a comment
		}
		closes := m[2] < m[3]
		switch strings.ToLower(s[m[4]:m[5]]) {
		case "br", "div", "tr":
			if !closes {
				out.WriteString("\n")
			}
		case "p", "ul", "ol", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote":
			if closes {
				out.WriteString(para)
			}
		case "li":
			if closes {
				out.WriteString("\n")
			} else {
				out.WriteString("• ")
			}
		case "a":
			if !closes {
				href, from = "", out.Len()
				if h := noteHref.FindStringSubmatch(s[m[6]:m[7]]); h != nil {
					href = strings.TrimSpace(html.UnescapeString(h[1] + h[2] + h[3]))
				}
				continue
			}
			if low := strings.ToLower(href); strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
				said := strings.TrimSpace(out.String()[from:])
				if !strings.Contains(said, "://") && !strings.HasPrefix(strings.ToLower(said), "www.") {
					out.WriteString(" " + href + " ")
				}
			}
			href = ""
		}
	}
	words(s[at:])
	lines := strings.Split(out.String(), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(noteSpace.ReplaceAllString(l, " "))
	}
	return strings.TrimSpace(noteGaps.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}

// notesOf is the description in what the service sent: the HTML's text, or
// plain where it has none.
func notesOf(b []byte, plain string) (string, error) {
	var v struct {
		HTML string `json:"html_description"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return "", err
	}
	if t := notesText(v.HTML); t != "" {
		return t, nil
	}
	return plain, nil
}

// UnmarshalJSON reads a podcast, its description with its lines.
func (s *Show) UnmarshalJSON(b []byte) (err error) {
	type plain Show
	if err := json.Unmarshal(b, (*plain)(s)); err != nil {
		return err
	}
	s.Description, err = notesOf(b, s.Description)
	return err
}

// UnmarshalJSON reads an episode, its description with its lines.
func (e *Episode) UnmarshalJSON(b []byte) (err error) {
	type plain Episode
	if err := json.Unmarshal(b, (*plain)(e)); err != nil {
		return err
	}
	e.Description, err = notesOf(b, e.Description)
	return err
}
