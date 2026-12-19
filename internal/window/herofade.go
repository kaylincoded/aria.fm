package window

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// HeroBackdropLayer's fades: the incoming hero rises over the outgoing
// one, which is dropped once the fade (and its 80ms of slack) is over
// (component_hero.go).
const (
	// heroCrossfade is HERO_CROSSFADE_MS: one hero rising over another.
	heroCrossfade = 700 * time.Millisecond
	// heroPhotoFade is the photo's duration-500 ease-out as it loads.
	heroPhotoFade = 500 * time.Millisecond
)

var (
	// heroCrossfadeAnim is HERO_CROSSFADE_EASE, cubic-bezier(0.16, 1, 0.3, 1).
	heroCrossfadeAnim = ui.Animation{Duration: heroCrossfade, Ease: ui.CubicBezier(0.16, 1, 0.3, 1)}
	heroPhotoAnim     = ui.Animation{Duration: heroPhotoFade, Ease: easeOut}
)

// heroFade is the layer's HeroFade: to is the hero the front page wants,
// and from the one it replaces (kept underneath until the fade ends).
type heroFade struct {
	from, to string
	at       time.Time
}

// want is the layer's render-time derivation: a new hero starts a fade from
// the one up. One with nothing to fade from shows at once.
func (f *heroFade) want(url string, now time.Time) {
	if url == f.to {
		return
	}
	f.from, f.to, f.at = f.to, url, now
}
