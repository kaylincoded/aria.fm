package app

import (
	"encoding/json"
	"errors"
	"net/url"
	"testing"
	"time"

	"aria.fm/internal/store"
	"aria.fm/pkg/types"
)

// A trimmed queryArtistOverview payload. Avatar sources are smallest-first to
// prove the parser re-sorts them largest-first, as the UI expects.
const overviewFixture = `{
  "data": {
    "artistUnion": {
      "stats": { "monthlyListeners": 65234 },
      "relatedContent": {
        "relatedArtists": {
          "totalCount": 2,
          "items": [
            {
              "id": "0PVSAgSXtBcJHDzvOvVpVc",
              "uri": "spotify:artist:0PVSAgSXtBcJHDzvOvVpVc",
              "profile": { "name": "Foxing" },
              "visuals": {
                "avatarImage": {
                  "sources": [
                    { "url": "https://i.scdn.co/image/small", "width": 160, "height": 160 },
                    { "url": "https://i.scdn.co/image/large", "width": 640, "height": 640 }
                  ]
                }
              }
            },
            {
              "id": "2wpJOPmf1TIOzXB8pnq6xM",
              "uri": "spotify:artist:2wpJOPmf1TIOzXB8pnq6xM",
              "profile": { "name": "Tigers Jaw" },
              "visuals": { "avatarImage": { "sources": [] } }
            }
          ]
        }
      }
    }
  }
}`

// buildOverviewURL must JSON-encode the variables so an artist id can't break
// out of the JSON structure (aria.fm-2nn). A crafted id containing a quote
// must land intact inside the uri field, not alter the surrounding object.
func TestBuildOverviewURL_EscapesID(t *testing.T) {
	const evilID = `x","injected":"pwned`
	u, err := url.Parse(buildOverviewURL(evilID))
	if err != nil {
		t.Fatalf("buildOverviewURL produced unparseable URL: %v", err)
	}
	varsRaw := u.Query().Get("variables")
	if varsRaw == "" {
		t.Fatal("no variables query param")
	}
	var vars map[string]any
	if err := json.Unmarshal([]byte(varsRaw), &vars); err != nil {
		t.Fatalf("variables is not valid JSON: %v (raw %q)", err, varsRaw)
	}
	if got := vars["uri"]; got != "spotify:artist:"+evilID {
		t.Errorf("uri = %v, want the id carried verbatim inside the field", got)
	}
	if _, injected := vars["injected"]; injected {
		t.Error("id broke out of the JSON: unexpected top-level key present")
	}
}

func TestParseArtistOverview(t *testing.T) {
	ov, err := parseArtistOverview([]byte(overviewFixture))
	if err != nil {
		t.Fatalf("parseArtistOverview: %v", err)
	}
	if ov.MonthlyListeners != 65234 {
		t.Errorf("monthly listeners = %d, want 65234", ov.MonthlyListeners)
	}
	if len(ov.Related) != 2 {
		t.Fatalf("related count = %d, want 2", len(ov.Related))
	}

	fox := ov.Related[0]
	if fox.ID != "0PVSAgSXtBcJHDzvOvVpVc" || fox.Name != "Foxing" {
		t.Errorf("first related = %q/%q, want Foxing", fox.ID, fox.Name)
	}
	if fox.URI != "spotify:artist:0PVSAgSXtBcJHDzvOvVpVc" {
		t.Errorf("first related URI = %q", fox.URI)
	}
	// Largest-first, matching the Web API image ordering.
	if len(fox.Images) != 2 || fox.Images[0].Width != 640 || fox.Images[1].Width != 160 {
		t.Errorf("images not sorted largest-first: %+v", fox.Images)
	}

	// Missing avatar sources must not break the entry — empty Images is fine.
	tj := ov.Related[1]
	if tj.Name != "Tigers Jaw" || len(tj.Images) != 0 {
		t.Errorf("second related = %+v, want Tigers Jaw with no images", tj)
	}
}

// A stale persisted-query hash comes back HTTP 200 with a GraphQL error and
// null data — parse must surface it as an error, not zero values.
func TestParseArtistOverview_GraphQLError(t *testing.T) {
	raw := `{"data":null,"errors":[{"message":"PersistedQueryNotFound"}]}`
	if _, err := parseArtistOverview([]byte(raw)); err == nil {
		t.Fatal("want error for GraphQL error payload, got nil")
	}
}

// An artist with no related content parses cleanly to an empty slice.
func TestParseArtistOverview_NoRelated(t *testing.T) {
	raw := `{"data":{"artistUnion":{"stats":{"monthlyListeners":12}}}}`
	ov, err := parseArtistOverview([]byte(raw))
	if err != nil {
		t.Fatalf("parseArtistOverview: %v", err)
	}
	if ov.MonthlyListeners != 12 || len(ov.Related) != 0 {
		t.Errorf("got %+v, want 12 listeners and no related", ov)
	}
}

func TestParseArtistOverview_Malformed(t *testing.T) {
	if _, err := parseArtistOverview([]byte("not json")); err == nil {
		t.Fatal("want error for malformed payload, got nil")
	}
}

// --- GetArtistRelated cache + fail-soft behavior -------------------------
//
// librespot is nil, so any network path fails: the no-session case.

func newTestApp(t *testing.T) *App {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return &App{metaStore: st}
}

// Fail-soft: fetch failure returns an empty non-nil slice and writes
// nothing to the store.
func TestGetArtistRelated_FailSoft(t *testing.T) {
	a := newTestApp(t)
	got := a.GetArtistRelated("someartist")
	if got == nil || len(got) != 0 {
		t.Fatalf("want empty non-nil slice, got %#v", got)
	}
	if _, ok, _ := a.metaStore.GetEntity("artist_related", "someartist"); ok {
		t.Fatal("failure must not write a cache row")
	}
}

// Warm cache: a stored row is returned verbatim with no fetch attempt
// (librespot is nil — touching the network would return empty instead).
func TestGetArtistRelated_WarmCache(t *testing.T) {
	a := newTestApp(t)
	want := []types.Artist{{ID: "abc", Name: "Foxing", URI: "spotify:artist:abc"}}
	data, _ := json.Marshal(want)
	if err := a.metaStore.PutEntity("artist_related", "someartist", "", string(data)); err != nil {
		t.Fatalf("PutEntity: %v", err)
	}
	got := a.GetArtistRelated("someartist")
	if len(got) != 1 || got[0].ID != "abc" || got[0].Name != "Foxing" {
		t.Fatalf("want cached row back, got %#v", got)
	}
}

// Corrupt row: unmarshal failure falls through to the fetch path (which
// fails soft here) rather than returning garbage or panicking.
func TestGetArtistRelated_CorruptRow(t *testing.T) {
	a := newTestApp(t)
	if err := a.metaStore.PutEntity("artist_related", "someartist", "", "not json"); err != nil {
		t.Fatalf("PutEntity: %v", err)
	}
	got := a.GetArtistRelated("someartist")
	if got == nil || len(got) != 0 {
		t.Fatalf("corrupt row must fall through to fetch (fail-soft empty), got %#v", got)
	}
}

// The artist_related kind must be accepted by the store — a regression
// guard for the allowlist + migration (caching silently no-ops without it).
func TestStoreAcceptsArtistRelatedKind(t *testing.T) {
	a := newTestApp(t)
	if err := a.metaStore.PutEntity("artist_related", "x", "", "[]"); err != nil {
		t.Fatalf("PutEntity(artist_related): %v", err)
	}
	if _, ok, err := a.metaStore.GetEntity("artist_related", "x"); err != nil || !ok {
		t.Fatalf("GetEntity(artist_related): ok=%v err=%v", ok, err)
	}
}

// Warm cache: a stored count is returned with no fetch attempt, and the
// failing background refresh must not disturb the row.
func TestGetArtistMonthlyListeners_WarmCache(t *testing.T) {
	a := newTestApp(t)
	if err := a.metaStore.PutEntity("artist_listeners", "someartist", "", "65234"); err != nil {
		t.Fatalf("PutEntity: %v", err)
	}
	got, err := a.GetArtistMonthlyListeners("someartist")
	if err != nil || got != 65234 {
		t.Fatalf("want cached 65234, got %d err=%v", got, err)
	}
}

// Cold miss with no session: surfaces the error (the UI falls back to
// followers) and writes nothing.
func TestGetArtistMonthlyListeners_ColdMiss(t *testing.T) {
	a := newTestApp(t)
	if _, err := a.GetArtistMonthlyListeners("someartist"); err == nil {
		t.Fatal("want error with no librespot session")
	}
	if _, ok, _ := a.metaStore.GetEntity("artist_listeners", "someartist"); ok {
		t.Fatal("failure must not write a cache row")
	}
}

// Corrupt or zero rows fall through to the fetch path rather than being
// served.
func TestGetArtistMonthlyListeners_BadRow(t *testing.T) {
	a := newTestApp(t)
	for _, bad := range []string{"not json", "0"} {
		if err := a.metaStore.PutEntity("artist_listeners", "someartist", "", bad); err != nil {
			t.Fatalf("PutEntity: %v", err)
		}
		if _, err := a.GetArtistMonthlyListeners("someartist"); err == nil {
			t.Fatalf("row %q must fall through to fetch (errors without a session)", bad)
		}
	}
}

// The artist_listeners kind must be accepted by the store — allowlist +
// migration regression guard, same as artist_related.
func TestStoreAcceptsArtistListenersKind(t *testing.T) {
	a := newTestApp(t)
	if err := a.metaStore.PutEntity("artist_listeners", "x", "", "1"); err != nil {
		t.Fatalf("PutEntity(artist_listeners): %v", err)
	}
	if _, ok, err := a.metaStore.GetEntity("artist_listeners", "x"); err != nil || !ok {
		t.Fatalf("GetEntity(artist_listeners): ok=%v err=%v", ok, err)
	}
}

// overviewPlayer answers AuthedGet from a queue, one body or error per call.
type overviewPlayer struct {
	fakePlayer
	bodies []string
	errs   []error
	calls  int
	urls   []string
}

func (p *overviewPlayer) AuthedGet(u string) ([]byte, error) {
	p.urls = append(p.urls, u)
	i := p.calls
	p.calls++
	if i < len(p.errs) && p.errs[i] != nil {
		return nil, p.errs[i]
	}
	if i < len(p.bodies) {
		return []byte(p.bodies[i]), nil
	}
	return nil, errors.New("no more answers")
}

// The answer pathfinder gives when its discography backend fails: GraphQL
// null propagation takes the whole of data with it (aria.fm-dd0e).
const overviewServerError = `{"errors":[{"message":"Exception while fetching data (/artistUnion/discography/popularReleasesAlbums) : Server error",` +
	`"path":["artistUnion","discography","popularReleasesAlbums"],"extensions":{"classification":"DataFetchingException","service":"pathfinder"}}],"data":null}`

const overviewOK = `{"data":{"artistUnion":{"stats":{"monthlyListeners":4885257}}}}`

func overviewApp(t *testing.T, p *overviewPlayer) *App {
	a := newTestApp(t)
	a.librespot = p
	return a
}

func fastOverviewRetries(t *testing.T) {
	t.Helper()
	old := overviewRetryWaits
	overviewRetryWaits = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { overviewRetryWaits = old })
}

// One failed answer from pathfinder's backend used to leave the artist with
// no listener count until the page was opened again (aria.fm-dd0e).
func TestArtistOverviewAsksAgainAfterAServerError(t *testing.T) {
	fastOverviewRetries(t)
	p := &overviewPlayer{bodies: []string{overviewServerError, overviewOK}}
	a := overviewApp(t, p)
	n, err := a.GetArtistMonthlyListeners("3zxKH0qp3nBCuPZCZT5Vaf")
	if err != nil || n != 4885257 {
		t.Fatalf("got %d, %v; want 4885257 after a second ask", n, err)
	}
}

// A gateway timeout on the request itself is asked again too.
func TestArtistOverviewAsksAgainAfterAGatewayTimeout(t *testing.T) {
	fastOverviewRetries(t)
	p := &overviewPlayer{
		errs:   []error{errors.New("Deadline expired before operation could complete { Response status code: 504 Gateway Timeout }")},
		bodies: []string{"", overviewOK},
	}
	a := overviewApp(t, p)
	if n, err := a.GetArtistMonthlyListeners("x"); err != nil || n != 4885257 {
		t.Fatalf("got %d, %v; want 4885257 after a second ask", n, err)
	}
}

// The asking stops: three answers, then the failure is reported.
func TestArtistOverviewGivesUpAfterThreeServerErrors(t *testing.T) {
	fastOverviewRetries(t)
	p := &overviewPlayer{bodies: []string{overviewServerError, overviewServerError, overviewServerError, overviewOK}}
	a := overviewApp(t, p)
	if _, err := a.GetArtistMonthlyListeners("x"); err == nil {
		t.Fatal("want an error after three server errors")
	}
	if p.calls != 3 {
		t.Fatalf("asked %d times, want 3", p.calls)
	}
}

// A stale hash will not fix itself; asking again only adds load.
func TestArtistOverviewDoesNotAskAgainForAStaleHash(t *testing.T) {
	fastOverviewRetries(t)
	p := &overviewPlayer{bodies: []string{`{"data":null,"errors":[{"message":"PersistedQueryNotFound"}]}`, overviewOK}}
	a := overviewApp(t, p)
	if _, err := a.GetArtistMonthlyListeners("x"); err == nil {
		t.Fatal("want the stale-hash error")
	}
	if p.calls != 1 {
		t.Fatalf("asked %d times, want 1", p.calls)
	}
}

// The listener count comes from the now-playing artist query, which does not
// fetch the discography whose backend fails the overview query for whole
// stretches (aria.fm-dd0e). Probed live: Good Charlotte answered 10 of 10
// there and 1 of 6 through the overview.
func TestListenersAskTheQueryWithoutTheDiscography(t *testing.T) {
	fastOverviewRetries(t)
	p := &overviewPlayer{bodies: []string{overviewOK}}
	a := overviewApp(t, p)
	if n, err := a.GetArtistMonthlyListeners("5aYyPjAsLj7UzANzdupwnS"); err != nil || n != 4885257 {
		t.Fatalf("got %d, %v", n, err)
	}
	u, err := url.Parse(p.urls[0])
	if err != nil {
		t.Fatal(err)
	}
	if op := u.Query().Get("operationName"); op != "queryNpvArtist" {
		t.Fatalf("asked %q, want queryNpvArtist", op)
	}
	var vars map[string]any
	if err := json.Unmarshal([]byte(u.Query().Get("variables")), &vars); err != nil {
		t.Fatal(err)
	}
	if vars["artistUri"] != "spotify:artist:5aYyPjAsLj7UzANzdupwnS" {
		t.Fatalf("variables = %v", vars)
	}
}
