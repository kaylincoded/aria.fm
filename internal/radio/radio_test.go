package radio

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

// --- fake backend ---

type fakeBackend struct {
	context    []byte            // GetAutoplayContext success payload (default)
	contextErr error             // ...or a default error for any seed
	bySeed     map[string][]byte // per-seed context override
	errBySeed  map[string]error  // per-seed context error override
	pages      map[string][]byte // AuthedGet: url -> payload
	pageErr    map[string]error  // AuthedGet: url -> error
	artist     string            // PrimaryArtistURI result
	artistErr  error

	seeds []string // seeds passed to GetAutoplayContext
	urls  []string // urls passed to AuthedGet
}

func (f *fakeBackend) GetAutoplayContext(seed string) ([]byte, error) {
	f.seeds = append(f.seeds, seed)
	if f.errBySeed != nil {
		if e, ok := f.errBySeed[seed]; ok {
			return nil, e
		}
	}
	if f.bySeed != nil {
		if b, ok := f.bySeed[seed]; ok {
			return b, nil
		}
	}
	if f.contextErr != nil {
		return nil, f.contextErr
	}
	return f.context, nil
}

func (f *fakeBackend) AuthedGet(url string) ([]byte, error) {
	f.urls = append(f.urls, url)
	if f.pageErr != nil {
		if e, ok := f.pageErr[url]; ok {
			return nil, e
		}
	}
	if b, ok := f.pages[url]; ok {
		return b, nil
	}
	return nil, fmt.Errorf("no fixture for %s", url)
}

func (f *fakeBackend) PrimaryArtistURI(track string) (string, error) {
	return f.artist, f.artistErr
}

// --- JSON builders for controlled inputs ---

func ctxJSON(next string, uris ...string) []byte {
	type tr struct {
		URI string `json:"uri"`
	}
	page := map[string]any{"nextPageUrl": next}
	ts := make([]tr, len(uris))
	for i, u := range uris {
		ts[i] = tr{u}
	}
	page["tracks"] = ts
	b, _ := json.Marshal(map[string]any{"pages": []any{page}})
	return b
}

func pageJSON(next string, uris ...string) []byte {
	type tr struct {
		URI string `json:"uri"`
	}
	ts := make([]tr, len(uris))
	for i, u := range uris {
		ts[i] = tr{u}
	}
	b, _ := json.Marshal(map[string]any{"tracks": ts, "next_page_url": next})
	return b
}

// --- parsing against RECORDED fixtures (shape drift guard) ---

func TestParseContext_Fixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/autoplay_context.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	uris, next, err := parseContext(raw)
	if err != nil {
		t.Fatalf("parseContext: %v", err)
	}
	if len(uris) == 0 {
		t.Fatal("expected tracks from recorded autoplay context, got 0")
	}
	for _, u := range uris {
		if !strings.HasPrefix(u, "spotify:track:") {
			t.Fatalf("non-track URI in context: %q", u)
		}
	}
	if !strings.HasPrefix(next, "hm://") {
		t.Fatalf("expected hm:// continuation, got %q", next)
	}
}

func TestParseRadioPage_Fixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/radio_page.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	uris, next, err := parseRadioPage(raw)
	if err != nil {
		t.Fatalf("parseRadioPage: %v", err)
	}
	if len(uris) == 0 {
		t.Fatal("expected tracks from recorded radio page, got 0")
	}
	for _, u := range uris {
		if !strings.HasPrefix(u, "spotify:track:") {
			t.Fatalf("non-track URI in page: %q", u)
		}
	}
	if next == "" {
		t.Fatal("expected a continuation URL on the recorded page")
	}
}

// --- hermes rewrite ---

func TestHermesToHTTPS(t *testing.T) {
	cases := []struct {
		in, want string
		wantErr  bool
	}{
		{"hm://radio-apollo/v3/tracks/spotify:station:artist:X?count=50", spclientHost + "radio-apollo/v3/tracks/spotify:station:artist:X?count=50", false},
		{"hm://radio-router/v3/tracks/spotify:station:album:Y", spclientHost + "radio-router/v3/tracks/spotify:station:album:Y", false},
		{"https://spclient.wg.spotify.com/already/https", "https://spclient.wg.spotify.com/already/https", false},
		{"ftp://nope", "", true},
		{"", "", true},
	}
	for _, c := range cases {
		got, err := hermesToHTTPS(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("hermesToHTTPS(%q): expected error, got %q", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("hermesToHTTPS(%q): %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("hermesToHTTPS(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// --- Open ---

func TestOpen_ArtistSeed(t *testing.T) {
	f := &fakeBackend{context: ctxJSON("hm://radio-apollo/next", "spotify:track:a", "spotify:track:b")}
	st, err := Open(f, "spotify:artist:X")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if st.Seed != "spotify:artist:X" {
		t.Errorf("Seed = %q, want the artist seed", st.Seed)
	}
	got, err := st.Take(2)
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if strings.Join(got, ",") != "spotify:track:a,spotify:track:b" {
		t.Errorf("first batch = %v", got)
	}
}

func TestOpen_TrackFallsBackToArtist(t *testing.T) {
	f := &fakeBackend{
		errBySeed: map[string]error{"spotify:track:T": ErrNoStation},
		bySeed:    map[string][]byte{"spotify:artist:A": ctxJSON("", "spotify:track:x")},
		artist:    "spotify:artist:A",
	}
	st, err := Open(f, "spotify:track:T")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if st.Seed != "spotify:artist:A" {
		t.Errorf("Seed = %q, want fallback artist", st.Seed)
	}
	// It must have tried the track first, then the artist.
	if len(f.seeds) != 2 || f.seeds[0] != "spotify:track:T" || f.seeds[1] != "spotify:artist:A" {
		t.Errorf("seed sequence = %v, want [track artist]", f.seeds)
	}
}

func TestOpen_TrackNoArtist_NoStation(t *testing.T) {
	f := &fakeBackend{
		errBySeed: map[string]error{"spotify:track:T": ErrNoStation},
		artistErr: ErrNoStation,
	}
	_, err := Open(f, "spotify:track:T")
	if !errors.Is(err, ErrNoStation) {
		t.Fatalf("err = %v, want ErrNoStation", err)
	}
}

func TestOpen_EmptyStation_NoStation(t *testing.T) {
	f := &fakeBackend{context: ctxJSON("")} // no tracks, no next page
	_, err := Open(f, "spotify:artist:X")
	if !errors.Is(err, ErrNoStation) {
		t.Fatalf("err = %v, want ErrNoStation", err)
	}
}

// --- Take: paging across the context→page boundary ---

func TestTake_PagesAcrossBoundary(t *testing.T) {
	f := &fakeBackend{
		context: ctxJSON("hm://radio-apollo/p2", "spotify:track:1", "spotify:track:2"),
		pages: map[string][]byte{
			spclientHost + "radio-apollo/p2": pageJSON("hm://radio-apollo/p3", "spotify:track:3", "spotify:track:4"),
			spclientHost + "radio-apollo/p3": pageJSON("", "spotify:track:5"),
		},
	}
	st, err := Open(f, "spotify:artist:X")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	// Ask for more than the first page holds → forces a page fetch.
	got, err := st.Take(3)
	if err != nil {
		t.Fatalf("Take(3): %v", err)
	}
	if strings.Join(got, ",") != "spotify:track:1,spotify:track:2,spotify:track:3" {
		t.Fatalf("Take(3) = %v", got)
	}
	// Drain the rest across the remaining pages.
	rest, err := st.Take(10)
	if err != nil {
		t.Fatalf("Take(10): %v", err)
	}
	if strings.Join(rest, ",") != "spotify:track:4,spotify:track:5" {
		t.Fatalf("rest = %v", rest)
	}
	if !st.Exhausted() {
		t.Error("station should be exhausted after draining all pages")
	}
	if _, err := st.Take(1); !errors.Is(err, ErrExhausted) {
		t.Errorf("Take after drain = %v, want ErrExhausted", err)
	}
}

// --- Take: cross-page de-duplication ---

func TestTake_DedupesAcrossPages(t *testing.T) {
	f := &fakeBackend{
		context: ctxJSON("hm://radio-apollo/p2", "spotify:track:1", "spotify:track:2"),
		pages: map[string][]byte{
			// p2 repeats track:2 (already served) and an empty URI.
			spclientHost + "radio-apollo/p2": pageJSON("", "spotify:track:2", "", "spotify:track:3"),
		},
	}
	st, err := Open(f, "spotify:artist:X")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	all, err := st.Take(100)
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if strings.Join(all, ",") != "spotify:track:1,spotify:track:2,spotify:track:3" {
		t.Fatalf("deduped stream = %v", all)
	}
}

// --- Take: mid-page fetch error yields buffered tracks, not a hard error ---

func TestTake_PageErrorReturnsBuffered(t *testing.T) {
	f := &fakeBackend{
		context: ctxJSON("hm://radio-apollo/p2", "spotify:track:1"),
		pageErr: map[string]error{spclientHost + "radio-apollo/p2": errors.New("boom")},
	}
	st, err := Open(f, "spotify:artist:X")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	got, err := st.Take(5)
	if err != nil {
		t.Fatalf("Take should degrade gracefully with buffered tracks, got %v", err)
	}
	if strings.Join(got, ",") != "spotify:track:1" {
		t.Fatalf("got = %v, want the one buffered track", got)
	}
	// With nothing buffered, the same error now surfaces.
	if _, err := st.Take(5); err == nil {
		t.Error("expected the page error to surface once the buffer is empty")
	}
}

func TestExclude_SkipsAlreadyServed(t *testing.T) {
	f := &fakeBackend{
		context: ctxJSON("hm://radio-apollo/p2", "spotify:track:1", "spotify:track:2", "spotify:track:3"),
		pages: map[string][]byte{
			// p2 re-offers track:2 (excluded) plus a fresh track:4.
			spclientHost + "radio-apollo/p2": pageJSON("", "spotify:track:2", "spotify:track:4"),
		},
	}
	st, err := Open(f, "spotify:artist:X")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	// Caller already queued tracks 1 and 2 from a displayed snapshot.
	st.Exclude([]string{"spotify:track:1", "spotify:track:2"})

	got, err := st.Take(100)
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	// 1 and 2 are gone from the buffer; 2 doesn't come back via p2 either.
	if strings.Join(got, ",") != "spotify:track:3,spotify:track:4" {
		t.Fatalf("continuation = %v, want only the unserved tracks", got)
	}
}

func TestTake_ZeroOrNegative(t *testing.T) {
	f := &fakeBackend{context: ctxJSON("", "spotify:track:1")}
	st, _ := Open(f, "spotify:artist:X")
	if got, err := st.Take(0); err != nil || got != nil {
		t.Errorf("Take(0) = %v, %v; want nil, nil", got, err)
	}
}
