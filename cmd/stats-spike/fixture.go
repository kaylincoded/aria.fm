package main

import (
	"fmt"

	"aria.fm/pkg/types"
)

func fixtureTrack(name, album string, ms, cover int) types.Track {
	id := fmt.Sprintf("fx-%d-%s", cover, name)
	return types.Track{
		ID:         id,
		URI:        "spotify:track:" + id,
		Name:       name,
		DurationMs: ms,
		Artists:    []types.Artist{{ID: "ar-dayseeker", URI: "spotify:artist:ar-dayseeker", Name: "Dayseeker"}},
		Album: types.Album{
			ID: fmt.Sprintf("al-%d", cover), URI: fmt.Sprintf("spotify:album:al-%d", cover), Name: album,
			Images: []types.Image{{URL: fmt.Sprintf("fixture:cover:%d", cover)}},
		},
	}
}
