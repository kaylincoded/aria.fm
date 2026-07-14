package app

import (
	"encoding/json"
	"testing"
	"time"

	"aria.fm/pkg/types"
)

func TestEntityFresh(t *testing.T) {
	now := time.Now().Unix()
	cases := []struct {
		name     string
		kind     string
		cachedAt int64
		want     bool
	}{
		{"fresh row inside ttl", "artist_related", now - 60, true},
		{"stale row past ttl", "artist_related", now - int64((25 * time.Hour).Seconds()), false},
		{"artists stay fresh a week", "artists", now - int64((6 * 24 * time.Hour).Seconds()), true},
		{"unknown kind never stale", "no_such_kind", 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := entityFresh(tc.kind, tc.cachedAt); got != tc.want {
				t.Fatalf("entityFresh(%q, %d) = %v, want %v", tc.kind, tc.cachedAt, got, tc.want)
			}
		})
	}
}

// A stale cache row is still served immediately (stale-while-revalidate) —
// the background refresh must never block or blank the response. The
// revalidation itself fails soft here (nil librespot), leaving the row.
func TestGetArtistRelated_StaleRowStillServes(t *testing.T) {
	a := newTestApp(t)
	want := []types.Artist{{ID: "abc", Name: "Foxing", URI: "spotify:artist:abc"}}
	data, _ := json.Marshal(want)
	if err := a.metaStore.PutEntity("artist_related", "someartist", "", string(data)); err != nil {
		t.Fatalf("PutEntity: %v", err)
	}
	// Age the row past artist_related's 24h TTL.
	if _, err := a.metaStore.DB().Exec(
		"UPDATE artist_related SET cached_at = 0 WHERE id = ?", "someartist",
	); err != nil {
		t.Fatalf("age row: %v", err)
	}
	got, err := a.GetArtistRelated("someartist")
	if err != nil {
		t.Fatalf("stale row read: %v", err)
	}
	if len(got) != 1 || got[0].ID != "abc" {
		t.Fatalf("stale row must still be served, got %#v", got)
	}
}
