// Package report builds an in-app bug report, scrubs what would identify the
// listener out of it, and sends it to report.aria.fm (aria.fm-gxdu, design
// in docs/bug-reports.md). Nothing here runs on the window's thread.
package report

import (
	"regexp"
	"sort"
	"strings"
)

// Scrubber takes out of free text what identifies the listener or their
// machine. The listener sees the scrubbed text before sending, so what they
// approve is exactly what goes.
type Scrubber struct {
	UserID     string // the account's user id
	Hostname   string
	DeviceName string // the Connect device name, which carries the hostname
	Home       string // the home directory
}

var (
	// key=value or "key":"value" for anything that names a secret. The value
	// ends at a quote, a backslash (librespot logs its payloads as escaped
	// JSON, \"key\":\"value\"), &, whitespace, a comma or a closing bracket.
	//
	// The generic names (code, state, token) must start a word, so
	// "hasCode=true" is not a code. The compound names are matched anywhere
	// and in any case, so accessToken, ClientToken and api_key all go
	// (aria.fm-gxdu.8.4), and username, which librespot's stored-credentials
	// event carries before the app knows the user id (aria.fm-gxdu.8.3).
	secretField   = regexp.MustCompile(`(?i)((?:^|[^A-Za-z0-9_])\\?"?(?:token|code|state|password|secret|deviceid)\\?"?\s*[:=]\s*\\?"?)([^"\\&\s,;}\]]+)`)
	compoundField = regexp.MustCompile(`(?i)((?:access|refresh|id|client|api|session|auth)[_-]?(?:token|key|secret|data)\\?"?\s*[:=]\s*\\?"?|(?:device[_-]?id|user[_-]?name|sp_dc|sp_key|sp_t)\\?"?\s*[:=]\s*\\?"?)([^"\\&\s,;}\]]+)`)
	// A cookie header carries every cookie the browser had: the whole value goes.
	cookieHeader = regexp.MustCompile(`(?i)((?:^|[^A-Za-z0-9_])(?:set-)?cookie\\?"?\s*[:=]\s*)[^\n"]+`)
	// The account's name where the log itself reveals it, for when the app
	// does not know the user id yet (aria.fm-gxdu.8.3): each name found is
	// then taken out wherever else it appears.
	revealsUser = []*regexp.Regexp{
		regexp.MustCompile(`(?i)user[_-]?name\\?"?\s*[:=]\s*\\?"?([^"\\&\s,;}\]]+)`),
		regexp.MustCompile(`Authenticated as '([^'\s]+)'`),
		regexp.MustCompile(`spotify:user:([^:\s"'\\]+)`),
		regexp.MustCompile(`hm://collection/collection/([^/\s"'\\]+)/`),
	}
	// Any Authorization scheme, not just Bearer.
	authHeader = regexp.MustCompile(`(?i)(authorization\\?"?\s*[:=]\s*\\?"?[A-Za-z-]+\s+)[A-Za-z0-9._~+/=-]+`)
	bearer     = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]+`)
	userURI    = regexp.MustCompile(`spotify:user:[^:\s"']+`)
	email      = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	ipv4       = regexp.MustCompile(`\b(?:(?:25[0-5]|2[0-4]\d|1?\d?\d)\.){3}(?:25[0-5]|2[0-4]\d|1?\d?\d)\b`)
	// IPv6 needs hex groups and either "::" or seven colons, so clock times
	// (22:55:07) and log areas never match.
	ipv6 = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{1,4}:){7}[0-9a-f]{1,4}\b|(?i)\b(?:[0-9a-f]{1,4}:){1,6}:(?:[0-9a-f]{1,4}:){0,5}[0-9a-f]{1,4}\b|(?i)\b(?:[0-9a-f]{1,4}:){2,7}:(?:[^0-9a-f:]|$)`)
	mac  = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{2}:){5}[0-9a-f]{2}\b`)
	// The player's device id is a SHA-1 of the device name, 40 hex digits,
	// the same in every report from one machine: an install id in all but
	// name (aria.fm-gxdu.5). A named device_id is caught above, whatever
	// its shape.
	hexID = regexp.MustCompile(`(?i)\b[0-9a-f]{40}\b`)
	// The Web API names the same device by a UUID, logged under a bare "id"
	// (R-3HGKY, aria.fm-gxdu.5). Any UUID goes: none in aria.log helps a
	// bug report, and one that names this install would follow it.
	uuid = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
)

// Scrub returns in with secrets and identifiers replaced by placeholders.
func (s Scrubber) Scrub(in string) string {
	out := in
	var revealed []string
	for _, re := range revealsUser {
		for _, m := range re.FindAllStringSubmatch(in, -1) {
			// Old playlist URIs are spotify:user:spotify:...: that names
			// Spotify, not the listener.
			if v := m[1]; v != "<redacted>" && v != "<user>" && !strings.EqualFold(v, "spotify") {
				revealed = append(revealed, v)
			}
		}
	}
	// The home directory first, so the path keeps its shape as ~/... It is
	// a home only where a path starts: /var/home/<name> keeps its shape and
	// loses the name below (aria.fm-gxdu.8.4).
	if h := strings.TrimRight(s.Home, "/\\"); len(h) > 1 {
		forms := []string{h, strings.ReplaceAll(h, `\`, `\\`)}
		for _, f := range forms {
			re := regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_./\\-])` + regexp.QuoteMeta(f) + `($|[/\\"'\s])`)
			out = re.ReplaceAllString(out, "${1}~${2}")
		}
	}
	out = authHeader.ReplaceAllString(out, "${1}<redacted>")
	out = bearer.ReplaceAllString(out, "${1}<redacted>")
	out = cookieHeader.ReplaceAllString(out, "${1}<redacted>")
	out = compoundField.ReplaceAllString(out, "${1}<redacted>")
	out = secretField.ReplaceAllString(out, "${1}<redacted>")
	out = userURI.ReplaceAllString(out, "spotify:user:<user>")
	out = email.ReplaceAllString(out, "<email>")
	out = mac.ReplaceAllString(out, "<mac>")
	out = hexID.ReplaceAllString(out, "<device-id>")
	out = uuid.ReplaceAllString(out, "<device-id>")
	out = ipv6.ReplaceAllStringFunc(out, func(ip string) string {
		// The trailing-"::" form takes the character after it as its end.
		if n := len(ip); n > 0 && ip[n-1] != ':' && !isHex(ip[n-1]) {
			return "<ip>" + ip[n-1:]
		}
		return "<ip>"
	})
	out = ipv4.ReplaceAllStringFunc(out, func(ip string) string {
		if strings.HasPrefix(ip, "127.") || ip == "0.0.0.0" {
			return ip // loopback says nothing about anyone
		}
		return "<ip>"
	})
	// Then the listener's own names, longest first so the device name goes
	// before the hostname inside it. Short values (under 3 characters) are
	// skipped: replacing "a" everywhere would wreck the log and hide nothing.
	type sub struct{ from, to string }
	var subs []sub
	add := func(v, to string) {
		if len(v) >= 3 {
			subs = append(subs, sub{v, to})
		}
	}
	add(s.DeviceName, "<device>")
	add(s.UserID, "<user>")
	for _, v := range revealed {
		add(v, "<user>")
	}
	add(s.Hostname, "<host>")
	if h := strings.TrimRight(s.Home, "/\\"); len(h) > 1 {
		// The bare account name in the home path, in case it appears alone.
		parts := strings.FieldsFunc(h, func(r rune) bool { return r == '/' || r == '\\' })
		if len(parts) > 0 {
			add(parts[len(parts)-1], "<user>")
		}
	}
	sort.SliceStable(subs, func(i, j int) bool { return len(subs[i].from) > len(subs[j].from) })
	for _, x := range subs {
		out = replaceWord(out, x.from, x.to)
	}
	return out
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// replaceWord replaces v where it stands as a word, in any case: a hostname
// "nova" must go, and "NOVA" and "/home/Kaylin" with it (aria.fm-gxdu.8.4),
// but not the "nova" inside "casanova".
func replaceWord(s, v, to string) string {
	re := regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_-])` + regexp.QuoteMeta(v) + `($|[^A-Za-z0-9_-])`)
	for {
		next := re.ReplaceAllString(s, "${1}"+to+"${2}")
		if next == s {
			return s
		}
		s = next
	}
}
