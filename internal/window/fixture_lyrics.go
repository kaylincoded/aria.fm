package window

import (
	"errors"
	"fmt"
	"strings"

	"aria.fm/pkg/types"
)

// The Lyrics page's and the queue's fixture data (aria.fm-epux.6): synced
// lyrics for the playing track, an unsynced blob, a track Spotify has none
// for, and one whose fetch fails, so every state of LyricsPage is
// reachable without an account.

func (f *fixture) GetLyrics(uri string) (*types.Lyrics, error) {
	f.record("lyrics")
	if f.lyricsFails.Add(-1) >= 0 {
		return nil, errors.New("429: resource has been exhausted")
	}
	f.lyricsFails.Store(0)
	switch uri {
	case fixtureSongs[3].URI: // Pale Moonlight, the track the fixture plays
		return &types.Lyrics{Provider: "musixmatch", SyncType: "LINE_SYNCED", Lines: fixtureSyncedLines}, nil
	case fixtureSongs[0].URI: // Sleeptalk
		return &types.Lyrics{Provider: "musixmatch", SyncType: "UNSYNCED", Lines: fixtureUnsyncedLines}, nil
	case fixtureSongs[4].URI: // Neon Grave
		return nil, nil
	case fixtureSongs[5].URI: // Dreamstate
		return nil, errors.New("spotify 502: lyrics are unavailable right now")
	}
	return nil, nil
}

func (f *fixture) PlayQueueAt(string) error { f.record("play-queue-at"); return nil }

// EditQueue takes any edit; the fixture's own queue cannot be edited.
func (f *fixture) EditQueue(entries []string) error {
	f.record("edit-queue:" + strings.Join(entries, ","))
	return nil
}

func (f *fixture) GetQueue() (*types.Queue, error) {
	f.record("get-queue")
	return &types.Queue{
		CurrentlyPlaying: &fixtureSongs[3],
		Queue:            []types.Track{fixtureSongs[4], fixtureQueued, fixtureSongs[7], fixtureSongs[2]},
		Queued:           2,
		QueuedAt:         []int{0, 1},
		// The album that is playing has one more track; the last is
		// another album's, which autoplay lined up behind it.
		Context: &types.QueueContext{Type: "album", URI: fixtureSongs[3].Album.URI, Name: fixtureSongs[3].Album.Name},
	}, nil
}

// QueueTracks takes what one add takes of a list: its first hundred.
func (f *fixture) QueueTracks(tracks []types.Track) (int, error) {
	n := min(len(tracks), 100)
	f.record("queue-tracks:" + itoa(n))
	if f.queueErr != nil {
		return 0, f.queueErr
	}
	return n, nil
}

// fixtureQueued is in the queue and not in Liked Songs: what the queue holds
// is the session's, not the library's.
var fixtureQueued = fixtureTrack("Hollow Static", "Dark Sun", 212_000, 2)

// fixtureSyncedLines are LINE_SYNCED lines around the fixture's 2:30 mark, so
// the page opens mid-song with a line lit and lines above and below it in the
// brightness band. A blank line stands between the verses, as Spotify's blobs
// have.
var fixtureSyncedLines = synced(
	line{0, "Pale moonlight on the water"},
	line{7_000, "I counted every hour you were gone"},
	line{14_500, "And the hallway kept your shadow"},
	line{21_000, "Long after the morning came along"},
	line{28_000, ""},
	line{29_000, "So let it burn down slow"},
	line{36_500, "Let the quiet take the room"},
	line{44_000, "I'll be here when the record ends"},
	line{51_500, "Counting all the ways I lost you"},
	line{59_000, ""},
	line{60_000, "Pale moonlight, don't leave me here"},
	line{67_500, "With the lamp still burning in the hall"},
	line{75_000, "I was never good at letting go"},
	line{82_500, "I was never good at it at all"},
	line{90_000, ""},
	line{91_000, "And the tape runs out at midnight"},
	line{98_500, "And the needle finds the empty groove"},
	line{106_000, "There's a version of this evening"},
	line{113_500, "Where I said the thing I meant to you"},
	line{121_000, ""},
	line{122_000, "So let it burn down slow"},
	line{129_500, "Let the quiet take the room"},
	line{137_000, "I'll be here when the record ends"},
	line{144_500, "Counting all the ways I lost you"},
	line{152_000, ""},
	line{153_000, "Pale moonlight"},
	line{160_500, "Pale moonlight"},
	line{168_000, "I was never good at letting go"},
	line{176_000, "I was never good at it at all"},
	line{190_000, ""},
	line{191_000, "Pale moonlight on the water"},
	line{199_000, "And the empty hallway keeps your shadow still"},
)

// fixtureUnsyncedLines are an UNSYNCED blob: every start time 0, so the page
// takes the plain centered path.
var fixtureUnsyncedLines = []types.LyricsLine{
	{StartTimeMs: "0", EndTimeMs: "0", Words: "You talk in your sleep again"},
	{StartTimeMs: "0", EndTimeMs: "0", Words: "Half a name and a room number"},
	{StartTimeMs: "0", EndTimeMs: "0", Words: ""},
	{StartTimeMs: "0", EndTimeMs: "0", Words: "I don't ask who you're calling"},
	{StartTimeMs: "0", EndTimeMs: "0", Words: "I just turn the light back off"},
}

type line struct {
	ms    int
	words string
}

func synced(ls ...line) []types.LyricsLine {
	out := make([]types.LyricsLine, len(ls))
	for i, l := range ls {
		end := 0
		if i+1 < len(ls) {
			end = ls[i+1].ms
		}
		out[i] = types.LyricsLine{
			StartTimeMs: fmt.Sprint(l.ms),
			EndTimeMs:   fmt.Sprint(end),
			Words:       l.words,
		}
	}
	return out
}
