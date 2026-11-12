package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/imgproxy"
	"aria.fm/pkg/types"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

// What artCacheLimit has to hold (aria.fm-i24e.24). The fixture's covers are
// a handful of bitmaps put by hand, which the cache counts as nothing, so a
// fixture page says nothing about the limit. roomy is the fixture with an
// account's shapes on the three surfaces that draw the most artwork at once,
// every image its own and at the sizes the catalog sends, and sizedCovers
// serves each at the size its URL names: what the cache then counts for a
// frame is what that frame costs a real account.

// sizedCovers is the image cache: cover://<px>/<id> is a square PNG of px a
// side, and its frost the rendition imgproxy makes of it.
type sizedCovers struct {
	mu  sync.Mutex
	png map[int][]byte
}

func (c *sizedCovers) Image(_ context.Context, raw string) ([]byte, error) {
	px := 0
	if _, err := fmt.Sscanf(raw, "cover://%d/", &px); err != nil || px <= 0 || px > 2048 {
		return nil, errors.New("image cache: no such cover " + raw)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if data, ok := c.png[px]; ok {
		return data, nil
	}
	img := image.NewRGBA(image.Rect(0, 0, px, px))
	for i := range img.Pix {
		img.Pix[i] = uint8(i * 7)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	if c.png == nil {
		c.png = map[int][]byte{}
	}
	c.png[px] = buf.Bytes()
	return c.png[px], nil
}

func (c *sizedCovers) FrostImage(ctx context.Context, raw string) ([]byte, error) {
	data, err := c.Image(ctx, raw)
	if err != nil {
		return nil, err
	}
	return imgproxy.FrostRendition(data)
}

// catalogImages are the three renditions the catalog sends of an album's
// cover or a playlist's, largest first; artistImages an artist's.
func catalogImages(id string) []types.Image {
	return []types.Image{
		{URL: "cover://640/" + id, Width: 640, Height: 640},
		{URL: "cover://300/" + id, Width: 300, Height: 300},
		{URL: "cover://64/" + id, Width: 64, Height: 64},
	}
}

func artistImages(id string) []types.Image {
	return []types.Image{
		{URL: "cover://640/" + id, Width: 640, Height: 640},
		{URL: "cover://320/" + id, Width: 320, Height: 320},
		{URL: "cover://160/" + id, Width: 160, Height: 160},
	}
}

func sdkImages(id string) *sdk.Artwork {
	return &sdk.Artwork{Images: []*sdk.Image{
		{Url: "cover://640/" + id, Width: 640, Height: 640},
		{Url: "cover://300/" + id, Width: 300, Height: 300},
		{Url: "cover://64/" + id, Width: 64, Height: 64},
	}}
}

// roomy is the fixture answering as a well-used account does: 120 saved
// albums, an artist with a full first page of releases (albumPageSize) and
// twenty related artists, and a search that fills every group of the
// palette.
type roomy struct{ *fixture }

func (b *roomy) GetSavedAlbumsAll() ([]types.Album, error) { return coverAlbums(120), nil }

func (b *roomy) GetArtist(id string) (*types.Artist, error) {
	a, err := b.fixture.GetArtist(id)
	if err != nil {
		return nil, err
	}
	cp := *a
	cp.Images = artistImages("artist-" + id)
	return &cp, nil
}

func (b *roomy) GetArtistTopTracks(id string) ([]types.Track, error) {
	top, err := b.fixture.GetArtistTopTracks(id)
	out := make([]types.Track, len(top))
	for i, t := range top {
		t.Album.Images = catalogImages("top-" + t.ID)
		out[i] = t
	}
	return out, err
}

func (b *roomy) GetArtistAlbums(id, _ string, limit, offset int) (*types.AlbumsPage, error) {
	items := make([]types.Album, albumPageSize)
	for i := range items {
		kind := "album"
		if i%3 == 2 {
			kind = "single"
		}
		aid := fmt.Sprintf("disc-%02d", i)
		items[i] = fixtureAlbum(aid, "Release "+aid, kind, fmt.Sprintf("20%02d-03-01", 24-i/3), 0)
		items[i].Images = catalogImages(aid)
	}
	return &types.AlbumsPage{Items: items, Limit: limit, Offset: offset, Total: len(items)}, nil
}

func (b *roomy) GetArtistRelated(string) []types.Artist {
	out := make([]types.Artist, 20)
	for i := range out {
		id := fmt.Sprintf("rel-%02d", i)
		out[i] = fixtureRelatedArtist(id, "Related "+id, 0)
		out[i].Images = artistImages(id)
	}
	return out
}

func (b *roomy) Search(_ string, _ []string, limit, _ int) (*sdk.SearchResponse, error) {
	r := &sdk.SearchResponse{}
	for i := range limit {
		n := itoa(i)
		t := catalogTrack("rt-"+n, "Night Track "+n, "Night Album "+n, "ra-"+n, "Night Artist "+n, 200_000, 0)
		t.Album.Artwork = sdkImages("search-track-" + n)
		r.Items = append(r.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Track{Track: t}})
	}
	for i := range limit {
		n := itoa(i)
		r.Items = append(r.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Artist{Artist: &sdk.Artist{
			Refs: sdkCredit("ra-"+n, "").Refs, Name: "Night Artist " + n, Artwork: sdkImages("search-artist-" + n),
		}}})
	}
	for i := range limit {
		n := itoa(i)
		a := catalogAlbum("rb-"+n, "Night Album "+n, "ra-"+n, "Night Artist "+n, 2020, 0)
		a.Artwork = sdkImages("search-album-" + n)
		r.Items = append(r.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Album{Album: a}})
	}
	for i := range limit {
		n := itoa(i)
		// The fixture's first playlist, n times over under ids of their own.
		ref := fixtureCatalogPlaylists[0].Refs[0]
		r.Items = append(r.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Playlist{Playlist: &sdk.Playlist{
			Refs: sdkRef(ref.Kind, ref.Id+"-"+n), Title: "Night List " + n,
			Owner: &sdk.Owner{DisplayName: "aria.fm"}, TotalItems: 40, Artwork: sdkImages("search-list-" + n),
		}}})
	}
	return r, nil
}

func newRoomyShell(t *testing.T, w, h int) (*shell, *ui.Tester) {
	t.Helper()
	registerFonts()
	discardUpdates()
	s := newShell(&roomy{newFixture()}, func(fn func()) { testUpdates <- fn })
	testShell = s
	settlesFor(t)
	s.art.images = &sizedCovers{}
	s.art.client = &http.Client{Transport: offline{}}
	tt := ui.NewTester(s.view, w, h)
	loadFixture(s, tt.Now(), false)
	settle(tt)
	return s, tt
}

// artSurfaces are the three surfaces, each brought up in a fresh window.
var artSurfaces = []struct {
	name string
	show func(t *testing.T, s *shell, tt *ui.Tester)
}{
	{"Library > Albums", func(_ *testing.T, s *shell, _ *ui.Tester) { s.selectTab("albums") }},
	{"an artist page", func(_ *testing.T, s *shell, _ *ui.Tester) { s.navigate(route{kind: "artist", id: fixtureArtistID}) }},
	{"the palette, searching", func(t *testing.T, s *shell, tt *ui.Tester) {
		if err := tt.Click("Search"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		tt.Type("night")
		tt.Advance(paletteDebounce)
	}},
}

// One screen of each surface at 1600 wide fits the limit, so there is room in
// it for something that has left the window. At 32 MiB there was none on two
// of the three: a 640px cover is 2.2 MiB decoded, the Albums grid builds 24
// of them (52 MiB) and the palette 19 for its 32px thumbnails (42 MiB), so
// the cache held what was on screen and nothing else, and a row scrolled
// away was decoded again on the way back.
func TestArtCacheLimitHoldsAScreenOfEachSurface(t *testing.T) {
	for _, size := range [][2]int{{1600, 900}, {1600, 1000}} {
		for _, surface := range artSurfaces {
			s, tt := newRoomyShell(t, size[0], size[1])
			surface.show(t, s, tt)
			coversIn(t, tt, s.art)
			shot(t, tt, fmt.Sprintf("artroom-%d-%s", size[1], surface.name))
			cost, n := onScreen(s.art)
			mib := func(b int64) float64 { return float64(b) / (1 << 20) }
			t.Logf("%d×%d %s: %d bitmaps on screen, %.1f MiB of the limit's %d", size[0], size[1], surface.name, n, mib(cost), artCacheLimit>>20)
			if n < 5 {
				t.Errorf("%s shows %d bitmaps: the surface didn't come up, so nothing is measured", surface.name, n)
			}
			if cost > artCacheLimit {
				t.Errorf("%d×%d %s holds %.1f MiB on screen, over the limit of %d MiB: the cache keeps nothing that has left the window",
					size[0], size[1], surface.name, mib(cost), artCacheLimit>>20)
			}
		}
	}
}
