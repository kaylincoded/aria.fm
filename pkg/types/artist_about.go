package types

// ArtistAbout is what the music service says about an artist beyond the
// catalog: the biography, how many follow, where they are listened to
// most, and the artist's pages elsewhere (aria.fm-9ry6).
type ArtistAbout struct {
	Followers int64 `json:"followers,omitempty"`
	// Bio is the biography's paragraphs, empty where the artist has none.
	Bio []BioParagraph `json:"bio,omitempty"`
	// BioBy is who wrote the biography, as it is signed, and BioOwn is set
	// instead where the artist supplied it.
	BioBy  string `json:"bioBy,omitempty"`
	BioOwn bool   `json:"bioOwn,omitempty"`
	// Cities are where the most listeners are, the most first.
	Cities []ArtistCity `json:"cities,omitempty"`
	Links  []ArtistLink `json:"links,omitempty"`
}

// Empty is whether there is nothing to say: no biography, city or link.
// The followers are a figure of the header's, and not counted.
func (a *ArtistAbout) Empty() bool {
	return a == nil || len(a.Bio) == 0 && len(a.Cities) == 0 && len(a.Links) == 0
}

// BioParagraph is one paragraph, in runs: plain words, and the names of
// artists that have a page.
type BioParagraph []BioRun

// BioRun is words of a paragraph. ArtistID is set where they name an
// artist. The text is plain, never markup.
type BioRun struct {
	Text     string `json:"text"`
	ArtistID string `json:"artistId,omitempty"`
}

// ArtistCity is a city and how many listen there in a month. Country is
// its two-letter code.
type ArtistCity struct {
	Name      string `json:"name"`
	Country   string `json:"country,omitempty"`
	Listeners int64  `json:"listeners"`
}

// ArtistLink is a page of the artist's elsewhere, always https.
type ArtistLink struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}
