package main

import (
	"os"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
	"aria.fm/internal/theme"
)

// Tailwind's breakpoints as the 0.8.x app used them, against the window's
// width: xs is aria.fm's own (32.5rem, aria.fm-b0a4).
const (
	bpXS = 520
	bpSM = 640
	bpMD = 768
	bpLG = 1024
)

// Tailwind's radii, in DIPs.
const (
	rounded   = 16 // rounded, rounded-lg: --radius
	roundMD   = 12 // rounded-md: --radius - 0.25rem
	roundSM   = 8  // rounded-sm: --radius - 0.5rem
	roundXL   = 20 // rounded-xl: --radius + 0.25rem
	roundFull = 999
)

func itoa(n int) string { return strconv.Itoa(n) }

// Shell is the spike's stand-in for the window package's Shell
// (aria.fm-gt8g.1): the palette, the play log, and the Stats view's
// period and order, which are signals in 1.0.
type Shell struct {
	// layouts counts the page made anew for a layout, for the tests.
	layouts int
	k       theme.Tokens
	store   *history.Store
	// today is the fixture's now. The app reads c.Now() on every frame and
	// keys its query by the day; a retained view would need a signal the
	// clock sets at midnight, which the spike leaves out.
	today time.Time
	statsView
	// cardMin is the narrowest an artist's or album's card may be, which
	// the owner tunes while the spike runs (aria.fm-gt8g.1).
	cardMin *ui.Signal[float32]
	// anchor keeps the Overview's place as the window resizes.
	anchor *scrollAnchor
	// wanted is the key the Overview was last asked for and drawn the key
	// of the answer it shows, for the spike's tests to wait on.
	wanted, drawn statsKey
}

func newShell(store *history.Store, today time.Time) *Shell {
	return &Shell{
		k: theme.AriaTokens, store: store, today: today,
		cardMin: ui.NewSignal(statsCardMinOf(os.Getenv("STATS_SPIKE_CARD_MIN"))),
		statsView: statsView{
			span: ui.NewSignal(history.SpanFourWeeks),
			by:   ui.NewSignal(history.ByCount),
		},
	}
}

// pageWidth is the width the page is drawn in: the spike has no sidebar.
func (s *Shell) pageWidth(w float32) float32 { return w }

// statsLog opens an in-memory play log filled with the fixture's plays up
// to end (fixture_stats.go's statsLog, without the fixture around it).
func statsLog(end time.Time) (*history.Store, error) {
	st, err := history.Open(":memory:")
	if err != nil {
		return nil, err
	}
	if _, err := st.RecordBatch(fixturePlays(end)); err != nil {
		return nil, err
	}
	for _, t := range fixtureListened {
		for _, a := range t.Artists {
			if filed, ok := fixtureGenres[a.Name]; ok {
				if err := st.SetArtistGenres(a.URI, filed, end); err != nil {
					return nil, err
				}
			}
		}
	}
	return st, nil
}
