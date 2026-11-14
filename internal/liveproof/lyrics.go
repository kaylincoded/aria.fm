package liveproof

import (
	"fmt"
	"strings"
)

// The lyrics rig (aria.fm-ota, aria.fm-b1h), two questions in one run:
//
//	ota — does the backend return lyrics for a REAL track? Read off the
//	      window's own GetLyrics call, whose cmd line carries the outcome.
//	b1h — does the lyrics view render them? Read off the ui lines.
//
// Three outcomes look alike from the window ("no lyrics") and must stay
// apart: lines; null, which is the service's 404 — the track has none,
// pick another; and an error, which means the token path is broken. The
// view's opening line is checked against an outside source the run names
// (run.json expect_opening). Ported from lyrics-live-probe.mjs.

// LyricsVerdict is both halves decided.
type LyricsVerdict struct {
	Pass    bool   `json:"pass"`
	Track   string `json:"track"`
	URI     string `json:"uri"`
	Backend string `json:"ota"`
	View    string `json:"b1h"`
	Note    string `json:"note"`
	// Opening is the first line the view was given.
	Opening string        `json:"opening"`
	Result  *LyricsResult `json:"result,omitempty"`
	Err     string        `json:"error,omitempty"`
	State   string        `json:"view_state"`
}

func has(s, sub string) bool {
	return sub != "" && strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}

// DecideLyrics finds the expected track playing, the window's GetLyrics
// call for it, and what the view drew after.
func DecideLyrics(lg *Log, expectTitle, expectOpening string) LyricsVerdict {
	v := LyricsVerdict{Backend: Fail, View: Fail}
	var playAt int64
	for _, f := range lg.Frames {
		if f.Event == "playback:state" && f.D.IsPlaying != nil && *f.D.IsPlaying && f.D.Item != nil && has(f.D.Item.Name, expectTitle) {
			v.Track, v.URI, playAt = f.D.Item.Name, f.D.Item.URI, f.T
			break
		}
	}
	if v.URI == "" {
		v.Note = fmt.Sprintf("the track %q never played — the view half can't be asked without it", expectTitle)
		return v
	}
	var call *CmdAt
	for i, c := range lg.Cmds {
		if c.Name == "lyrics" && c.URI == v.URI {
			call = &lg.Cmds[i]
		}
	}
	if call == nil {
		v.Note = "the window never asked for this track's lyrics — the lyrics view was not opened while it played"
		return v
	}
	v.Result, v.Err = call.Lyrics, call.Err
	switch {
	case call.Err != "":
		v.Note = "the backend errored: " + call.Err
	case call.Lyrics == nil || call.Lyrics.Null:
		v.Note = "the backend returned null: the service has no lyrics for this track (pick another; this is not a token failure)"
	case call.Lyrics.Lines == 0:
		v.Note = "the backend returned a lyrics blob with no lines"
	default:
		v.Backend = Pass
	}
	// The view: the last state it drew for this track, after the answer.
	var last *LyricsView
	for _, s := range lg.Samples {
		if s.T >= call.T && s.T >= playAt && s.Lyrics != nil && s.Lyrics.State != "loading" && s.Title == v.Track {
			l := *s.Lyrics
			last = &l
		}
	}
	if last == nil {
		if v.Note == "" {
			v.Note = "the view never drew anything but loading for this track"
		}
		return v
	}
	v.State, v.Opening = last.State, last.First
	switch {
	case last.State == "lines" && has(last.First, expectOpening):
		v.View = Pass
	case last.State == "lines":
		v.Note = joinNote(v.Note, fmt.Sprintf("the view rendered %d line(s) but the opening did not match the outside source: rendered %q, expected %q", last.Lines, last.First, expectOpening))
	case last.State == "unavailable" && v.Backend == Pass:
		v.Note = joinNote(v.Note, "the view showed 'No lyrics available' for a track the backend returned lines for")
	case last.State == "error":
		v.Note = joinNote(v.Note, "the view showed its error state: "+last.Error)
	default:
		v.Note = joinNote(v.Note, "the view drew "+last.State)
	}
	v.Pass = v.Backend == Pass && v.View == Pass
	if v.Pass {
		v.Note = "the backend returned lyrics and the view rendered them"
	}
	return v
}

func joinNote(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}
