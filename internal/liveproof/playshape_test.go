package liveproof

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func shape(t int64, name string, req bool, e Expect, extra ...func(*ShapeLine)) ShapeLine {
	l := ShapeLine{T: t, K: ShapeKindShape, Shape: name, Call: "Play", Required: req, Expect: &e}
	for _, f := range extra {
		f(&l)
	}
	return l
}

func playerAt(t int64, track string) ShapeLine {
	return ShapeLine{T: t, K: ShapeKindPlayer, Event: "player:playing", Track: track}
}

func TestAPlayShapePassesOnlyOnTheTrackItAskedFor(t *testing.T) {
	cases := []struct {
		name  string
		lines []ShapeLine
		pass  bool
		note  string
	}{
		{"the expected track plays", []ShapeLine{
			shape(1000, "album+offset", true, Expect{Track: "t:3"}),
			playerAt(2400, "t:3"),
		}, true, "played t:3 1.4s after"},
		{"a 204 and silence is a failure (aria.fm-4n0l)", []ShapeLine{
			shape(1000, "list", true, Expect{Track: "t:1"}),
		}, false, "started nothing within 15s"},
		{"a 403 and silence says the status", []ShapeLine{
			shape(1000, "list", true, Expect{Track: "t:1"}, func(l *ShapeLine) { l.Err, l.Status = "Restriction violated", 403 }),
			{T: 1500, K: ShapeKindEvent, Event: "connect:error", Text: "context not found"},
		}, false, "HTTP 403 and nothing played"},
		{"the wrong track is named", []ShapeLine{
			shape(1000, "playlist+offset", true, Expect{Track: "t:5"}),
			playerAt(2000, "t:1"),
		}, false, "started t:1, not t:5"},
		{"the right track too late is a failure", []ShapeLine{
			shape(1000, "album+offset", true, Expect{Track: "t:3"}, func(l *ShapeLine) { l.WithinMs = 5000 }),
			playerAt(7000, "t:3"),
		}, false, "started nothing within 5s"},
		{"the next shape's playing does not vouch for this one", []ShapeLine{
			shape(1000, "lone", true, Expect{Track: "t:9"}),
			shape(3000, "list", true, Expect{Track: "t:9"}),
			playerAt(3500, "t:9"),
		}, false, "lone: the call returned and the player started nothing"},
		{"an artist context passes on a track that credits the artist", []ShapeLine{
			shape(1000, "artist", true, Expect{Artist: "a:1"}),
			{T: 1800, K: ShapeKindState, Track: "t:7", Playing: true, Artists: []string{"a:2", "a:1"}},
			playerAt(1900, "t:7"),
		}, true, "played t:7"},
		{"and fails on one that does not", []ShapeLine{
			shape(1000, "artist", true, Expect{Artist: "a:1"}),
			{T: 1800, K: ShapeKindState, Track: "t:7", Playing: true, Artists: []string{"a:2"}},
			playerAt(1900, "t:7"),
		}, false, "does not credit a:1"},
		{"radio needs its event and a track", []ShapeLine{
			shape(1000, "radio", true, Expect{Event: "radio:started"}),
			{T: 1200, K: ShapeKindEvent, Event: "radio:started"},
			playerAt(2000, "t:4"),
		}, true, "played t:4"},
		{"a track without the event is not radio", []ShapeLine{
			shape(1000, "radio", true, Expect{Event: "radio:started"}),
			playerAt(2000, "t:4"),
		}, false, "never said radio:started"},
		{"autoplay must move on from the track that ran out", []ShapeLine{
			shape(1000, "autoplay", true, Expect{Event: "autoplay:started", Not: "t:1"}),
			{T: 1500, K: ShapeKindEvent, Event: "autoplay:started"},
			playerAt(1600, "t:1"),
		}, false, "only played t:1 again"},
		{"a required shape that could not be sent fails", []ShapeLine{
			{T: 1000, K: ShapeKindSkip, Shape: "playlist+offset", Required: true, Why: "the account has no playlist"},
		}, false, "not sent: the account has no playlist"},
		{"a shape that is only a question decides nothing", []ShapeLine{
			shape(1000, "artist+offset", false, Expect{Track: "t:2"}),
			playerAt(2000, "t:1"),
		}, true, ""},
		{"no shape at all is not a pass", nil, false, "no shape at all"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := DecidePlayShapes(tc.lines)
			if v.Pass != tc.pass {
				t.Fatalf("pass = %v, want %v; why %q", v.Pass, tc.pass, v.Why)
			}
			all := strings.Join(append(append([]string{}, v.Why...), v.Answers...), " | ")
			for _, r := range v.Shapes {
				all += " | " + r.Note
			}
			if tc.note != "" && !strings.Contains(all, tc.note) {
				t.Errorf("no %q in %q", tc.note, all)
			}
		})
	}
}

func TestAQuestionShapeIsAnsweredEitherWay(t *testing.T) {
	v := DecidePlayShapes([]ShapeLine{
		shape(1000, "artist+offset", false, Expect{Track: "t:2"}),
		playerAt(2000, "t:1"),
	})
	if len(v.Answers) != 1 || !strings.Contains(v.Answers[0], "artist+offset: the player started t:1, not t:2") {
		t.Errorf("answers %q", v.Answers)
	}
}

func TestShapeLinesReadBackInTimeOrderAndRedacted(t *testing.T) {
	var buf bytes.Buffer
	clock := time.UnixMilli(5_000)
	s := NewShapeSink(&buf, func() time.Time { return clock })
	tok := "BQD" + strings.Repeat("xY7_kP2q", 12)
	s.Write(ShapeLine{K: ShapeKindShape, Shape: "lone", Expect: &Expect{Track: "t:1"}, Err: "401 Authorization: Bearer " + tok})
	s.Write(ShapeLine{T: 4_000, K: ShapeKindPlayer, Event: "player:playing", Track: "t:0"})
	if strings.Contains(buf.String(), tok) {
		t.Fatalf("the token reached the shapes log: %s", buf.String())
	}
	buf.WriteString("{not json\n")
	lines, bad, err := ReadShapes(&buf)
	if err != nil || bad != 1 || len(lines) != 2 {
		t.Fatalf("lines %v bad %d err %v", lines, bad, err)
	}
	if lines[0].T != 4_000 || lines[1].T != 5_000 || lines[1].Expect.Track != "t:1" {
		t.Errorf("order %+v", lines)
	}
}

func TestAPlayInTheCallsOwnMillisecondBelongsToTheCall(t *testing.T) {
	// The driver writes the shape after its call returns, so the player's
	// line for a resume that played at once comes first in the file.
	in := `{"t":9000,"k":"player","event":"player:playing","track":"t:1"}
{"t":9000,"k":"shape","shape":"resume","call":"Resume","required":true,"expect":{"track":"t:1"}}
`
	lines, _, err := ReadShapes(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if v := DecidePlayShapes(lines); !v.Pass {
		t.Errorf("a resume that played in its own millisecond failed: %q", v.Why)
	}
}
