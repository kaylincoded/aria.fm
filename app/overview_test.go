package app

import (
	"encoding/json"
	"net/url"
	"testing"

	"aria.fm/internal/store"
	"aria.fm/pkg/types"
)

// A trimmed-but-faithful queryArtistOverview payload: stats plus two related
// artists, with avatarImage sources deliberately smallest-first to prove we
// re-sort largest-first (the Web API convention the frontend relies on:
// images[1] = medium thumb, images[0] = full-size).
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
// These run against a real in-memory metaStore with librespot nil, so any
// path that reaches the network errors out ("librespot not loaded") —
// which is exactly the no-session case the fail-soft contract covers.

func newTestApp(t *testing.T) *App {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return &App{metaStore: st}
}

// No session: a fetch failure before the session is up surfaces as an
// error (retryable — the frontend refetches on session:connected) and
// writes nothing to the store.
func TestGetArtistRelated_NoSessionIsRetryable(t *testing.T) {
	a := newTestApp(t)
	got, err := a.GetArtistRelated("someartist")
	if err == nil {
		t.Fatalf("want retryable error with no session, got %#v", got)
	}
	if _, _, ok, _ := a.metaStore.GetEntity("artist_related", "someartist"); ok {
		t.Fatal("failure must not write a cache row")
	}
}

// Connected session: a fetch failure (here: nil librespot standing in for
// a rotated query hash) stays fail-soft — empty non-nil slice, no error.
func TestGetArtistRelated_FailSoftWhenConnected(t *testing.T) {
	a := newTestApp(t)
	a.sessionState = SessionConnected
	got, err := a.GetArtistRelated("someartist")
	if err != nil {
		t.Fatalf("connected fetch failure must stay fail-soft, got err %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("want empty non-nil slice, got %#v", got)
	}
}

// Warm cache: a stored row is returned verbatim with no fetch attempt
// (librespot is nil — touching the network would error instead).
func TestGetArtistRelated_WarmCache(t *testing.T) {
	a := newTestApp(t)
	want := []types.Artist{{ID: "abc", Name: "Foxing", URI: "spotify:artist:abc"}}
	data, _ := json.Marshal(want)
	if err := a.metaStore.PutEntity("artist_related", "someartist", "", string(data)); err != nil {
		t.Fatalf("PutEntity: %v", err)
	}
	got, err := a.GetArtistRelated("someartist")
	if err != nil {
		t.Fatalf("warm cache read: %v", err)
	}
	if len(got) != 1 || got[0].ID != "abc" || got[0].Name != "Foxing" {
		t.Fatalf("want cached row back, got %#v", got)
	}
}

// Corrupt row: unmarshal failure falls through to the fetch path rather
// than returning garbage or panicking (and with no session here, that
// fetch failure surfaces as the retryable error).
func TestGetArtistRelated_CorruptRow(t *testing.T) {
	a := newTestApp(t)
	if err := a.metaStore.PutEntity("artist_related", "someartist", "", "not json"); err != nil {
		t.Fatalf("PutEntity: %v", err)
	}
	got, err := a.GetArtistRelated("someartist")
	if err == nil && len(got) != 0 {
		t.Fatalf("corrupt row must fall through to fetch, got %#v", got)
	}
}

// The artist_related kind must be accepted by the store — a regression
// guard for the allowlist + migration (caching silently no-ops without it).
func TestStoreAcceptsArtistRelatedKind(t *testing.T) {
	a := newTestApp(t)
	if err := a.metaStore.PutEntity("artist_related", "x", "", "[]"); err != nil {
		t.Fatalf("PutEntity(artist_related): %v", err)
	}
	if _, _, ok, err := a.metaStore.GetEntity("artist_related", "x"); err != nil || !ok {
		t.Fatalf("GetEntity(artist_related): ok=%v err=%v", ok, err)
	}
}
