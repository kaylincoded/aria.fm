package window

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// What a podcast or an episode says of itself (aria.fm-4ppe.3).
// It is text in lines with the addresses written out (types.Episode). An
// address on a line of its own is a link like an artist's and goes beside
// the text, under the name the line above gives it; one inside a sentence
// stays there and can be pressed, as can a time in an episode's notes.

// noteLinks are the addresses under one name, "" for no name of their own.
type noteLinks struct {
	name  string
	links []types.ArtistLink
}

// notes is a description taken apart.
type notes struct {
	paras []string
	links []noteLinks
}

func (n notes) empty() bool { return len(n.paras) == 0 && len(n.links) == 0 }

var (
	noteURL   = regexp.MustCompile(`(?i)\b(?:https?://|www\.)[^\s<>"“”]+`)
	noteTime  = regexp.MustCompile(`\b(?:\d{1,2}:)?[0-5]?\d:[0-5]\d\b`)
	lineLabel = regexp.MustCompile(`^([^:]{1,40}):?$`)
	labelURL  = regexp.MustCompile(`(?i)^([^:]{0,40}?)[\s:–-]*((?:https?://|www\.)\S+)$`)
)

// parseNotes takes a description apart. A bare address begins or goes on
// with a group of links; a short line that has addresses under it names them,
// where it ends in a colon or begins its part of the text. In a group that
// has a name a line that ends in a colon names the address under it.
func parseNotes(text string) notes {
	var out notes
	var para []string
	flush := func() {
		if len(para) > 0 {
			out.paras = append(out.paras, strings.Join(para, "\n"))
			para = nil
		}
	}
	group := func(name string) *noteLinks {
		for i := range out.links {
			if out.links[i].name == name {
				return &out.links[i]
			}
		}
		out.links = append(out.links, noteLinks{name: name})
		return &out.links[len(out.links)-1]
	}
	lines := strings.Split(html.UnescapeString(strings.ReplaceAll(text, "\r\n", "\n")), "\n")
	bare := func(i int) (label, link string) {
		if i >= len(lines) {
			return "", ""
		}
		m := labelURL.FindStringSubmatch(strings.TrimSpace(lines[i]))
		if m == nil {
			return "", ""
		}
		link = trimURL(m[2])
		if _, ok := webLink(link); !ok {
			return "", ""
		}
		return strings.TrimSpace(m[1]), link
	}
	short := func(l string) string {
		if m := lineLabel.FindStringSubmatch(l); m != nil {
			return strings.TrimSpace(m[1])
		}
		return ""
	}
	name, called := "", ""
	for i := range lines {
		l := strings.TrimSpace(lines[i])
		if l == "" {
			flush()
			name, called = "", ""
			continue
		}
		if label, link := bare(i); link != "" {
			to, _ := webLink(link)
			at := linkName(to)
			switch {
			case strings.HasSuffix(label, "."):
				// A sentence with an address after it, and not its name.
				para = append(para, label)
			case label != "":
				at = label
			case called != "":
				at = called
			}
			called = ""
			g := group(name)
			g.links = append(g.links, types.ArtistLink{Name: at, URL: to})
			continue
		}
		colon := strings.HasSuffix(l, ":")
		label, next := bare(i + 1)
		if colon && next != "" && short(l) != "" {
			if name != "" && label == "" {
				called = short(l)
				continue
			}
			flush()
			name = short(l)
			continue
		}
		if next == "" && i+1 < len(lines) && strings.HasSuffix(strings.TrimSpace(lines[i+1]), ":") {
			label, next = bare(i + 2)
			if label != "" {
				next = ""
			}
		}
		if begins := i == 0 || strings.TrimSpace(lines[i-1]) == ""; begins && next != "" && short(l) != "" && !strings.ContainsAny(l[len(l)-1:], ".!?,;:") {
			flush()
			name = short(l)
			continue
		}
		name, called = "", ""
		para = append(para, l)
	}
	flush()
	// Those with no name of their own come first.
	for i := range out.links {
		if out.links[i].name == "" && i > 0 {
			g := out.links[i]
			copy(out.links[1:i+1], out.links[:i])
			out.links[0] = g
		}
	}
	return out
}

// noteLines are the lines of a description that say something: not blank,
// and not an address alone.
func noteLines(text string) []string {
	var out []string
	for _, p := range parseNotes(text).paras {
		out = append(out, strings.Split(p, "\n")...)
	}
	return out
}

// trimURL takes off what a sentence puts after an address: its full stop,
// and a bracket the address did not open.
func trimURL(u string) string {
	for {
		t := strings.TrimRight(u, ".,;:!?'’")
		if strings.HasSuffix(t, ")") && strings.Count(t, ")") > strings.Count(t, "(") {
			t = strings.TrimSuffix(t, ")")
		}
		if t == u {
			return u
		}
		u = t
	}
}

// webLink is an address as the browser is given it. Only a web page is one.
func webLink(u string) (string, bool) {
	if len(u) >= 4 && strings.EqualFold(u[:4], "www.") {
		u = "https://" + u
	}
	p, err := url.Parse(u)
	if err != nil || p.Host == "" || !strings.Contains(p.Host, ".") || p.Scheme != "http" && p.Scheme != "https" {
		return "", false
	}
	return u, true
}

// linkName is what a link is called: the service it is on, else the host.
func linkName(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return u
	}
	host := strings.TrimPrefix(strings.ToLower(p.Hostname()), "www.")
	for _, svc := range [][2]string{
		{"instagram.com", "Instagram"}, {"patreon.com", "Patreon"}, {"tiktok.com", "TikTok"}, {"twitter.com", "X"}, {"x.com", "X"},
		{"youtube.com", "YouTube"}, {"youtu.be", "YouTube"}, {"facebook.com", "Facebook"}, {"discord.gg", "Discord"}, {"discord.com", "Discord"},
	} {
		if host == svc[0] || strings.HasSuffix(host, "."+svc[0]) {
			return svc[1]
		}
	}
	return host
}

// noteRun is a stretch of a paragraph: plain, an address, or a time.
type noteRun struct {
	text string
	url  string
	ms   int // -1: no time
}

// noteRuns takes a paragraph apart. A time is one within an episode dur
// long; 0 reads none.
func noteRuns(text string, dur int) []noteRun {
	var out []noteRun
	plain := func(t string) {
		for t != "" {
			loc := noteTime.FindStringIndex(t)
			if loc == nil || dur <= 0 {
				break
			}
			ms := clockMs(t[loc[0]:loc[1]])
			if loc[0] > 0 {
				out = append(out, noteRun{text: t[:loc[0]], ms: -1})
			}
			if ms >= dur {
				ms = -1
			}
			out = append(out, noteRun{text: t[loc[0]:loc[1]], ms: ms})
			t = t[loc[1]:]
		}
		if t != "" {
			out = append(out, noteRun{text: t, ms: -1})
		}
	}
	at := 0
	for _, loc := range noteURL.FindAllStringIndex(text, -1) {
		u := trimURL(text[loc[0]:loc[1]])
		to, ok := webLink(u)
		if !ok {
			continue
		}
		plain(text[at:loc[0]])
		out = append(out, noteRun{text: u, url: to, ms: -1})
		at = loc[0] + len(u)
	}
	plain(text[at:])
	return out
}

// clockMs reads 1:02:03 or 12:34.
func clockMs(t string) int {
	sec := 0
	for _, p := range strings.Split(t, ":") {
		sec = sec*60 + atoiOr(p, 0)
	}
	return sec * 1000
}

// noteText are the runs of a paragraph inside a RichText. play, given,
// plays the episode from a time pressed.
func (s *Shell) noteText(text string, dur int, play func(ms int)) {
	k := &s.k
	for _, r := range noteRuns(text, dur) {
		run := ui.Text(r.text)
		var press func()
		switch {
		case r.url != "":
			press = func() { openLink(r.url) }
		case r.ms >= 0 && play != nil:
			press = func() { play(r.ms) }
		default:
			continue
		}
		run.Style(style.Underline(true), s.themed(func() style.Attr {
			return style.Of(style.TextColor(k.Foreground), style.DecorationColor(theme.WithAlpha(k.Foreground, 0.3)), style.Hover(style.DecorationColor(k.Foreground)))
		})).OnClick(s.act(press))
	}
}

// notesOpts is what the panel of notes shows past them.
type notesOpts struct {
	by   string // the line under them, as "Published by X"
	dur  int
	play func(ms int)
	// open is whether long notes are shown whole where the page has one
	// column.
	open *bool
}

// notesPanel is the panel of notes, set as the artist's About is: the text,
// and the links beside it, or under it where there is no room. room is the
// panel's width.
func (s *Shell) notesPanel(key, hero string, stage func() ui.Rect, room float32, n notes, o notesOpts) {
	pad := float32(24)
	if s.winW < bpSM {
		pad = 16
	}
	inner := room - 2 - 2*pad
	beside := len(n.paras) > 0 && len(n.links) > 0 && inner-aboutRail-aboutGap >= aboutBioMin
	s.frostPanel(key, hero, stage, pad, func() {
		if beside {
			ui.Row().Style(style.Gap(aboutGap), style.Align(style.Start)).Children(func() {
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() { s.notesText(n, o, 0) })
				ui.Column().Style(style.Width(aboutRail), style.NoShrink(true)).Children(func() { s.notesLinks(n.links, false) })
			})
			return
		}
		s.notesText(n, o, min(inner, aboutBioMax))
		if len(n.links) > 0 {
			gap := float32(20)
			if len(n.paras) == 0 && o.by == "" {
				gap = 0
			}
			ui.Column().Style(style.Margin(gap, 0, 0, 0)).Children(func() { s.notesLinks(n.links, true) })
		}
	})
}

// notesText is the text, cut as bioCut cuts a biography where room is given.
func (s *Shell) notesText(n notes, o notesOpts, room float32) {
	k := &s.k
	shown, last, long := len(n.paras), 0, false
	if room > 0 && o.open != nil {
		bio := make([]types.BioParagraph, len(n.paras))
		for i, p := range n.paras {
			bio[i] = types.BioParagraph{{Text: p}}
		}
		var cutN, cutLast int
		cutN, cutLast, long = bioCut(bio, func(p types.BioParagraph) int { return bioLines(p, room) })
		if long && !*o.open {
			shown, last = cutN, cutLast
		}
	}
	ui.Column().Key("notes").Style(style.Gap(bioParaGap), style.MaxWidth(aboutBioMax)).Children(func() {
		for i, p := range n.paras[:shown] {
			para := bioSize.on(ui.RichText(func() { s.noteText(p, o.dur, o.play) }).Key(i)).Style(style.MinWidth(0),
				style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.85) })))
			if last > 0 && i == shown-1 {
				para.Style(style.MaxLines(last))
			}
		}
		if o.by != "" && last == 0 {
			text13.on(ui.Text(o.by)).Style(style.LineHeight(18/text13.px), style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
		}
	})
	if long {
		label := "Read more"
		if *o.open {
			label = "Show less"
		}
		s.outlinePill("notes-more", label).Style(style.Margin(12, 0, 0, 0)).OnClick(s.act(func() { *o.open = !*o.open }))
	}
}

// notesLinks are the links, each group under its name: one under the other,
// or for flat, in rows.
func (s *Shell) notesLinks(groups []noteLinks, flat bool) {
	k := &s.k
	for i, g := range groups {
		col := ui.Column().Key("links-" + itoa(i))
		if i > 0 {
			col.Style(style.Margin(at(flat, 20, 28), 0, 0, 0))
		}
		col.Children(func() {
			name := g.name
			if name == "" {
				name = "Links"
			}
			text13.on(ui.Text(name)).Style(style.LineHeight(18/text13.px), style.TextColor(s.color(func() style.Color { return k.MutedForeground })), style.Margin(0, 0, 7, 0))
			if flat {
				ui.Row().Style(style.Gap(18), style.Wrap(true)).Children(func() { s.artistLinksOut(g.links, true) })
				return
			}
			ui.Column().Style(style.Gap(cityLine-textSM.line), style.Align(style.Start)).Children(func() { s.artistLinksOut(g.links, true) })
		})
	}
}

// notesLead is the first words of notes on one line of text, max runes at
// the most, for the Now playing card.
func notesLead(n notes, max int) string {
	text := strings.ReplaceAll(strings.Join(n.paras, " "), "\n", " ")
	if utf8.RuneCountInString(text) > max {
		text = string([]rune(text)[:max])
	}
	return text
}
