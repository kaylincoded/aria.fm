package app

import (
	"testing"

	"aria.fm/pkg/types"
)

func TestStationCacheGetMissThenPutHit(t *testing.T) {
	c := newStationCache()
	if got := c.get("spotify:artist:abc"); got != nil {
		t.Fatalf("get on empty cache = %+v, want nil", got)
	}
	view := &types.StationView{
		Seed: "spotify:artist:abc",
		Name: "Radio",
		Tracks: []types.Track{
			{URI: "spotify:track:1"},
			{URI: "spotify:track:2"},
		},
	}
	c.put("spotify:artist:abc", view)
	if got := c.get("spotify:artist:abc"); got != view {
		t.Fatalf("get after put = %+v, want %+v", got, view)
	}
}

func TestStationCacheSeedsAreIndependent(t *testing.T) {
	c := newStationCache()
	a := &types.StationView{Seed: "spotify:artist:a"}
	b := &types.StationView{Seed: "spotify:artist:b"}
	c.put("spotify:artist:a", a)
	c.put("spotify:artist:b", b)
	if got := c.get("spotify:artist:a"); got != a {
		t.Error("entry for seed a was clobbered by seed b")
	}
	if got := c.get("spotify:artist:b"); got != b {
		t.Error("entry for seed b was clobbered by seed a")
	}
}

func TestStationCacheClearDropsEverything(t *testing.T) {
	c := newStationCache()
	c.put("spotify:artist:a", &types.StationView{Seed: "spotify:artist:a"})
	c.put("spotify:track:t", &types.StationView{Seed: "spotify:artist:a"})
	c.clear()
	if got := c.get("spotify:artist:a"); got != nil {
		t.Errorf("after clear, seed a = %+v, want nil", got)
	}
	if got := c.get("spotify:track:t"); got != nil {
		t.Errorf("after clear, track seed = %+v, want nil", got)
	}
}

func TestStationCachePutOverwritesSameSeed(t *testing.T) {
	c := newStationCache()
	old := &types.StationView{Seed: "spotify:artist:a"}
	fresh := &types.StationView{Seed: "spotify:artist:a"}
	c.put("spotify:artist:a", old)
	c.put("spotify:artist:a", fresh)
	if got := c.get("spotify:artist:a"); got != fresh {
		t.Fatalf("put did not overwrite: got %+v, want %+v", got, fresh)
	}
}
