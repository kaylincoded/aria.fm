package window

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

func newRoomyShell(t *testing.T, w, h int) (*Shell, *ui.Tester) {
	t.Helper()
	RegisterFonts()
	discardUpdates()
	newFlight()
	s := newShell(&roomy{newFixture()}, func(fn func()) { testUpdates <- fn })
	testShell = s
	settlesFor(t)
	s.art.images = &sizedCovers{}
	s.art.client = &http.Client{Transport: offline{}}
	tt, start := newTesterNow(t, s.view, w, h)
	fixtureOn(s, start, false)
	settle(tt)
	checksReactivity(t, tt)
	return s, tt
}

// artSurfaces are the three surfaces, each brought up in a fresh window.
var artSurfaces = []struct {
	name string
	show func(t *testing.T, s *Shell, tt *ui.Tester)
}{
	{"Library > Albums", func(_ *testing.T, s *Shell, tt *ui.Tester) { onShell(s, tt, func() { s.selectTab("albums") }) }},
	{"an artist page", func(_ *testing.T, s *Shell, tt *ui.Tester) {
		onShell(s, tt, func() { s.navigate(route{kind: "artist", id: fixtureArtistID}) })
	}},
	{"the palette, searching", func(t *testing.T, s *Shell, tt *ui.Tester) {
		if err := tt.Click("Search"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		tt.Type("night")
		tt.Advance(paletteDebounce)
	}},
}

// artHeldMiB is what one screen of each surface holds decoded at 1600 wide,
// in MiB, by how many of the window's pixels a DIP is: was with every cover
// kept whole, whatever the display (aria.fm-i24e.24), and now with each kept
// at the size it is drawn (aria.fm-i24e.32). The artist page is also
// windowed now: it built all 63 of its cards' bitmaps (19.5 MiB at one pixel
// a DIP, 30.8 at two, where its cards are drawn larger than the 300px
// rendition they ask for and are whole), and builds the 18 near the window.
//
// The Albums grid at 1600×900 shows two rows of five, and MyGo 1.0's List
// builds the two rows past them (Overscan's default), 20 covers, where
// v0.11's built 25 at either height: the same layout and the same cost a
// cover, one row fewer (aria.fm-gt8g). At 1600×1000 the third row is in
// view and both build 25. So that one surface is told by the window's
// height (0 is any height).
var artHeldMiB = map[string]map[artHeldAt]struct{ was, now float64 }{
	"Library > Albums": {
		{900, 1}: {52.1, 5.6}, {900, 2}: {52.1, 22.5},
		{1000, 1}: {52.1, 7.0}, {1000, 2}: {52.1, 28.1},
	},
	"an artist page":         {{0, 1}: {30.8, 6.9}, {0, 2}: {30.8, 9.6}},
	"the palette, searching": {{0, 1}: {41.7, 0.4}, {0, 2}: {41.7, 0.4}},
}

// artHeldAt is a window's height and its scale, for artHeldMiB.
type artHeldAt struct {
	h     int
	scale float32
}

// One screen of each surface at 1600 wide fits what the cache keeps room
// for, with as much again for what has left the window or all the limit
// allows. The limit was one number: 32 MiB held no screen of two of the
// three, a 640px cover being 2.2 MiB decoded, the Albums grid building 24
// of them (52 MiB) and the palette 19 for its 32px thumbnails (42 MiB), and
// 64 held each with 12 over. A screen now costs what its pixels do, 7 MiB of
// Albums at one pixel a DIP and 28 at two (5.6 and 22.5 where 1.0 builds a
// row fewer), and the room follows it: 16 MiB
// (artCacheFloor) where 64 was kept before, twice the screen where that is
// more, and never over the 64 (artCacheLimit).
func TestArtCacheLimitHoldsAScreenOfEachSurface(t *testing.T) {
	mib := func(b int64) float64 { return float64(b) / (1 << 20) }
	for _, scale := range []float32{1, 2} {
		for _, size := range [][2]int{{1600, 900}, {1600, 1000}} {
			for _, surface := range artSurfaces {
				s, tt := newRoomyShell(t, size[0], size[1])
				tt.SetScale(scale)
				settle(tt)
				surface.show(t, s, tt)
				coversIn(t, tt, s.art)
				shot(t, tt, fmt.Sprintf("artroom-%d-%gx-%s", size[1], scale, surface.name))
				cost, n := onScreen(s.art)
				room := s.art.room()
				at := fmt.Sprintf("%d×%d at %gx, %s", size[0], size[1], scale, surface.name)
				t.Logf("%s: %d bitmaps on screen, %.1f MiB, room for %.1f", at, n, mib(cost), mib(room))
				if n < 5 {
					t.Errorf("%s shows %d bitmaps: the surface didn't come up, so nothing is measured", at, n)
				}
				want, ok := artHeldMiB[surface.name][artHeldAt{size[1], scale}]
				if !ok {
					want = artHeldMiB[surface.name][artHeldAt{0, scale}]
				}
				if got := mib(cost); got > want.now+0.3 || got < want.now-0.3 {
					t.Errorf("%s holds %.1f MiB on screen: it is %.1f with each cover at the size it is drawn, and was %.1f with each kept whole",
						at, got, want.now, want.was)
				}
				if cost > room {
					t.Errorf("%s holds %.1f MiB on screen, over the %.1f the cache keeps: nothing that has left the window stays",
						at, mib(cost), mib(room))
				}
				if room-cost < cost && room < artCacheLimit {
					t.Errorf("%s holds %.1f MiB on screen and the cache keeps %.1f: less room than another screen, and under its limit of %d",
						at, mib(cost), mib(room), artCacheLimit>>20)
				}
				if 2*cost <= artCacheFloor && room != artCacheFloor {
					t.Errorf("%s holds %.1f MiB on screen and the cache keeps %.1f, want the floor's %d where 64 was kept",
						at, mib(cost), mib(room), artCacheFloor>>20)
				}
			}
		}
	}
}
