package app

import (
	"encoding/json"
	"html"
	"net/url"
	"regexp"
	"strings"

	"aria.fm/internal/work"
	"aria.fm/pkg/types"
)

// The artist's biography, followers, top cities and links (aria.fm-9ry6).
// They come in the answer the monthly listeners are read from, so the two
// share one request (fetchArtistListeners).

// pathfinderAbout is the part of an artist answer ArtistAbout is made of.
type pathfinderAbout struct {
	Profile struct {
		Biography struct {
			Text string `json:"text"`
			Type string `json:"type"`
		} `json:"biography"`
		ExternalLinks struct {
			Items []struct {
				Name string `json:"name"`
				URL  string `json:"url"`
			} `json:"items"`
		} `json:"externalLinks"`
	} `json:"profile"`
	Stats struct {
		Followers        int64 `json:"followers"`
		MonthlyListeners int64 `json:"monthlyListeners"`
		TopCities        struct {
			Items []struct {
				City      string `json:"city"`
				Country   string `json:"country"`
				Listeners int64  `json:"numberOfListeners"`
			} `json:"items"`
		} `json:"topCities"`
	} `json:"stats"`
}

func (p *pathfinderAbout) about() *types.ArtistAbout {
	out := &types.ArtistAbout{Followers: p.Stats.Followers}
	out.Bio, out.BioBy = parseBio(p.Profile.Biography.Text)
	out.BioOwn = len(out.Bio) > 0 && out.BioBy == "" && p.Profile.Biography.Type == "AUTOBIOGRAPHY"
	for _, c := range p.Stats.TopCities.Items {
		if c.City != "" && c.Listeners > 0 {
			out.Cities = append(out.Cities, types.ArtistCity{Name: c.City, Country: c.Country, Listeners: c.Listeners})
		}
	}
	for _, l := range p.Profile.ExternalLinks.Items {
		if link, ok := artistLink(l.Name, l.URL); ok {
			out.Links = append(out.Links, link)
		}
	}
	return out
}

// linkNames are the services' names as they write them; the answer has
// them in capitals.
var linkNames = map[string]string{
	"FACEBOOK":   "Facebook",
	"INSTAGRAM":  "Instagram",
	"TIKTOK":     "TikTok",
	"TWITTER":    "X",
	"WIKIPEDIA":  "Wikipedia",
	"YOUTUBE":    "YouTube",
	"SOUNDCLOUD": "SoundCloud",
}

// artistLink is a link to open in the browser. Only a web address is one:
// anything else in the field (another scheme, a host left out, a user name
// before the host) is dropped, and http is asked for as https.
func artistLink(name, raw string) (types.ArtistLink, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return types.ArtistLink{}, false
	}
	u.Scheme = "https"
	label, ok := linkNames[strings.ToUpper(name)]
	if !ok {
		label = strings.TrimPrefix(u.Hostname(), "www.")
	}
	return types.ArtistLink{Name: label, URL: u.String()}, true
}

var (
	bioLink = regexp.MustCompile(`(?is)<a\b[^>]*?\bhref\s*=\s*["']?([^"'\s>]*)["']?[^>]*>(.*?)</a\s*>`)
	bioTag  = regexp.MustCompile(`(?s)</?[a-zA-Z][^>]*>`)
	bioLine = regexp.MustCompile(`(?i)<br\s*/?>`)
	bioPara = regexp.MustCompile(`\n[ \t\x{00a0}]*(?:\n[ \t\x{00a0}]*)+|(?i:</?p\b[^>]*>)`)
	// bioCredit is the signature a licensed biography ends in, "~ Stephen
	// Thomas Erlewine, Rovi".
	bioCredit = regexp.MustCompile(`\s*~\s*([^~\n]{3,120})$`)
	artistRef = regexp.MustCompile(`^[a-z]+:artist:([0-9A-Za-z]+)$`)
)

// parseBio is a biography's paragraphs and who signed it. The text comes
// with entities, line breaks, and links to artists and to searches; an
// artist's stays a link, and every other tag leaves its words alone.
func parseBio(text string) (bio []types.BioParagraph, by string) {
	text = strings.ReplaceAll(text, "\r", "")
	text = bioLine.ReplaceAllString(text, "\n")
	text = strings.TrimSpace(text)
	if m := bioCredit.FindStringSubmatchIndex(text); m != nil {
		by = strings.TrimSpace(plainBio(text[m[2]:m[3]]))
		text = text[:m[0]]
	}
	for _, p := range bioPara.Split(text, -1) {
		if runs := bioRuns(strings.TrimSpace(p)); len(runs) > 0 {
			bio = append(bio, runs)
		}
	}
	if len(bio) == 0 {
		by = ""
	}
	return bio, by
}

func bioRuns(p string) types.BioParagraph {
	var runs types.BioParagraph
	add := func(text, artist string) {
		text = plainBio(text)
		if text == "" {
			return
		}
		if n := len(runs); n > 0 && artist == "" && runs[n-1].ArtistID == "" {
			runs[n-1].Text += text
			return
		}
		runs = append(runs, types.BioRun{Text: text, ArtistID: artist})
	}
	at := 0
	for _, m := range bioLink.FindAllStringSubmatchIndex(p, -1) {
		add(p[at:m[0]], "")
		id := ""
		if ref := artistRef.FindStringSubmatch(html.UnescapeString(p[m[2]:m[3]])); ref != nil {
			id = ref[1]
		}
		add(p[m[4]:m[5]], id)
		at = m[1]
	}
	add(p[at:], "")
	return runs
}

// plainBio is s without its tags, its entities as the characters they
// stand for. The tags go first: an entity that spells one out is words.
func plainBio(s string) string { return html.UnescapeString(bioTag.ReplaceAllString(s, "")) }

// GetArtistAbout returns the artist's biography, followers, top cities and
// links, stale-while-revalidate from the metadata cache as the monthly
// listeners are. A cold miss needs a live session.
func (a *App) GetArtistAbout(id string) (*types.ArtistAbout, error) {
	if a.metaStore != nil {
		if data, ok, _ := a.metaStore.GetEntity("artist_about", id); ok {
			cached := &types.ArtistAbout{}
			if json.Unmarshal([]byte(data), cached) == nil && !cached.Empty() {
				work.Go(appLog, "refreshArtistAbout", func() { _, _ = a.refreshArtistAbout(id) })
				return cached, nil
			}
		}
	}
	return a.refreshArtistAbout(id)
}

// refreshArtistAbout fetches it live and caches it. An answer with nothing
// in it is returned and never cached, for the reason refreshArtistListeners
// gives.
func (a *App) refreshArtistAbout(id string) (*types.ArtistAbout, error) {
	ov, err := a.fetchArtistListeners(id)
	if err != nil {
		return nil, err
	}
	if !ov.About.Empty() {
		a.cacheEntity("artist_about", id, "", ov.About)
	}
	return ov.About, nil
}
