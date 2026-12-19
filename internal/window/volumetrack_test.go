package window

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
)

// The volume slider is `.slider.slider-quiet w-24`: Chromium paints the
// runnable track across the input's whole 96px and insets only the thumb's
// center by its radius, and the fill is --fill of that whole track
// (aria.fm-i24e.19.50). The track used to be inset with the thumb, 86px.
func TestVolumeTrackSpansTheSlider(t *testing.T) {
	s, tt, _ := newTestShell(t, 1600, 800, false)
	box, ok := tt.Find("Volume")
	if !ok || box.W != 96 {
		t.Fatalf("the volume slider is %v, want the bar's w-24", box)
	}
	hex := func(c style.Color) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
	cy := box.Y + box.H/2
	probe := func(x float32) string {
		px := tt.Image().RGBAAt(int(x), int(cy))
		return fmt.Sprintf("#%02x%02x%02x", px.R, px.G, px.B)
	}
	shot(t, tt, "bar-volume-1600")
	// At 70: the fill from the slider's first pixels, the track to its last.
	if got, want := probe(box.X+2), hex(s.k.MutedForeground); got != want {
		t.Errorf("2px into the slider the track is %s, want the fill %s: the track starts at the slider's left edge", got, want)
	}
	if got, want := probe(box.X+box.W-3), hex(s.k.Secondary); got != want {
		t.Errorf("3px from the slider's right edge the track is %s, want %s: the track runs to the slider's right edge", got, want)
	}
	// --fill is 70% of the whole track: filled just before it, not after.
	if got, want := probe(box.X+0.7*box.W+6), hex(s.k.Secondary); got != want {
		t.Errorf("past 70%% of the track it reads %s, want unfilled %s", got, want)
	}

	// The thumb's travel is unchanged: its center 5 inside either end.
	for _, end := range []struct {
		volume float64
		x      float32
	}{{0, box.X + 5}, {100, box.X + box.W - 5}} {
		edit(s, tt, func() { s.st.volume = end.volume })
		settle(tt)
		if got, want := probe(end.x), hex(s.k.Foreground); got != want {
			t.Errorf("at volume %v the thumb's center (x=%v) reads %s, want %s", end.volume, end.x, got, want)
		}
	}
	// Full, the fill reaches the right edge too.
	if got, want := probe(box.X+box.W-3), hex(s.k.Foreground); got != want && got != hex(s.k.MutedForeground) {
		t.Errorf("at 100 the track's right end reads %s, want it filled or under the thumb", got)
	}
}
