package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// Search through the session (aria.fm-q0ea): which hash is asked, what a
// retired hash, a rate limit and a stray answer do, and how the answer maps
// onto the Web API's results the Search page and palette already read.

// uriScheme is the catalog's uri prefix ("<service>:"), taken from a type
// that already names it.
var uriScheme = strings.TrimSuffix(types.ShowURI, "show:")

// fixture puts the uri scheme into a hand-built answer: {S} for it.
func fixture(s string) []byte { return []byte(strings.ReplaceAll(s, "{S}", uriScheme)) }

// sentRequest is one request the fake engine was asked to send.
type sentRequest struct {
	method, url string
	headers     map[string]string
	op, hash    string
	vars        map[string]any
}

// scriptedAnswer is one answer of the fake engine.
type scriptedAnswer struct {
	status int
	body   []byte
	retry  time.Duration
	err    error
}

// searchEngine answers signed requests from a script, the last answer
// repeating, and keeps what it was sent.
type searchEngine struct {
	mu      sync.Mutex
	answers []scriptedAnswer
	sent    []sentRequest
}

func (e *searchEngine) send(method, url string, headers map[string]string, body []byte) (int, []byte, time.Duration, error) {
	var req struct {
		Op   string         `json:"operationName"`
		Vars map[string]any `json:"variables"`
		Ext  struct {
			PQ struct {
				Hash string `json:"sha256Hash"`
			} `json:"persistedQuery"`
		} `json:"extensions"`
	}
	_ = json.Unmarshal(body, &req)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sent = append(e.sent, sentRequest{method, url, headers, req.Op, req.Ext.PQ.Hash, req.Vars})
	a := e.answers[min(len(e.sent)-1, len(e.answers)-1)]
	return a.status, a.body, a.retry, a.err
}

func (e *searchEngine) ops() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []string
	for _, s := range e.sent {
		out = append(out, s.op+":"+s.hash[:4])
	}
	return out
}

// searchPlayer is a player whose engine signs requests through e.
type searchPlayer struct {
	player
	e *searchEngine
}

func (p *searchPlayer) CanAuthedRequest() bool { return true }
func (p *searchPlayer) AuthedRequest(method, url string, headers map[string]string, body []byte) (int, []byte, time.Duration, error) {
	return p.e.send(method, url, headers, body)
}

// searchApp is an App whose engine answers from answers and whose Web API
// is f.
func searchApp(t *testing.T, answers ...scriptedAnswer) (*App, *searchEngine, *fakeAPI) {
	t.Helper()
	t.Setenv("ARIA_SEARCH", "")
	e := &searchEngine{answers: answers}
	a, _, f := editAppAs(t, func(p player) player { return &searchPlayer{player: p, e: e} })
	return a, e, f
}

// testClock is a now() a test moves by hand.
type testClock struct{ t time.Time }

func (c *testClock) now() time.Time { return c.t }

func newTestSearch(answers ...scriptedAnswer) (*pathSearch, *searchEngine, *testClock) {
	e := &searchEngine{answers: answers}
	c := &testClock{time.Date(2026, 12, 31, 3, 0, 0, 0, time.UTC)}
	return newPathSearch(e.send, c.now), e, c
}

var (
	allKinds  = []string{"track", "album", "artist", "playlist", "show", "episode"}
	retired   = scriptedAnswer{status: http.StatusPreconditionFailed, body: []byte(`{"errors":[{"message":"PersistedQueryNotFound"}]}`)}
	webRefuse = &webapi.APIError{Status: http.StatusForbidden, Message: "Forbidden"}
)

func ok(body string) scriptedAnswer { return scriptedAnswer{status: 200, body: fixture(body)} }

// desktopAnswer is a searchDesktop answer with one of every kind, and a
// result of each kind the listener cannot have here, which is skipped.
const desktopAnswer = `{"data":{"searchV2":{
 "tracksV2":{"totalCount":120,"items":[
  {"item":{"__typename":"TrackResponseWrapper","data":{"__typename":"Track","uri":"{S}track:t1","name":"Song One",
   "duration":{"totalMilliseconds":201000},"contentRating":{"label":"EXPLICIT"},"playability":{"playable":true},
   "artists":{"items":[{"uri":"{S}artist:a1","profile":{"name":"Band"}},{"uri":"{S}artist:a2","profile":{"name":"Guest"}}]},
   "albumOfTrack":{"uri":"{S}album:al1","name":"First Record","coverArt":{"sources":[
    {"url":"https://i/64","width":64,"height":64},{"url":"https://i/640","width":640,"height":640},{"url":"https://i/300","width":300,"height":300}]}}}}},
  {"item":{"__typename":"RestrictedContent","data":{"__typename":"RestrictedContent"}}}]},
 "albumsV2":{"totalCount":7,"items":[
  {"__typename":"AlbumResponseWrapper","data":{"__typename":"Album","uri":"{S}album:al1","name":"First Record","type":"EP",
   "date":{"year":2019},"artists":{"items":[{"uri":"{S}artist:a1","profile":{"name":"Band"}}]},
   "coverArt":{"sources":[{"url":"https://i/al300","width":300,"height":300}]}}},
  {"__typename":"NotFound","data":{"__typename":"NotFound"}}]},
 "artists":{"totalCount":3,"items":[
  {"__typename":"ArtistResponseWrapper","data":{"__typename":"Artist","uri":"{S}artist:a1","profile":{"name":"Band"},
   "visuals":{"avatarImage":{"sources":[{"url":"https://i/av160","width":160,"height":160},{"url":"https://i/av640","width":640,"height":640}]}}}}]},
 "playlists":{"totalCount":2,"items":[
  {"__typename":"PlaylistResponseWrapper","data":{"__typename":"Playlist","uri":"{S}playlist:p1","name":"Best of Band",
   "description":"All the hits","images":{"items":[{"sources":[{"url":"https://i/pl","width":null,"height":null}]}]},
   "ownerV2":{"data":{"__typename":"User","name":"Band Official","username":"bandofficial","uri":"{S}user:bandofficial"}}}}]},
 "podcasts":{"totalCount":1,"items":[
  {"__typename":"PodcastResponseWrapper","data":{"__typename":"Podcast","uri":"{S}show:s1","name":"Band Talk",
   "publisher":{"name":"Talk Co"},"coverArt":{"sources":[{"url":"https://i/sh","width":300,"height":300}]}}}]},
 "episodes":{"totalCount":1,"items":[
  {"__typename":"EpisodeResponseWrapper","data":{"__typename":"Episode","uri":"{S}episode:e1","name":"Episode 4",
   "description":"Band visits","duration":{"totalMilliseconds":3600000},"contentRating":{"label":"NONE"},
   "releaseDate":{"isoString":"2026-11-02T00:00:00Z","precision":"DAY"},
   "coverArt":{"sources":[{"url":"https://i/ep","width":300,"height":300}]},
   "podcastV2":{"data":{"__typename":"Podcast","uri":"{S}show:s1","name":"Band Talk","coverArt":{"sources":[]}}}}}]}
}},"extensions":{}}`

// A retired hash (412) is passed over for the next, and the one that
// answered is where the next search starts.
func TestSessionSearchMovesPastARetiredHash(t *testing.T) {
	p, e, _ := newTestSearch(retired, ok(desktopAnswer))
	r, op, err := p.search("band", allKinds, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if op != "searchDesktop" || len(r.Tracks.Items) != 1 {
		t.Fatalf("op %q, %d tracks", op, len(r.Tracks.Items))
	}
	if _, _, err := p.search("band two", allKinds, 20, 0); err != nil {
		t.Fatal(err)
	}
	want := []string{"searchDesktop:" + searchDesktop.hashes[0][:4], "searchDesktop:" + searchDesktop.hashes[1][:4], "searchDesktop:" + searchDesktop.hashes[1][:4]}
	if got := e.ops(); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("asked %v, want %v", got, want)
	}
	s := e.sent[0]
	if s.method != http.MethodPost || s.url != pathfinderBase+"/v2/query" || s.headers["content-type"] == "" || s.headers["app-platform"] == "" {
		t.Errorf("sent %s %s %v", s.method, s.url, s.headers)
	}
	if s.vars["searchTerm"] != "band" || s.vars["limit"] != float64(20) || s.vars["offset"] != float64(0) {
		t.Errorf("variables %v", s.vars)
	}
}

// A GET-style retirement, a 200 saying the persisted query is not found,
// is passed over the same way.
func TestSessionSearchReadsPersistedQueryNotFoundAsRetired(t *testing.T) {
	p, e, _ := newTestSearch(ok(`{"errors":[{"message":"PersistedQueryNotFound"}]}`), ok(desktopAnswer))
	if _, _, err := p.search("band", allKinds, 20, 0); err != nil {
		t.Fatal(err)
	}
	if len(e.sent) != 2 {
		t.Errorf("asked %v", e.ops())
	}
}

// Every hash retired: the listener reads that search is unavailable, never
// an empty list that reads as "no matches", and the hashes are not walked
// again on every keystroke.
func TestSessionSearchAllRetiredSaysUnavailable(t *testing.T) {
	a, e, f := searchApp(t, retired)
	f.fails("Search", webRefuse)
	r, err := a.Search("band", allKinds, 20, 0)
	var un *SearchUnavailableError
	if !errors.As(err, &un) || r != nil {
		t.Fatalf("got %v, %v; want SearchUnavailableError and no results", r, err)
	}
	if got := err.Error(); got != "Search is unavailable right now. Try again later." {
		t.Errorf("copy %q", got)
	}
	if len(e.sent) != len(searchDesktop.hashes) {
		t.Errorf("asked %d hashes, want %d", len(e.sent), len(searchDesktop.hashes))
	}
	_, _ = a.Search("band two", allKinds, 20, 0)
	if len(e.sent) != len(searchDesktop.hashes) {
		t.Errorf("a retired query was asked again: %v", e.ops())
	}
}

// Session only (ARIA_SEARCH=session): every hash retired is unavailable
// without the Web API being asked.
func TestSessionSearchAloneAllRetiredSaysUnavailable(t *testing.T) {
	a, _, f := searchApp(t, retired)
	t.Setenv("ARIA_SEARCH", "session")
	_, err := a.Search("band", allKinds, 20, 0)
	var un *SearchUnavailableError
	if !errors.As(err, &un) {
		t.Fatalf("got %v", err)
	}
	if f.count("Search") != 0 {
		t.Error("the Web API was asked")
	}
}

// Every hash retired with the Web API still answering: the Web API's
// results, as before.
func TestSessionSearchAllRetiredFallsBackToTheWebAPI(t *testing.T) {
	a, _, f := searchApp(t, retired)
	f.returns("Search", &types.SearchResults{Tracks: &types.TracksPage{Items: []types.Track{{ID: "w1", Name: "Web Song", URI: uriScheme + "track:w1"}}}})
	r, err := a.Search("band", allKinds, 20, 0)
	if err != nil || len(r.Items) != 1 || r.Items[0].GetTrack().GetTitle() != "Web Song" {
		t.Fatalf("got %v, %v", r, err)
	}
}

// The policy's minimum: a Web API that refuses (the own-Client-ID case) is
// not asked while the session answers.
func TestSessionSearchAnswersWhileTheWebAPIRefuses(t *testing.T) {
	a, _, f := searchApp(t, ok(desktopAnswer))
	f.fails("Search", webRefuse)
	r, err := a.Search("band", allKinds, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Items) != 6 {
		t.Errorf("%d results, want one of each kind", len(r.Items))
	}
	if f.count("Search") != 0 {
		t.Error("the Web API was asked though the session answered")
	}
}

// An engine without signed requests searches the Web API, as before.
func TestSessionSearchOlderEngineUsesTheWebAPI(t *testing.T) {
	a, _, f := queueAppWithPlayer(t)
	f.returns("Search", &types.SearchResults{Tracks: &types.TracksPage{Items: []types.Track{{ID: "w1", Name: "Web Song"}}}})
	if _, err := a.Search("band", allKinds, 20, 0); err != nil {
		t.Fatal(err)
	}
	if f.count("Search") != 1 {
		t.Error("the Web API was not asked")
	}
}

// A 200 that is not a search result (another query's answer, GraphQL errors
// with no data) is not mapped into an empty search: it is an error, and the
// Web API answers.
func TestSessionSearchRefusesAnAnswerThatIsNotASearch(t *testing.T) {
	for _, body := range []string{
		`{"data":{"artistUnion":{"profile":{"name":"x"}}}}`,
		`{"errors":[{"message":"Validation error of type FieldUndefined"}]}`,
		`<html>gateway</html>`,
		`{"data":{"searchV2":null}}`,
	} {
		p, _, _ := newTestSearch(ok(body))
		if r, _, err := p.search("band", allKinds, 20, 0); !errors.Is(err, errSearchShape) || r != nil {
			t.Errorf("%s: got %v, %v", body, r, err)
		}
		a, _, f := searchApp(t, ok(body))
		f.returns("Search", &types.SearchResults{Tracks: &types.TracksPage{Items: []types.Track{{ID: "w1", Name: "Web Song"}}}})
		if r, err := a.Search("band", allKinds, 20, 0); err != nil || len(r.Items) != 1 {
			t.Errorf("%s: fallback got %v, %v", body, r, err)
		}
	}
}

// A 429 is honored: nothing is sent until its Retry-After has passed, and
// with no Web API behind it the listener is told how long.
func TestSessionSearchHonorsRetryAfter(t *testing.T) {
	p, e, c := newTestSearch(scriptedAnswer{status: http.StatusTooManyRequests, retry: 12 * time.Second}, ok(desktopAnswer))
	_, _, err := p.search("band", allKinds, 20, 0)
	var limited *searchLimitedError
	if !errors.As(err, &limited) {
		t.Fatalf("got %v", err)
	}
	if u := unavailable(err, c.t); u.Error() != "Search is unavailable right now. Try again in 12 seconds." {
		t.Errorf("copy %q", u.Error())
	}
	c.t = c.t.Add(11 * time.Second)
	if _, _, err := p.search("band", allKinds, 20, 0); !errors.As(err, &limited) || len(e.sent) != 1 {
		t.Fatalf("inside the wait: %v after %d requests", err, len(e.sent))
	}
	c.t = c.t.Add(2 * time.Second)
	if _, _, err := p.search("band", allKinds, 20, 0); err != nil || len(e.sent) != 2 {
		t.Fatalf("after the wait: %v after %d requests", err, len(e.sent))
	}
}

// A rate limit with the Web API refusing too reaches the listener as
// unavailable, with the wait.
func TestSessionSearchRateLimitedWithTheWebAPIRefusingSaysUnavailable(t *testing.T) {
	a, _, f := searchApp(t, scriptedAnswer{status: http.StatusTooManyRequests, retry: 3 * time.Minute})
	f.fails("Search", webRefuse)
	_, err := a.Search("band", allKinds, 20, 0)
	var un *SearchUnavailableError
	if !errors.As(err, &un) || !strings.Contains(err.Error(), "Try again in 3 minutes") {
		t.Fatalf("got %v", err)
	}
}

// A rate limit is not walked through the kind's other queries: the kind's
// own query being limited does not send searchDesktop.
func TestSessionSearchRateLimitIsNotRetriedOnAnotherQuery(t *testing.T) {
	p, e, _ := newTestSearch(scriptedAnswer{status: http.StatusTooManyRequests, retry: time.Second})
	if _, _, err := p.search("band", []string{"track"}, 20, 0); err == nil || len(e.sent) != 1 {
		t.Fatalf("%v after %v", err, e.ops())
	}
}

// One kind asks that kind's own query, and reads on from its next offset.
func TestSessionSearchOneKindAsksItsOwnQueryAndPages(t *testing.T) {
	p, e, _ := newTestSearch(ok(`{"data":{"searchV2":{"tracksV2":{"totalCount":300,"pagingInfo":{"nextOffset":40},"items":[
	 {"item":{"data":{"__typename":"Track","uri":"{S}track:t9","name":"Later Song","artists":{"items":[]},"albumOfTrack":{"uri":"{S}album:x","name":"X","coverArt":{"sources":[]}}}}}]}}}}`))
	r, op, err := p.search("band", []string{"track"}, 20, 20)
	if err != nil {
		t.Fatal(err)
	}
	if op != "searchTracks" || e.sent[0].vars["offset"] != float64(20) {
		t.Errorf("op %q vars %v", op, e.sent[0].vars)
	}
	tp := r.Tracks
	if len(tp.Items) != 1 || tp.Total != 300 || tp.Offset != 20 || tp.Next != "search?offset=40" || r.Albums != nil {
		t.Fatalf("page %+v", tp)
	}
	if got := webapi.SDKSearch(r, "").GetPage().GetNextCursor(); got != "40" {
		t.Errorf("next cursor %q, want 40", got)
	}
	// The last page says so.
	p2, _, _ := newTestSearch(ok(`{"data":{"searchV2":{"tracksV2":{"totalCount":41,"pagingInfo":{"nextOffset":null},"items":[]}}}}`))
	r2, _, _ := p2.search("band", []string{"track"}, 20, 40)
	if r2.Tracks.Next != "" {
		t.Errorf("last page next %q", r2.Tracks.Next)
	}
}

// A kind whose own query is retired is answered by searchDesktop.
func TestSessionSearchKindQueryRetiredFallsBackToDesktop(t *testing.T) {
	answers := make([]scriptedAnswer, 0, 3)
	for range searchKindQueries["album"].hashes {
		answers = append(answers, retired)
	}
	answers = append(answers, ok(desktopAnswer))
	p, e, _ := newTestSearch(answers...)
	r, op, err := p.search("band", []string{"album"}, 20, 0)
	if err != nil || op != "searchDesktop" || len(r.Albums.Items) != 1 {
		t.Fatalf("op %q, %v, %v (asked %v)", op, r, err, e.ops())
	}
}

// searchDesktop's answer has no paging: next comes from its total, past
// every item it gave, a skipped one included (it still took its place).
func TestSessionSearchDesktopNextFromTotal(t *testing.T) {
	p, _, _ := newTestSearch(ok(desktopAnswer))
	r, _, _ := p.search("band", []string{"episode", "track"}, 20, 0)
	if r.Tracks.Next != "search?offset=2" || r.Episodes.Next != "" {
		t.Errorf("tracks next %q, episodes next %q", r.Tracks.Next, r.Episodes.Next)
	}
}

// Every kind maps onto the Web API's shape: what the Search page and the
// palette draw (names, artists, art largest first, dates, owner, explicit).
func TestSessionSearchMapsEveryKind(t *testing.T) {
	p, _, _ := newTestSearch(ok(desktopAnswer))
	r, _, err := p.search("band", allKinds, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Tracks.Items) != 1 || len(r.Albums.Items) != 1 {
		t.Fatalf("restricted results were not skipped: %d tracks, %d albums", len(r.Tracks.Items), len(r.Albums.Items))
	}
	tr := r.Tracks.Items[0]
	yes := true
	want := types.Track{ID: "t1", URI: uriScheme + "track:t1", Name: "Song One", DurationMs: 201000, Explicit: true, IsPlayable: &yes,
		Artists: []types.Artist{{ID: "a1", URI: uriScheme + "artist:a1", Name: "Band"}, {ID: "a2", URI: uriScheme + "artist:a2", Name: "Guest"}},
		Album: types.Album{ID: "al1", URI: uriScheme + "album:al1", Name: "First Record", Images: []types.Image{
			{URL: "https://i/640", Width: 640, Height: 640}, {URL: "https://i/300", Width: 300, Height: 300}, {URL: "https://i/64", Width: 64, Height: 64}}}}
	if g, w := mustJSON(t, tr), mustJSON(t, want); g != w {
		t.Errorf("track\n got %s\nwant %s", g, w)
	}
	al := r.Albums.Items[0]
	if al.ID != "al1" || al.Name != "First Record" || al.AlbumType != "single" || al.ReleaseDate != "2019" ||
		al.ReleaseDatePrecision != "year" || len(al.Artists) != 1 || al.Artists[0].Name != "Band" || al.Images[0].URL != "https://i/al300" {
		t.Errorf("album %+v", al)
	}
	ar := r.Artists.Items[0]
	if ar.ID != "a1" || ar.Name != "Band" || ar.Images[0].URL != "https://i/av640" {
		t.Errorf("artist %+v", ar)
	}
	pl := r.Playlists.Items[0]
	if pl.ID != "p1" || pl.Name != "Best of Band" || pl.Description != "All the hits" || pl.Owner.ID != "bandofficial" ||
		pl.Owner.DisplayName != "Band Official" || pl.Images[0].URL != "https://i/pl" {
		t.Errorf("playlist %+v", pl)
	}
	sh := r.Shows.Items[0]
	if sh.ID != "s1" || sh.Name != "Band Talk" || sh.Publisher != "Talk Co" || sh.Images[0].URL != "https://i/sh" {
		t.Errorf("show %+v", sh)
	}
	ep := r.Episodes.Items[0]
	if ep.ID != "e1" || ep.Name != "Episode 4" || ep.DurationMs != 3600000 || ep.Explicit || ep.ReleaseDate != "2026-11-02" ||
		ep.ReleaseDatePrecision != "day" || ep.Show == nil || ep.Show.ID != "s1" || ep.Images[0].URL != "https://i/ep" {
		t.Errorf("episode %+v", ep)
	}
	if r.Tracks.Total != 120 || r.Albums.Total != 7 {
		t.Errorf("totals %d %d", r.Tracks.Total, r.Albums.Total)
	}
	// Through the same mapping the Web API's results take to the page.
	sdk := webapi.SDKSearch(r, "bandofficial")
	if len(sdk.Items) != 6 || !sdk.Items[3].GetPlaylist().GetOwnedByListener() {
		t.Errorf("sdk %d items, playlist owned %v", len(sdk.Items), sdk.Items[3].GetPlaylist().GetOwnedByListener())
	}
}

// Web API field filters become free text.
func TestSearchTermDropsFieldFilters(t *testing.T) {
	for in, want := range map[string]string{
		`track:"Get Lucky" artist:"Daft Punk"`: "Get Lucky Daft Punk",
		"isrc:USRC17607839":                    "USRC17607839",
		"  two  words ":                        "two words",
		`"   "`:                                "",
	} {
		if got := searchTerm(in); got != want {
			t.Errorf("searchTerm(%q) = %q, want %q", in, got, want)
		}
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// queueAppWithPlayer is editApp: an App whose engine has no signed requests.
func queueAppWithPlayer(t *testing.T) (*App, *fakePlayer, *fakeAPI) {
	t.Helper()
	t.Setenv("ARIA_SEARCH", "")
	return editApp(t)
}
