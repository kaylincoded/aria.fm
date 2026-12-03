package window

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// HeroBackdropLayer's fades. They run as poses (AnimatePose), in frames
// that only paint: a hero change builds the view three times — the switch,
// the rise, the drop of the outgoing hero — not once a frame.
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
// from the one it replaces (kept underneath until the fade ends), risen
// whether the incoming one has been told to fade up yet.
type heroFade struct {
	from, to string
	at       time.Time
	risen    bool
}

// want is the layer's render-time derivation: a new hero starts a fade from
// the one up. One with nothing to fade from shows at once.
func (f *heroFade) want(url string, now time.Time) {
	if url == f.to {
		return
	}
	f.from, f.to, f.at = f.to, url, now
	f.risen = f.from == ""
}

// poses are the outgoing and incoming heroes' Fade targets for this build
// (0 opaque, 1 gone), and how long until the layer must build again: the
// incoming hero is placed at 1 and only told to rise on the next build, as
// the component's double rAF, and the outgoing one is dropped once the fade
// (and its 80ms of slack) is over. Reduced motion has no transition.
func (f *heroFade) poses(now time.Time, reduced bool) (fromFade, toFade float32, again time.Duration) {
	if reduced {
		f.from, f.risen = "", true
	}
	if f.from != "" {
		if left := heroCrossfade + 80*time.Millisecond - now.Sub(f.at); left > 0 {
			again = left
		} else {
			f.from = ""
		}
	}
	if f.to == "" {
		// Nothing incoming: the outgoing hero fades out to the dark backing.
		return 1, 1, again
	}
	if !f.risen {
		f.risen = true
		return 0, 1, time.Millisecond
	}
	return 0, 0, again
}
