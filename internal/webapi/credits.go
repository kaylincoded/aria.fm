package webapi

import (
	"encoding/json"
	"fmt"

	"aria.fm/pkg/types"
)

// Track credits (aria.fm-mtcj). Parsed here beside ParseLyrics because it
// arrives the same way: an internal spclient view fetched through
// librespot's authenticated GET, not the public Web API, which has no
// credits endpoint at all.
//
// The wire shape, from the live endpoint:
//
//	{
//	  "trackUri": "spotify:track:…",
//	  "trackTitle": "…",
//	  "roleCredits": [
//	    {"roleTitle": "Producers",
//	     "artists": [{"name":"…","uri":"spotify:artist:…","subroles":["producer"]}]}
//	  ],
//	  "sourceNames": ["Warner Records"]
//	}
//
// Every field is optional. The path carries "experimental", so this is
// decoded defensively and a response missing everything yields empty
// credits rather than an error — "no credits for this track" is a normal
// answer and the UI says so.
type wireCredits struct {
	TrackURI    string `json:"trackUri"`
	TrackTitle  string `json:"trackTitle"`
	RoleCredits []struct {
		RoleTitle string `json:"roleTitle"`
		Artists   []struct {
			Name     string   `json:"name"`
			URI      string   `json:"uri"`
			Subroles []string `json:"subroles"`
		} `json:"artists"`
	} `json:"roleCredits"`
	SourceNames []string `json:"sourceNames"`
}

// ParseTrackCredits decodes the spclient credits view.
//
// Returns (nil, nil) when the response carries no credits of any kind:
// plenty of tracks genuinely have none, and that is not a failure to
// report up the stack as one.
func ParseTrackCredits(raw []byte) (*types.TrackCredits, error) {
	var w wireCredits
	if err := json.Unmarshal(raw, &w); err != nil {
		return nil, fmt.Errorf("webapi: parse track credits: %w", err)
	}

	out := &types.TrackCredits{
		TrackTitle:  w.TrackTitle,
		TrackURI:    w.TrackURI,
		SourceNames: w.SourceNames,
	}
	for _, rc := range w.RoleCredits {
		role := types.CreditRole{Title: rc.RoleTitle}
		for _, a := range rc.Artists {
			// A credit with no name is not a credit. Spotify has never
			// sent one, but the alternative is a blank row in a list of
			// names, which reads as a rendering bug.
			if a.Name == "" {
				continue
			}
			role.Artists = append(role.Artists, types.CreditArtist{
				Name:     a.Name,
				URI:      a.URI,
				Subroles: a.Subroles,
			})
		}
		// A heading with nobody under it renders as a title and a gap.
		if len(role.Artists) > 0 {
			out.Roles = append(out.Roles, role)
		}
	}

	if len(out.Roles) == 0 && len(out.SourceNames) == 0 {
		return nil, nil
	}
	return out, nil
}
