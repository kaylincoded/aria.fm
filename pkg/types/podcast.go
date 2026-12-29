package types

import (
	"encoding/json"
	"strings"
)

// Podcasts (aria.fm-4ppe).

// EpisodeURI and ShowURI begin the URIs of an episode and of a podcast.
const (
	EpisodeURI = "spotify:episode:"
	ShowURI    = "spotify:show:"
)

// Show is a podcast. Publisher is empty where the service leaves it out,
// which it does for client ids on the Personal tier.
type Show struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	URI           string  `json:"uri"`
	Publisher     string  `json:"publisher,omitempty"`
	Description   string  `json:"description,omitempty"`
	Images        []Image `json:"images,omitempty"`
	Explicit      bool    `json:"explicit,omitempty"`
	TotalEpisodes int     `json:"total_episodes,omitempty"`
}

// ResumePoint is how far the listener is in an episode.
type ResumePoint struct {
	FullyPlayed bool `json:"fully_played"`
	PositionMs  int  `json:"resume_position_ms"`
}

// Episode is one episode of a podcast. ResumePoint is nil where the service
// does not say, as to a sign-in from before the app asked to read it.
type Episode struct {
	ID                   string        `json:"id"`
	Name                 string        `json:"name"`
	URI                  string        `json:"uri"`
	Description          string        `json:"description,omitempty"`
	Images               []Image       `json:"images,omitempty"`
	DurationMs           int           `json:"duration_ms"`
	Explicit             bool          `json:"explicit,omitempty"`
	ReleaseDate          string        `json:"release_date,omitempty"`
	ReleaseDatePrecision string        `json:"release_date_precision,omitempty"`
	ResumePoint          *ResumePoint  `json:"resume_point,omitempty"`
	IsPlayable           *bool         `json:"is_playable,omitempty"`
	Restrictions         *Restrictions `json:"restrictions,omitempty"`
	Show                 *Show         `json:"show,omitempty"`
}

// SubscribersOnly reports an episode only the podcast's paying subscribers
// can play.
func (e *Episode) SubscribersOnly() bool {
	return e.Restrictions != nil && e.Restrictions.Reason == PaymentRequired
}

// Unplayable reports whether the service has said the episode cannot be
// played. No word is playable.
func (e *Episode) Unplayable() bool {
	return e.IsPlayable != nil && !*e.IsPlayable || e.SubscribersOnly()
}

// Played reports an episode heard to its end.
func (e *Episode) Played() bool { return e.ResumePoint != nil && e.ResumePoint.FullyPlayed }

// PositionMs is where to go on in an episode partly heard, else 0.
func (e *Episode) PositionMs() int {
	if e.ResumePoint == nil || e.ResumePoint.FullyPlayed {
		return 0
	}
	return max(e.ResumePoint.PositionMs, 0)
}

// Track is the episode as the player, the bar and the queue carry it: the
// podcast stands where a song has its album and its artist. The artist has
// no id, since there is no artist's page to open.
func (e *Episode) Track() Track {
	t := Track{ID: e.ID, Name: e.Name, URI: e.URI, DurationMs: e.DurationMs, Explicit: e.Explicit,
		IsPlayable: e.IsPlayable, Restrictions: e.Restrictions}
	t.Album.Images = e.Images
	if s := e.Show; s != nil {
		t.Album.ID, t.Album.Name, t.Album.URI = s.ID, s.Name, s.URI
		if len(t.Album.Images) == 0 {
			t.Album.Images = s.Images
		}
		t.Artists = []Artist{{Name: s.Name, URI: s.URI}}
	}
	t.Album.ReleaseDate, t.Album.ReleaseDatePrecision = e.ReleaseDate, e.ReleaseDatePrecision
	return t
}

// EpisodeOf is Track the other way round: the episode the player carries as
// t, with what t holds of it.
func EpisodeOf(t *Track) Episode {
	e := Episode{ID: t.ID, Name: t.Name, URI: t.URI, DurationMs: t.DurationMs, Explicit: t.Explicit, Images: t.Album.Images,
		IsPlayable: t.IsPlayable, Restrictions: t.Restrictions,
		ReleaseDate: t.Album.ReleaseDate, ReleaseDatePrecision: t.Album.ReleaseDatePrecision}
	if t.Album.ID != "" {
		e.Show = &Show{ID: t.Album.ID, Name: t.Album.Name, URI: t.Album.URI, Images: t.Album.Images}
	}
	return e
}

// IsEpisode reports a podcast episode among tracks.
func (t *Track) IsEpisode() bool { return strings.HasPrefix(t.URI, EpisodeURI) }

// UnmarshalJSON reads a track, and an episode where the service lists one
// among tracks: in the player's state, the queue and playlists.
func (t *Track) UnmarshalJSON(b []byte) error {
	type plain Track
	v := struct {
		*plain
		Show        *Show   `json:"show"`
		Images      []Image `json:"images"`
		ReleaseDate string  `json:"release_date"`
	}{plain: (*plain)(t)}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if v.Show == nil || !t.IsEpisode() {
		return nil
	}
	var e Episode
	if err := json.Unmarshal(b, &e); err != nil {
		return err
	}
	*t = e.Track()
	return nil
}

// PaymentRequired is the Restrictions reason of an episode that has to be
// paid for.
const PaymentRequired = "payment_required"

// EpisodesPage is one page of a podcast's episodes, newest first, and the
// "episodes" sub-page in /v1/search.
type EpisodesPage struct {
	Items  []Episode `json:"items"`
	Limit  int       `json:"limit"`
	Offset int       `json:"offset"`
	Total  int       `json:"total"`
	Next   string    `json:"next,omitempty"`
}

// ShowsPage is the "shows" sub-page in /v1/search.
type ShowsPage struct {
	Items  []Show `json:"items"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
	Total  int    `json:"total"`
	Next   string `json:"next,omitempty"`
}
