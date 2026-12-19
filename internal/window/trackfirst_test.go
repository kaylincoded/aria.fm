package window

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"aria.fm/pkg/types"
)

// coveredLong is a long playlist whose every track has an album cover of
// its own, so the covers asked for count the rows that asked.
type coveredLong struct{ *longBackend }

func (b *coveredLong) GetPlaylist(id string) (*types.Playlist, error) {
	p, err := b.longBackend.GetPlaylist(id)
	if err != nil {
		return nil, err
	}
	for i := range p.Tracks.Items {
		p.Tracks.Items[i].Track.Album.Images = catalogImages(fmt.Sprintf("lt-%d", i))
	}
	return p, nil
}

// A track list's first frame has measured no row and takes each for 32
// high where a row is 56: it builds about twice the rows that show, and
// each asked for its 64px cover. Those rows draw the covers in hand and ask
// for none, as a grid's do (aria.fm-i24e.24), so opening a playlist asks for
// the covers of the rows it shows and no more.
func TestTrackListAsksOnlyForTheCoversItShows(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, true)
	b := &coveredLong{&longBackend{fixture: s.b.(*fixture), n: 200}}
	b.calls = make(chan string, 256)
	s.b = b
	s.art.images = &sizedCovers{}
	s.art.client = &http.Client{Transport: offline{}}
	onShell(s, tt, func() { s.navigate(route{kind: "playlist", id: "big"}) })
	restPage(tt)
	coversIn(t, tt, s.art)
	built := longRows(tt)
	asked := 0
	for key := range s.art.m {
		if strings.HasPrefix(key, "cover://64/lt-") {
			asked++
		}
	}
	t.Logf("%d rows built at rest, %d covers asked for", len(built), asked)
	if len(built) == 0 || asked > len(built) {
		t.Errorf("opening the playlist asked for %d track covers; the list builds %d rows at rest (%v)", asked, len(built), built)
	}
}
