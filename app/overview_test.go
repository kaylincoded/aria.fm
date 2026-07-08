package app

import (
	"testing"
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
