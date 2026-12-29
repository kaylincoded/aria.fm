package window

import (
	"encoding/json"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/settings"
	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// Songs that will not play (aria.fm-0hrx.14): one marked explicit while
// "Allow explicit content" is off, and one the service says cannot be
// played. Its row is dimmed, and pressing it says why instead of starting
// it. The skipping itself is App's (app/explicit.go), so it holds for the
// queue and autoplay too; a row only spares the press.

// explicitPrefs is whether explicit content is off, as every track row
// reads it. It seeds itself from the stored setting the first time that
// lands, as hintPrefs does; Preferences sets it after that.
type explicitPrefs struct{ off, set bool }

func (s *Shell) explicitOff() bool {
	p := featureState(s, "explicit-prefs", func() *explicitPrefs { return &explicitPrefs{} })
	if !p.set {
		cfg, done, err := load(s, "settings", func(b Backend) (settings.Settings, error) {
			return b.GetSettings(), nil
		})
		if done && err == nil {
			p.off, p.set = cfg.Playback.ExplicitOff, true
		}
	}
	return p.off
}

// setExplicitOff applies a Preferences change to the rows on screen.
func (s *Shell) setExplicitOff(off bool) {
	p := featureState(s, "explicit-prefs", func() *explicitPrefs { return &explicitPrefs{} })
	p.off, p.set = off, true
}

// Why a track will not play.
const (
	playable        = ""
	blockedExplicit = "explicit" // marked explicit, and aria.fm's switch is off
	blockedAccount  = "account"  // marked explicit, and the account's own filter is on
	blockedCountry  = "country"
	blockedPlan     = "plan"
	blockedPaywall  = "subscribers" // an episode for a podcast's paying subscribers (aria.fm-4ppe)
	blockedOther    = "other"
)

// blocked is why t will not play, playable when it will. The service's
// word comes first: it holds whatever the switch says.
func (s *Shell) blocked(t *types.Track) string {
	if t.Unplayable() {
		reason := ""
		if t.Restrictions != nil {
			reason = t.Restrictions.Reason
		}
		switch reason {
		case "market":
			return blockedCountry
		case "explicit":
			return blockedAccount
		case "product":
			return blockedPlan
		case types.PaymentRequired:
			return blockedPaywall
		}
		return blockedOther
	}
	if t.Explicit && s.explicitOff() {
		return blockedExplicit
	}
	return playable
}

// blockedLine is what a song that will not play says. Each reason is one
// the service or the switch gave; with none, the line claims none.
func blockedLine(name, why string) string {
	if why == blockedPaywall {
		return subscribersOnly
	}
	song := "This song"
	if name != "" {
		song = "“" + name + "”"
	}
	switch why {
	case blockedExplicit:
		return song + " is marked explicit, and explicit content is off."
	case blockedAccount:
		return song + " is marked explicit, and your account has explicit content off."
	case blockedCountry:
		return song + " cannot be played in your country."
	case blockedPlan:
		return song + " is not part of your plan."
	}
	return song + " cannot be played."
}

// sayBlocked is the toast for a song that did not play. Explicit content
// being off is the one reason the listener can change here, so that toast
// offers the switch.
func (s *Shell) sayBlocked(name, why string) {
	msg := blockedLine(name, why)
	if why == blockedExplicit {
		s.toastAction(msg, toastInfo, "warn", "Preferences", s.showPlaybackPrefs)
		return
	}
	s.toast(msg, toastInfo, "warn")
}

// showPlaybackPrefs opens Preferences on Playback.
func (s *Shell) showPlaybackPrefs() {
	s.prefs().tab = "playback"
	s.preferencesOpen = true
}

// explicitTag is the small E on a song marked explicit, read aloud as
// "explicit".
func (s *Shell) explicitTag() {
	k := &s.k
	ui.Row().Key("explicit").Style(style.Width(14), style.Height(14), style.NoShrink(true), style.Radius(2), style.Justify(style.Center), style.Align(style.Center), style.Background(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.25) }))).Role(ui.RoleImage).Label("explicit").Children(func() {
		textPx(9).on(ui.Text("E")).Style(style.LineHeight(1), style.FontWeight(700), style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
	})
}

// playerUnavailable is the player library's word that it could not play a
// song and moved on (player:unavailable, whose payload names it by id).
// The library gives no reason, so the line gives the service's when the
// song is one the window knows, and otherwise says it was skipped: the
// library's refusal can pass, so "cannot be played" would claim too much
// (aria.fm-aziy).
func (s *Shell) playerUnavailable(payload string) {
	var ev struct {
		Track string `json:"track"`
	}
	_ = json.Unmarshal([]byte(payload), &ev)
	t := s.knownTrack(ev.Track)
	if t == nil {
		s.toast(skippedLine(""), toastInfo, "warn")
		return
	}
	why := s.blocked(t)
	if why == playable || why == blockedExplicit || why == blockedOther {
		// aria.fm's own switch skips in App and says so there; this is the
		// library's refusal, for a reason it kept.
		s.toast(skippedLine(t.Name), toastInfo, "warn")
		return
	}
	s.sayBlocked(t.Name, why)
}

// skippedLine is the toast for a song the player library refused, for no
// reason given, and went past.
func skippedLine(name string) string {
	if name == "" {
		return "Couldn't play a song, so it was skipped."
	}
	return "Couldn't play “" + name + "”, so it was skipped."
}

// knownTrack is the song with this id among those the window holds as
// playing or next, nil when it is neither. id is the bare id or a URI.
func (s *Shell) knownTrack(id string) *types.Track {
	id = id[strings.LastIndexByte(id, ':')+1:]
	if id == "" {
		return nil
	}
	is := func(t *types.Track) bool {
		return t != nil && (t.ID == id || strings.HasSuffix(t.URI, ":"+id))
	}
	if is(s.st.track) {
		return s.st.track
	}
	if is(s.askedTrack) {
		return s.askedTrack
	}
	q := queueState(s).q
	if q == nil {
		return nil
	}
	if is(q.CurrentlyPlaying) {
		return q.CurrentlyPlaying
	}
	for i := range q.Queue {
		if is(&q.Queue[i]) {
			return &q.Queue[i]
		}
	}
	return nil
}
