package webapi

import "testing"

// aria.fm-mtcj. Credits come from an spclient view whose own path says
// "experimental", so the parser's job is as much about what it refuses to
// believe as what it reads. The body below is the real one, trimmed: captured
// from the live endpoint by cmd/credits-probe for
// spotify:track:79RJg6MqIJlBuedcMqB9F0.

const liveBody = `{
  "trackUri": "spotify:track:79RJg6MqIJlBuedcMqB9F0",
  "trackTitle": "My Body Isn't Ready",
  "roleCredits": [
    {"roleTitle": "Performers",
     "artists": [{"name": "sombr", "uri": "spotify:artist:4G9NDjRyZFDlJKMRL8hx3S", "subroles": ["main artist"]}]},
    {"roleTitle": "Producers",
     "artists": [
       {"name": "Tony Berg", "uri": "spotify:artist:63OsEreNPsG0J1Iav1Xy82", "subroles": ["producer"]},
       {"name": "sombr", "uri": "spotify:artist:4G9NDjRyZFDlJKMRL8hx3S", "subroles": ["producer"]}
     ]}
  ],
  "sourceNames": ["Warner Records"]
}`

func TestParseTrackCreditsReadsTheLiveShape(t *testing.T) {
	c, err := ParseTrackCredits([]byte(liveBody))
	if err != nil {
		t.Fatalf("ParseTrackCredits: %v", err)
	}
	if c == nil {
		t.Fatal("nil credits for a body that has them")
	}
	if c.TrackTitle != "My Body Isn't Ready" {
		t.Errorf("title = %q", c.TrackTitle)
	}
	if len(c.Roles) != 2 {
		t.Fatalf("got %d roles, want 2", len(c.Roles))
	}
	// Order is editorial — Performers before Producers is how Spotify
	// presents it, and sorting would be us overriding an authored order.
	if c.Roles[0].Title != "Performers" || c.Roles[1].Title != "Producers" {
		t.Errorf("roles reordered: %q then %q", c.Roles[0].Title, c.Roles[1].Title)
	}
	if n := len(c.Roles[1].Artists); n != 2 {
		t.Fatalf("Producers has %d artists, want 2", n)
	}
	if got := c.Roles[1].Artists[0]; got.Name != "Tony Berg" || got.URI == "" {
		t.Errorf("first producer = %+v", got)
	}
	if len(c.SourceNames) != 1 || c.SourceNames[0] != "Warner Records" {
		t.Errorf("sourceNames = %v", c.SourceNames)
	}
}

// "This track has no credits" is an ordinary answer. Reporting it as an error
// would put a failure toast in front of the user for a track that is simply
// not credited, which is most of the long tail.
func TestParseTrackCreditsNoCreditsIsNotAnError(t *testing.T) {
	for _, body := range []string{
		`{}`,
		`{"trackUri":"spotify:track:x","trackTitle":"Untitled"}`,
		`{"roleCredits":[],"sourceNames":[]}`,
	} {
		c, err := ParseTrackCredits([]byte(body))
		if err != nil {
			t.Errorf("%s: unexpected error %v", body, err)
		}
		if c != nil {
			t.Errorf("%s: got %+v, want nil", body, c)
		}
	}
}

// A heading with nobody under it renders as a title above a gap, and a
// nameless credit renders as a blank row in a list of names. Both read as
// rendering bugs, so neither reaches the UI.
func TestParseTrackCreditsDropsEmptyRolesAndNamelessArtists(t *testing.T) {
	c, err := ParseTrackCredits([]byte(`{
      "roleCredits": [
        {"roleTitle": "Writers", "artists": []},
        {"roleTitle": "Producers", "artists": [{"name": ""}, {"name": "Real Person"}]}
      ]
    }`))
	if err != nil {
		t.Fatalf("ParseTrackCredits: %v", err)
	}
	if c == nil {
		t.Fatal("nil, but Producers has a real name in it")
	}
	if len(c.Roles) != 1 || c.Roles[0].Title != "Producers" {
		t.Fatalf("roles = %+v, want only Producers", c.Roles)
	}
	if len(c.Roles[0].Artists) != 1 || c.Roles[0].Artists[0].Name != "Real Person" {
		t.Errorf("artists = %+v", c.Roles[0].Artists)
	}
}

// Writers and engineers frequently have no Spotify artist page. The UI has to
// know that, or it renders a link to nowhere.
func TestParseTrackCreditsKeepsArtistsWithNoURI(t *testing.T) {
	c, err := ParseTrackCredits([]byte(`{
      "roleCredits": [{"roleTitle": "Writers", "artists": [{"name": "A Songwriter"}]}]
    }`))
	if err != nil {
		t.Fatalf("ParseTrackCredits: %v", err)
	}
	if c == nil || len(c.Roles) != 1 || len(c.Roles[0].Artists) != 1 {
		t.Fatalf("got %+v", c)
	}
	if got := c.Roles[0].Artists[0]; got.Name != "A Songwriter" || got.URI != "" {
		t.Errorf("artist = %+v, want a name and no uri", got)
	}
}

// The endpoint is experimental. Garbage is an error the caller can report,
// not a panic and not silently-empty credits.
func TestParseTrackCreditsRejectsGarbage(t *testing.T) {
	if _, err := ParseTrackCredits([]byte(`not json`)); err == nil {
		t.Error("accepted a body that is not JSON")
	}
}

// A source line with no roles is still worth showing — the label is a credit.
func TestParseTrackCreditsKeepsASourceOnlyResponse(t *testing.T) {
	c, err := ParseTrackCredits([]byte(`{"sourceNames":["Some Label"]}`))
	if err != nil {
		t.Fatalf("ParseTrackCredits: %v", err)
	}
	if c == nil || len(c.SourceNames) != 1 {
		t.Fatalf("got %+v, want the source kept", c)
	}
}
