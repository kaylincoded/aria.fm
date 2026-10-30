package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// formatError is lib/format.ts's: the error a listener reads, by its code
// or Spotify status where it has one, prefixed. The copy is the frontend's,
// verbatim.
func formatError(err error, prefix string) string {
	summary := func() string {
		switch webapi.ErrorCode(err) {
		case webapi.CodeDeviceNotFound:
			return "Spotify lost sight of aria for a moment — try again in a sec."
		case webapi.CodeNoActiveDevice:
			return "aria isn't showing up as a Spotify device yet — give it a sec."
		}
		var api *webapi.APIError
		if errors.As(err, &api) {
			switch st := api.Status; {
			case st >= 500 && st < 600:
				return "Spotify is having a moment — try again in a sec."
			case st == 429:
				return "Spotify rate-limited us. Wait a moment, then retry."
			case st == 401 || st == 403:
				return "Spotify rejected the request. You may need to sign in again."
			case st == 404:
				return "That doesn't seem to exist on Spotify."
			}
		}
		if err == nil {
			return "Unknown error"
		}
		return spotifyPrefix.ReplaceAllString(err.Error(), "")
	}()
	if prefix != "" {
		return prefix + ": " + summary
	}
	return summary
}

var spotifyPrefix = regexp.MustCompile(`^spotify \d+:\s*`)

func fmtTime(ms int) string {
	sec := max(ms, 0) / 1000
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

// plural is lib/plural.ts: the count and the noun agreeing in number,
// grouped — a four-figure library reads badly without it.
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return comma(n) + " " + noun + "s"
}

// comma groups a count in threes, as JavaScript's toLocaleString does for
// the frontend's captions.
func comma(n int) string {
	s := itoa(n)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, d := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

func fmtBytes(n uint64) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%d KiB", (n+512)>>10)
	case n < 1<<30:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30))
}

// Share links, as lib/spotifyURL.ts builds them for the legacy types.
func trackURL(id string) string    { return "https://open.spotify.com/track/" + id }
func albumURL(id string) string    { return "https://open.spotify.com/album/" + id }
func artistURL(id string) string   { return "https://open.spotify.com/artist/" + id }
func playlistURL(id string) string { return "https://open.spotify.com/playlist/" + id }

func artistNames(as []types.Artist) string {
	names := make([]string, 0, len(as))
	for _, a := range as {
		names = append(names, a.Name)
	}
	return strings.Join(names, ", ")
}

// artURL picks an image by size, as lib/entity.ts's artUrl does: "small" is
// the smallest Spotify lists (it lists them largest first), "large" the
// largest.
func artURL(imgs []types.Image, size string) string {
	if len(imgs) == 0 {
		return ""
	}
	if size == "large" {
		return imgs[0].URL
	}
	return imgs[len(imgs)-1].URL
}
