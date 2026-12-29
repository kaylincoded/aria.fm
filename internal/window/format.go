package window

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// formatError is lib/format.ts's: the error a listener reads, by its code
// or Spotify status where it has one, prefixed. The copy is the 0.8.x app's,
// verbatim but for the product's name: where that said "aria" this says
// aria.fm (aria.fm-i24e.22; PARITY.md).
func formatError(err error, prefix string) string {
	summary := func() string {
		switch webapi.ErrorCode(err) {
		case webapi.CodeDeviceNotFound:
			return "Spotify lost sight of aria.fm for a moment — try again in a sec."
		case webapi.CodeNoActiveDevice:
			return "aria.fm isn't showing up as a Spotify device yet — give it a sec."
		}
		var api *webapi.APIError
		if errors.As(err, &api) {
			switch st := api.Status; {
			case st >= 500 && st < 600:
				return "Spotify is having a moment — try again in a sec."
			case st == 429 && !api.RetryAt.IsZero():
				return quotaSpent(api.RetryAt, time.Now())
			case st == 429:
				return "Spotify rate-limited us. Wait a moment, then retry."
			case st == 403 && strings.Contains(api.Message, "Restriction violated"):
				// The player refused the command as it stands, with the
				// account signed in: signing in again fixes nothing
				// (aria.fm-4n0l.3). Not in the 0.8.x copy.
				return "The player wouldn't start that. Try again in a sec."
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

// fmtClock is fmtTime with the hours counted, for what runs past one:
// 1:17:09.
func fmtClock(ms int) string {
	sec := max(ms, 0) / 1000
	if sec < 3600 {
		return fmtTime(ms)
	}
	return fmt.Sprintf("%d:%02d:%02d", sec/3600, sec/60%60, sec%60)
}

// fmtSpan is a length of listening in words: "36 min", "1 h 17 min".
func fmtSpan(ms int) string {
	m := (max(ms, 0) + 30_000) / 60_000
	switch h := m / 60; {
	case h == 0:
		return itoa(max(m, 1)) + " min"
	case m%60 == 0:
		return itoa(h) + " h"
	default:
		return itoa(h) + " h " + itoa(m%60) + " min"
	}
}

// fmtTimeLeft is what is left of a track durationMs long at ms, counted in
// the whole seconds fmtTime shows, so the elapsed time beside it and this
// add up to the duration. Its sign is a minus, not a hyphen.
func fmtTimeLeft(ms, durationMs int) string {
	left := max(durationMs, 0)/1000 - max(ms, 0)/1000
	return "−" + fmtClock(max(left, 0)*1000)
}

// plural is lib/plural.ts: the count and the noun agreeing in number,
// grouped — a four-figure library reads badly without it. The plural form
// is the noun plus "s" unless one is given, for anything irregular.
func plural(n int, noun string, pluralForm ...string) string {
	if n == 1 {
		return "1 " + noun
	}
	word := noun + "s"
	if len(pluralForm) > 0 {
		word = pluralForm[0]
	}
	return comma(n) + " " + word
}

// comma groups a count in threes, as JavaScript's toLocaleString did for
// the 0.8.x app's captions.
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

func showURL(id string) string    { return "https://open.spotify.com/show/" + id }
func episodeURL(id string) string { return "https://open.spotify.com/episode/" + id }

func artistNames(as []types.Artist) string {
	names := make([]string, 0, len(as))
	for _, a := range as {
		names = append(names, a.Name)
	}
	return strings.Join(names, ", ")
}

// artURL picks an image by size, as lib/entity.ts's artUrl does: "small" is
// the narrowest, "large" the widest, when every image has a width; otherwise
// the provider's order is taken as largest first.
func artURL(imgs []types.Image, size string) string {
	if len(imgs) == 0 {
		return ""
	}
	sized := true
	for _, i := range imgs {
		sized = sized && i.Width > 0
	}
	if !sized {
		if size == "large" {
			return imgs[0].URL
		}
		return imgs[len(imgs)-1].URL
	}
	// A stable sort's ends: the first of the narrowest, the last of the
	// widest.
	lo, hi := imgs[0], imgs[0]
	for _, i := range imgs[1:] {
		if i.Width < lo.Width {
			lo = i
		}
		if i.Width >= hi.Width {
			hi = i
		}
	}
	if size == "large" {
		return hi.URL
	}
	return lo.URL
}
