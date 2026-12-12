package main

import (
	"time"

	"aria.fm/internal/history"
	"aria.fm/pkg/types"
)

// The fixture's listening history (aria.fm-wl67.4): fourteen months of
// plays in a real play log held in memory, so the Stats page asks the
// queries the live app asks and every period has its own answer.

// fixtureGenres are the genres the history's artists are filed under
// (aria.fm-wl67.12), by name.
var fixtureGenres = map[string][]string{
	"Dayseeker":        {"post-hardcore", "metalcore", "alternative metal", "emo"},
	"Holding Absence":  {"post-hardcore", "emo", "melodic hardcore", "post-rock"},
	"Bad Omens":        {"metalcore", "alternative metal", "nu metal"},
	"ERRA":             {"progressive metalcore", "metalcore", "djent"},
	"Currents":         {"metalcore", "melodic hardcore"},
	"Invent Animate":   {"progressive metalcore", "djent", "ambient"},
	"Make Them Suffer": {"metalcore", "symphonic deathcore"},
	"Silent Planet":    {"metalcore", "progressive metalcore", "shoegaze"},
}

// fixtureListened is what the history plays, most played first. Each
// artist beyond the fixture's own has an album of theirs.
var fixtureListened = func() []types.Track {
	by := func(artist int, t types.Track) types.Track {
		a := fixtureRelatedOrder[artist]
		t.Artists = []types.Artist{{ID: a.ID, URI: a.URI, Name: a.Name}}
		return t
	}
	return []types.Track{
		fixtureTrack("Pale Moonlight", "Creature In The Black Night", 220_000, 1),
		fixtureTrack("Sleeptalk", "Sleeptalk (Deluxe)", 223_000, 0),
		by(0, fixtureTrack("Afterlife", "The Greatest Mistake of My Life", 247_000, 3)),
		fixtureTrack("Without Me", "Dark Sun", 224_000, 2),
		by(1, fixtureTrack("Just Pretend", "The Death of Peace of Mind", 205_000, 4)),
		by(2, fixtureTrack("Snowblood", "ERRA", 236_000, 5)),
		fixtureTrack("Neon Grave", "Dark Sun", 240_000, 2),
		by(3, fixtureTrack("Remember Me", "The Death We Seek", 231_000, 6)),
		by(0, fixtureTrack("Coffin", "The Greatest Mistake of My Life", 262_000, 3)),
		by(4, fixtureTrack("Shade Astray", "Heavener", 244_000, 7)),
		fixtureTrack("Burial Plot", "Sleeptalk (Deluxe)", 205_000, 0),
		by(5, fixtureTrack("Doomswitch", "Make Them Suffer", 215_000, 8)),
		by(1, fixtureTrack("Like a Villain", "The Death of Peace of Mind", 209_000, 4)),
		fixtureTrack("Midnight Lucidity", "Creature In The Black Night", 231_000, 1),
		by(2, fixtureTrack("Gungrave", "ERRA", 251_000, 5)),
		by(6, fixtureTrack("Trilogy", "Iridescent", 228_000, 9)),
	}
}()

// fixturePlays are the history's plays, up to end: more in the evening
// than the morning and on a Saturday than a Monday, a day off now and
// then, and one play in eight skipped before it counts. The same end gives
// the same plays.
func fixturePlays(end time.Time) []history.Play {
	if end.IsZero() {
		end = time.Now()
	}
	loc := end.Location()
	// A small generator of its own, so the plays do not move with the
	// standard library's.
	seed := uint32(20261211)
	next := func(n int) int {
		seed = seed*1664525 + 1013904223
		return int(seed>>8) % n
	}
	hours := []int{7, 8, 9, 9, 12, 13, 16, 17, 18, 18, 19, 19, 20, 20, 20, 21, 21, 21, 21, 22, 22, 23}
	byWeekday := [7]int{9, 5, 6, 6, 7, 8, 12} // Sunday first
	// The catalog's head is drawn more often than its tail.
	pick := func() *types.Track {
		i := min(next(len(fixtureListened)), next(len(fixtureListened)))
		return &fixtureListened[i]
	}
	var plays []history.Play
	for back := range 425 {
		day := end.AddDate(0, 0, -back)
		if next(9) == 0 {
			continue
		}
		n := byWeekday[day.Weekday()] + next(5) - 2
		for range n {
			at := time.Date(day.Year(), day.Month(), day.Day(), hours[next(len(hours))], next(60), next(60), 0, loc)
			if at.After(end) {
				continue
			}
			t := pick()
			p := history.Play{
				Source: history.SourceApp, Provider: "fixture",
				PlayedAtMs: at.UnixMilli(), MsPlayed: int64(t.DurationMs),
				TrackRef: t.URI, TrackName: t.Name,
				AlbumRef: t.Album.URI, AlbumName: t.Album.Name, DurationMs: int64(t.DurationMs),
				ContextKind: "album", ContextRef: t.Album.URI,
				ReasonStart: history.ReasonTrackDone, ReasonEnd: history.ReasonTrackDone,
				Skipped: history.Known(false),
			}
			// One play in three came from a playlist, one in eight was
			// skipped early, and one in eleven was stopped partway.
			if next(3) == 0 {
				p.ContextKind, p.ContextRef = "playlist", fixturePlaylists[0].URI
			}
			switch {
			case next(8) == 0:
				p.MsPlayed, p.ReasonEnd, p.Skipped = 12_000, history.ReasonFwdBtn, history.Known(true)
			case next(11) == 0:
				p.MsPlayed, p.ReasonEnd, p.Skipped = int64(t.DurationMs)*2/3, history.ReasonEndPlay, history.Known(true)
			}
			for _, a := range t.Artists {
				p.Artists = append(p.Artists, history.Artist{Ref: a.URI, Name: a.Name})
			}
			plays = append(plays, p)
		}
	}
	return plays
}
