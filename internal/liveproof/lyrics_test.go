package liveproof

import (
	"strings"
	"testing"
)

func lyricsGood() *Log {
	pb := func(t int64, name, uri string) Frame {
		f := playing(t, name, 0, true)
		f.D.Item.URI = uri
		return f
	}
	return &Log{
		Frames: []Frame{pb(1_000, "Something Else", "track:x"), pb(5_000, "Bohemian Rhapsody - Remastered 2011", "track:bo")},
		Cmds: []CmdAt{{T: 20_000, Cmd: Cmd{Name: "lyrics", URI: "track:bo", Ms: 300,
			Lyrics: &LyricsResult{Lines: 54, First: "Is this the real life?", SyncType: "LINE_SYNCED"}}}},
		Samples: []Sample{
			{T: 19_900, UI: UI{Title: "Bohemian Rhapsody - Remastered 2011", Lyrics: &LyricsView{State: "loading"}}},
			{T: 20_500, UI: UI{Title: "Bohemian Rhapsody - Remastered 2011", Lyrics: &LyricsView{State: "lines", Lines: 54, First: "Is this the real life?"}}},
		},
	}
}

func TestLyricsBothHalvesPass(t *testing.T) {
	v := DecideLyrics(lyricsGood(), "bohemian rhapsody", "is this the real life")
	if !v.Pass || v.Backend != Pass || v.View != Pass || v.URI != "track:bo" {
		t.Errorf("%+v", v)
	}
}

func TestLyricsKeepsTheThreeOutcomesApart(t *testing.T) {
	cases := []struct {
		name          string
		mutate        func(*Log)
		backend, view string
		note          string
	}{
		{"null is the service's 404, not a token failure", func(l *Log) {
			l.Cmds[0].Lyrics = &LyricsResult{Null: true}
			l.Samples[1].Lyrics = &LyricsView{State: "unavailable"}
		}, Fail, Fail, "pick another"},
		{"an error is the token path", func(l *Log) {
			l.Cmds[0].Lyrics, l.Cmds[0].Err = nil, "ffi: internal error"
			l.Samples[1].Lyrics = &LyricsView{State: "error", Error: "ffi: internal error"}
		}, Fail, Fail, "the backend errored"},
		{"lines the view dropped", func(l *Log) { l.Samples[1].Lyrics = &LyricsView{State: "unavailable"} },
			Pass, Fail, "No lyrics available' for a track the backend returned lines for"},
		{"the wrong words", func(l *Log) { l.Samples[1].Lyrics.First = "Mama, just killed a man" },
			Pass, Fail, "did not match the outside source"},
		{"a view stuck loading", func(l *Log) { l.Samples = l.Samples[:1] }, Pass, Fail, "never drew anything but loading"},
		{"lyrics asked for another track", func(l *Log) { l.Cmds[0].URI = "track:x" }, Fail, Fail, "never asked for this track's lyrics"},
		{"the track never played", func(l *Log) { l.Frames = l.Frames[:1] }, Fail, Fail, "never played"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lg := lyricsGood()
			tc.mutate(lg)
			v := DecideLyrics(lg, "bohemian rhapsody", "is this the real life")
			if v.Pass || v.Backend != tc.backend || v.View != tc.view || !strings.Contains(v.Note, tc.note) {
				t.Errorf("ota=%s b1h=%s note=%q", v.Backend, v.View, v.Note)
			}
		})
	}
}
