package main

import (
	"fmt"

	"aria.fm/pkg/types"
)

// The canned catalog behind the Artist and Station pages (aria.fm-epux.3):
// one artist with a hero photo, ten top tracks, a discography across all
// three release groups, twelve related artists, and a station snapshot.

// fixtureRelatedOrder is "Fans also like": twelve, so two complete rows
// leave something behind at every width.
var fixtureRelatedOrder = []types.Artist{
	fixtureRelatedArtist("ar-holding-absence", "Holding Absence", 0),
	fixtureRelatedArtist("ar-bad-omens", "Bad Omens", 1),
	fixtureRelatedArtist("ar-erra", "ERRA", 2),
	fixtureRelatedArtist("ar-currents", "Currents", 0),
	fixtureRelatedArtist("ar-invent-animate", "Invent Animate", 1),
	fixtureRelatedArtist("ar-make-them-suffer", "Make Them Suffer", 2),
	fixtureRelatedArtist("ar-silent-planet", "Silent Planet", 0),
	fixtureRelatedArtist("ar-wage-war", "Wage War", 1),
	fixtureRelatedArtist("ar-the-plot-in-you", "The Plot In You", 2),
	fixtureRelatedArtist("ar-northlane", "Northlane", 0),
	fixtureRelatedArtist("ar-spiritbox", "Spiritbox", 1),
	fixtureRelatedArtist("ar-polaris", "Polaris", 2),
}

func fixtureRelatedArtist(id, name string, cover int) types.Artist {
	return types.Artist{
		ID: id, URI: "spotify:artist:" + id, Name: name,
		Images: []types.Image{{URL: fmt.Sprintf("fixture:cover:%d", cover)}},
	}
}
