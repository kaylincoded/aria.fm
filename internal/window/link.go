package window

import (
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// Spotify links pasted into the search field and the palette
// (aria.fm-4ppe.2). The rules are Spotifast's src/link.rs, ported (MIT,
// © 2026 Carmine Paolino): every shape Spotify hands a link out in, and
// nothing else.

// linkKinds are the pages a link can name here. The kinds are the routes'.
var linkKinds = []string{"track", "album", "artist", "playlist", "show", "episode"}

// parseLink is the page text links to: spotify:track:ID, the old
// spotify:user:NAME:playlist:ID, spotify://track/ID, and
// https://open.spotify.com/track/ID with or without a locale (/intl-de/), a
// query, or the old /user/NAME/playlist/ID shape.
func parseLink(text string) (kind, id string, ok bool) {
	seg, ok := linkSegments(strings.TrimSpace(text))
	if !ok {
		return "", "", false
	}
	// Old playlist links carry the owner.
	if len(seg) >= 4 && seg[0] == "user" && seg[2] == "playlist" {
		seg = seg[2:]
	}
	if len(seg) > 0 && strings.HasPrefix(seg[0], "intl-") {
		seg = seg[1:]
	}
	if len(seg) < 2 {
		return "", "", false
	}
	kind, id = strings.ToLower(seg[0]), seg[1]
	if !slices.Contains(linkKinds, kind) || !linkID(id) {
		return "", "", false
	}
	return kind, id, true
}

// linkSearch is the query of a link to a search. A + in it is a plus.
func linkSearch(text string) (query string, ok bool) {
	text = strings.TrimSpace(text)
	raw := ""
	if rest, uri := strings.CutPrefix(text, "spotify:"); uri && !strings.HasPrefix(rest, "//") {
		kind, q, cut := strings.Cut(rest, ":")
		if !cut || !strings.EqualFold(kind, "search") {
			return "", false
		}
		raw = q
	} else {
		rest, web := linkPath(text)
		if !web {
			return "", false
		}
		if strings.HasPrefix(rest, "intl-") {
			_, rest, _ = strings.Cut(rest, "/")
		}
		kind, q, _ := strings.Cut(rest, "/")
		if !strings.EqualFold(kind, "search") {
			return "", false
		}
		raw = q
	}
	q, err := url.PathUnescape(raw)
	if err != nil || !utf8.ValidString(q) || strings.ContainsFunc(q, unicode.IsControl) {
		return "", false
	}
	return q, true
}

// linkSegments is a link's parts after the host.
func linkSegments(text string) ([]string, bool) {
	if rest, uri := strings.CutPrefix(text, "spotify:"); uri && !strings.HasPrefix(rest, "//") {
		return strings.FieldsFunc(rest, func(r rune) bool { return r == ':' }), true
	}
	rest, ok := linkPath(text)
	return strings.FieldsFunc(rest, func(r rune) bool { return r == '/' }), ok
}

// linkPath is the path of a web address of Spotify's, or of spotify://,
// which may leave the host out, without the query and the fragment.
func linkPath(text string) (string, bool) {
	rest, own := strings.CutPrefix(text, "spotify://")
	if !own {
		var web bool
		if rest, web = strings.CutPrefix(text, "https://"); !web {
			if rest, web = strings.CutPrefix(text, "http://"); !web {
				return "", false
			}
		}
	}
	if i := strings.IndexAny(rest, "?#"); i >= 0 {
		rest = rest[:i]
	}
	host, path, _ := strings.Cut(rest, "/")
	switch strings.ToLower(host) {
	case "open.spotify.com", "play.spotify.com":
		return path, true
	}
	return rest, own
}

// linkID reports a Spotify id: base62.
func linkID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
}

// linkQuery is what is typed, trimmed; a link to a search is the words it
// searches for.
func linkQuery(text string) string {
	if q, ok := linkSearch(text); ok {
		return q
	}
	return strings.TrimSpace(text)
}

// linkHit is what a pasted link leads to, once it is known.
type linkHit struct {
	topHit
	done bool
	// play starts it, for what plays by itself, and items are its menu's.
	play  func()
	items func() []menuItem
}

// sig is a hit's words, which what shows it is made anew for.
func (l linkHit) sig() string { return l.name + "\x00" + l.what + "\x00" + l.art }

// linkOf reads what text links to, and reports whether it is a link at all.
func (s *Shell) linkOf(text string) (l linkHit, ok bool) {
	kind, id, ok := parseLink(text)
	if !ok {
		return l, false
	}
	defer s.asking("link")()
	var err error
	switch kind {
	case "track":
		var t *types.Track
		t, l.done, err = load(s, "track:"+id, func(b Backend) (*types.Track, error) { return b.GetTrack(id) })
		if t != nil {
			l.name, l.what, l.art = t.Name, searchBy("Track", artistNames(t.Artists)), artURL(t.Album.Images, "large")
			l.open, l.items = func() { s.openTrack(t) }, func() []menuItem { return s.trackMenu(t) }
			l.play = func() { s.playTrack(t.URI, t.Album.URI) }
			l.current = func() bool { return s.playingURI() == t.URI }
		}
	case "album":
		var a *types.Album
		a, l.done, err = load(s, "album:"+id, func(b Backend) (*types.Album, error) { return b.GetAlbum(id) })
		if a != nil {
			l.name, l.what, l.art = a.Name, searchBy("Album", artistNames(a.Artists)), artURL(a.Images, "large")
			l.open, l.items = func() { s.navAlbum(id) }, func() []menuItem { return s.albumMenu(a) }
		}
	case "artist":
		var a *types.Artist
		a, l.done, err = load(s, "artist:"+id, func(b Backend) (*types.Artist, error) { return b.GetArtist(id) })
		if a != nil {
			l.name, l.what, l.art, l.round = a.Name, "Artist", artURL(a.Images, "large"), true
			l.open, l.items = func() { s.navArtist(id) }, func() []menuItem { return s.artistMenu(a) }
		}
	case "playlist":
		var p *types.Playlist
		p, l.done, err = load(s, "playlist:"+id, func(b Backend) (*types.Playlist, error) { return b.GetPlaylist(id) })
		if p != nil {
			l.name, l.what, l.art = p.Name, searchBy("Playlist", p.Owner.DisplayName), artURL(p.Images, "large")
			l.open, l.items = func() { s.navPlaylist(id) }, func() []menuItem { return s.playlistMenu(p, nil, nil) }
		}
	case "show":
		var p *types.Show
		p, l.done, err = s.loadShow(id)
		if p != nil {
			l.name, l.what, l.art = p.Name, searchBy("Podcast", p.Publisher), artURL(p.Images, "large")
			l.open, l.items = func() { s.openShow(p) }, func() []menuItem { return s.showMenu(p, nil) }
		}
	case "episode":
		var e *types.Episode
		e, l.done, err = load(s, "episode:"+id, func(b Backend) (*types.Episode, error) { return b.GetEpisode(id) })
		if e != nil {
			by := ""
			if e.Show != nil {
				by = e.Show.Name
			}
			l.name, l.what, l.art = e.Name, searchBy("Episode", by), artURL(e.Images, "large")
			l.open, l.items = func() { s.openEpisode(e) }, func() []menuItem { return s.episodeMenu(e) }
			l.play = func() { s.playEpisode(e) }
		}
	}
	if items := l.items; items != nil {
		l.menu = func(at ui.Point) { s.openMenu(at, items) }
	}
	switch {
	case l.open != nil:
	case !l.done:
		l.name = "Opening the link…"
	case faultOf(err) == faultMissing && kind == "show":
		l.name, l.what = "No podcast at that link", showMissing
	case faultOf(err) == faultMissing:
		l.name, l.what = "Nothing at that link", "It may be wrong, or what it led to was removed."
	default:
		l.name, l.what = "That link could not be read", "Try again in a moment."
	}
	return l, true
}

// searchLink is the Search page for a pasted link: what it leads to, as the
// top result's card.
func (s *Shell) searchLink(text string) {
	l, ok := s.linkOf(text)
	if !ok {
		return
	}
	if l.open == nil {
		if !l.done {
			s.skeletonRows(1)
			return
		}
		s.emptyState("link", thinIcon("link-2", 1.25), 40, l.name, l.what, nil)
		return
	}
	ui.Column().Key("search-link").Style(style.Gap(12), style.MaxWidth(searchTopWidth)).Children(func() {
		textLG.on(ui.Text("From your link")).Style(style.SingleLine(true))
		s.topCard("From your link: ", l.topHit)
	})
}
