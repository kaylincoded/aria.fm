package liveproof

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// Ported from outage-timeline.test.mjs. A run that never showed a banner
// and one that showed it instantly must not produce the same numbers, and
// a run that ended mid-banner must not read as one whose banner went away
// (aria.fm-a8t).

func ss(t int64, state string, attempt int, next int64) Frame {
	return Frame{T: t, Event: "session:state", D: FrameData{State: state, Attempt: attempt, MaxAttempts: 4, NextRetryInMs: next}}
}

func rs(t int64, state string, lastOK int64, failures int) Frame {
	return Frame{T: t, Event: "reach:state", D: FrameData{State: state, LastOKUnixMs: lastOK, Failures: failures}}
}

func smp(t int64, banner, text, clock string) Sample {
	return Sample{T: t, UI: UI{Frame: t, Banner: banner, BannerText: text, Time: clock}}
}

// A real recording: a 300s blackout with audio playing, where the session
// reported itself down only after the network was back. No sample carried
// a banner.
const cut1 = 1789792071057

var realRun1 = OutageRun{
	CutAt: Some(cut1), Secs: 300,
	Frames:  []Frame{ss(1789792428768, "reconnecting", 1, 2000), ss(1789792430769, "connecting", 0, 0), ss(1789792432713, "connected", 0, 0)},
	Samples: []Sample{smp(1789792057479, "", "", ""), smp(1789792428000, "", "", ""), smp(1789792462479, "", "", "")},
}

// The shape aria.fm-a8t needs in order to pass: a drop inside the outage,
// a banner on screen while the network is still down, and a sample that
// saw it go away afterwards.
var passingShape = OutageRun{
	CutAt: Some(0), Secs: 900, RestoredAt: Some(200_000),
	Frames:  []Frame{ss(100_000, "reconnecting", 1, 2000), ss(210_000, "connected", 0, 0)},
	Samples: []Sample{smp(99_000, "", "", ""), smp(107_000, "reconnecting", "", ""), smp(205_000, "reconnecting", "", ""), smp(212_000, "", "", "")},
}

// A real fifteen-minute blackout with audio playing, recorded before
// reach:state existed: not one session:state frame in the whole window.
var run3Before = OutageRun{
	CutAt: Some(0), Secs: 900,
	Frames:  []Frame{{T: 2_000, Event: "queue:state"}},
	Samples: []Sample{smp(1_000, "", "", ""), smp(450_000, "", "", ""), smp(899_000, "", "", "")},
}

// The same cut with reachability: the backend reports unreachable while the
// session is still connected, and the strip goes up.
var run3With = OutageRun{
	CutAt: Some(0), Secs: 900,
	Frames: []Frame{
		{T: 2_000, Event: "queue:state"},
		{T: 11_400, Event: "reach:state", D: FrameData{State: "lost", LastOKUnixMs: -1_400, LastError: "context deadline exceeded"}},
		rs(902_500, "ok", 902_400, 0),
	},
	Samples: []Sample{
		smp(1_000, "", "", "0:04 / 8:01"),
		smp(11_500, "unreachable", "Can't reach the service — retrying. Last response 12s ago.", "--:-- / 8:01"),
		smp(450_000, "unreachable", "Can't reach the service — retrying. Last response 7m 30s ago.", "--:-- / 8:01"),
		smp(903_000, "", "", "0:06 / 8:01"),
	},
}

func TestReduceOutage(t *testing.T) {
	type want struct {
		field string
		got   func(Timeline) Opt
		want  Opt
	}
	cases := []struct {
		name string
		run  OutageRun
		want []want
	}{
		{"a banner that never appeared yields no timings at all, not zero ones", realRun1, []want{
			{"bannerAfterCut", func(t Timeline) Opt { return t.BannerAfterCutMs }, None},
			{"bannerAfterDrop", func(t Timeline) Opt { return t.BannerAfterDropMs }, None},
			{"clearedAt", func(t Timeline) Opt { return t.Banner.ClearedAt }, None},
		}},
		{"the session dropping after the network is back is reported as such", realRun1, []want{
			{"dropAfterCut", func(t Timeline) Opt { return t.DropAfterCutMs }, Some(357711)},
			{"dropWasInside", func(t Timeline) Opt { return t.DropWasInsideOutage }, Some(0)},
		}},
		{"the two timings are measured from different instants and stay apart", passingShape, []want{
			{"bannerAfterCut", func(t Timeline) Opt { return t.BannerAfterCutMs }, Some(107_000)},
			{"bannerAfterDrop", func(t Timeline) Opt { return t.BannerAfterDropMs }, Some(7_000)},
			{"dropWasInside", func(t Timeline) Opt { return t.DropWasInsideOutage }, Some(1)},
			{"clearedAfterReconnect", func(t Timeline) Opt { return t.BannerClearedAfterReconnectMs }, Some(2_000)},
		}},
		{"run 3, as it was: fifteen minutes of blackout and nothing said", run3Before, []want{
			{"unreachableAt", func(t Timeline) Opt { return t.UnreachableAt }, None},
			{"unreachableAfterCut", func(t Timeline) Opt { return t.UnreachableAfterCutMs }, None},
		}},
		{"the same cut, reported: inside the ticket's ~15s, measured from the cable", run3With, []want{
			{"unreachableAfterCut", func(t Timeline) Opt { return t.UnreachableAfterCutMs }, Some(11_400)},
			{"dropAfterCut", func(t Timeline) Opt { return t.DropAfterCutMs }, None},
			{"actionableAfterCut", func(t Timeline) Opt { return t.ActionableAfterCutMs }, Some(11_500)},
		}},
		{"the banner clears when the network comes back", run3With, []want{
			{"reachableAgainAt", func(t Timeline) Opt { return t.ReachableAgainAt }, Some(902_500)},
			{"clearedAt", func(t Timeline) Opt { return t.Banner.ClearedAt }, Some(903_000)},
			{"clearedAfterReachBack", func(t Timeline) Opt { return t.BannerClearedAfterReachBackMs }, Some(500)},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tl := ReduceOutage(tc.run)
			for _, w := range tc.want {
				if got := w.got(tl); got != w.want {
					t.Errorf("%s = %+v, want %+v", w.field, got, w.want)
				}
			}
		})
	}
	if tl := ReduceOutage(realRun1); tl.Banner.Shown || tl.OutageEndedHow != "the 300s cut expired" {
		t.Errorf("realRun1: shown=%v how=%q", tl.Banner.Shown, tl.OutageEndedHow)
	}
	if tl := ReduceOutage(run3With); !tl.Banner.Shown || !tl.Actionable.Shown || tl.Banner.ClearReason != "" {
		t.Errorf("run3With: %+v", tl.Banner)
	}
	if tl := ReduceOutage(run3Before); tl.Banner.Shown || tl.Actionable.Shown {
		t.Error("run3Before showed a banner")
	}
}

func TestAnExpiredCutEndsTheOutageJustAsARestoreDoes(t *testing.T) {
	if end, _ := OutageEnd(OutageRun{CutAt: Some(cut1), Secs: 300}); end != Some(cut1+300_000) {
		t.Errorf("expiry %+v", end)
	}
	if end, _ := OutageEnd(OutageRun{CutAt: Some(cut1), Secs: 300, RestoredAt: Some(cut1 + 120_000)}); end != Some(cut1+120_000) {
		t.Errorf("restore %+v", end)
	}
}

func TestTheDropIsTheFirstDownStateNotTheFirstSessionState(t *testing.T) {
	frames := []Frame{ss(10, "connected", 0, 0), ss(20, "reconnecting", 0, 0), ss(30, "connecting", 0, 0)}
	if got := DropAt(frames); got != Some(20) {
		t.Errorf("DropAt %+v", got)
	}
}

func TestARunThatEndedWithTheBannerUpDidNotObserveItClear(t *testing.T) {
	sp := BannerSpanOf([]Sample{smp(1, "", "", ""), smp(2, "reconnecting", "", ""), smp(3, "disconnected", "", "")}, nil)
	if !sp.Shown || sp.ClearedAt.OK || !strings.Contains(sp.ClearReason, "still on screen") || !reflect.DeepEqual(sp.Kinds, []string{"reconnecting", "disconnected"}) {
		t.Errorf("%+v", sp)
	}
}

// The backend said reconnecting; the screen showed nothing, because the
// strip delays that state by 4000ms. Reading the events instead of the
// frames would turn the silence into a pass.
func TestTheBannerReadingComesFromTheFrameNotFromWhatTheBackendSent(t *testing.T) {
	tl := ReduceOutage(OutageRun{CutAt: Some(0), Secs: 900, RestoredAt: Some(100_000),
		Frames:  []Frame{ss(50_000, "reconnecting", 1, 2000)},
		Samples: []Sample{smp(51_000, "", "", ""), smp(53_000, "", "", "")}})
	if tl.DropAfterCutMs != Some(50_000) || tl.Banner.Shown {
		t.Errorf("drop %+v shown %v", tl.DropAfterCutMs, tl.Banner.Shown)
	}
}

// Real durations: a reconnect into a dead network sits in connecting (its
// token fetch hangs) while reconnecting lasts less than the reveal delay.
// The reduction carries the connecting kind through under its own name.
func TestAConnectingBannerCountsUnderItsOwnName(t *testing.T) {
	const drop = 530_800
	tl := ReduceOutage(OutageRun{CutAt: Some(0), Secs: 900, RestoredAt: Some(577_900),
		Frames: []Frame{ss(drop, "reconnecting", 1, 2000), ss(drop+2_000, "connecting", 0, 0), ss(drop+71_800, "connected", 0, 0)},
		Samples: []Sample{smp(drop-500, "", "", ""), smp(drop+5_500, "connecting", "Connecting…", ""),
			smp(drop+71_500, "connecting", "Connecting…", ""), smp(drop+72_500, "", "", "")}})
	if !tl.Banner.Shown || !reflect.DeepEqual(tl.Banner.Kinds, []string{"connecting"}) {
		t.Errorf("%+v", tl.Banner)
	}
	if tl.BannerAfterDropMs != Some(5_500) || tl.BannerAfterCutMs != Some(536_300) || tl.BannerClearedAfterReconnectMs != Some(700) {
		t.Errorf("afterDrop %+v afterCut %+v cleared %+v", tl.BannerAfterDropMs, tl.BannerAfterCutMs, tl.BannerClearedAfterReconnectMs)
	}
	if tl.Actionable.Shown {
		t.Error("a bare connecting strip scored as actionable")
	}
}

// Both negatives are from a real run: the banner was raised by something
// other than the drop and cleared by something other than the reconnect.
// They must render in words, not as bare negative durations.
func TestNegativeOffsetsRenderInWords(t *testing.T) {
	tl := ReduceOutage(OutageRun{CutAt: Some(0), Secs: 240, RestoredAt: Some(110_300),
		Frames: []Frame{ss(-100, "connecting", 0, 0), ss(10_100, "reconnecting", 1, 2000), ss(153_700, "connected", 0, 0)},
		Samples: []Sample{smp(3_200, "connecting", "Connecting…", ""),
			smp(151_200, "reconnecting", "Reconnecting · attempt 2/4 · next try in 5s", ""), smp(152_200, "", "", "")}})
	if tl.BannerAfterDropMs != Some(-6_900) || tl.BannerClearedAfterReconnectMs != Some(-1_500) {
		t.Fatalf("afterDrop %+v cleared %+v", tl.BannerAfterDropMs, tl.BannerClearedAfterReconnectMs)
	}
	out := tl.Render()
	for _, re := range []string{`6\.9s BEFORE the drop was reported`, `1\.5s BEFORE the reconnect — so the reconnect is not what cleared it`, `t-0\.1s\s+connecting`} {
		if !regexp.MustCompile(re).MatchString(out) {
			t.Errorf("render lacks %s:\n%s", re, out)
		}
	}
	// A transition timestamp may be signed; a duration never renders with
	// a leading minus.
	summary := strings.Split(out, "session:state transitions:")[0]
	if regexp.MustCompile(`-\d`).MatchString(summary) {
		t.Errorf("a bare negative duration in the summary:\n%s", summary)
	}
}

func TestRun3RendersTheSilenceAndTheFix(t *testing.T) {
	if out := ReduceOutage(run3Before).Render(); !strings.Contains(out, "none — the backend never said anything about whether it could reach the service") {
		t.Errorf("the silence is not stated in words:\n%s", out)
	}
	if out := ReduceOutage(run3With).Render(); !regexp.MustCompile(`REPORTED UNREACHABLE \.+ 11\.4s after the cut`).MatchString(out) {
		t.Errorf("%s", out)
	}
}

// The clock must not keep claiming a position during the outage
// (aria.fm-o8dt).
func TestTheReadoutIsWithheldUnderTheStrip(t *testing.T) {
	tl := ReduceOutage(run3With)
	if ok, r := tl.Withheld(); !ok || len(tl.Readouts) != 2 {
		t.Errorf("withheld=%v (%q) readouts=%q", ok, r, tl.Readouts)
	}
	if pass, why := tl.Pass(15_000); !pass {
		t.Errorf("run 3 with the fix fails: %v", why)
	}

	echo := run3With
	echo.Samples = append([]Sample(nil), run3With.Samples...)
	echo.Samples[2] = smp(450_000, "unreachable", "…", "0:05 / 8:01")
	tl = ReduceOutage(echo)
	if ok, r := tl.Withheld(); ok || r != "0:05 / 8:01" {
		t.Errorf("an echoed position passed: %v %q", ok, r)
	}
	if pass, _ := tl.Pass(15_000); pass {
		t.Error("Pass ignored the echoed position")
	}
	if pass, why := ReduceOutage(run3Before).Pass(15_000); pass || len(why) < 3 {
		t.Errorf("run 3 as it was passes, or fails for too few reasons: %v", why)
	}
	late := run3With
	late.Frames = []Frame{{T: 40_000, Event: "reach:state", D: FrameData{State: "lost"}}, rs(902_500, "ok", 902_400, 0)}
	if pass, why := ReduceOutage(late).Pass(15_000); pass || !strings.Contains(strings.Join(why, ";"), "over the 15.0s budget") {
		t.Errorf("a 40s discovery passed the 15s budget: %v", why)
	}
}

func TestAnUnreachableStripIsActionableAndABareConnectingOneIsNot(t *testing.T) {
	if !OutageBanners["unreachable"] || OutageBanners["connecting"] {
		t.Fatal("OutageBanners")
	}
	s := []Sample{smp(1_000, "connecting", "Connecting…", ""), smp(2_000, "unreachable", "…", "")}
	if BannerSpanOf(s, nil).FirstAt != Some(1_000) || BannerSpanOf(s, OutageBanners).FirstAt != Some(2_000) {
		t.Error("first appearance")
	}
}

func TestUnreachableAtTakesTheFirstLost(t *testing.T) {
	frames := []Frame{rs(100, "ok", 90, 0), rs(200, "lost", 90, 0), rs(300, "lost", 90, 0)}
	if UnreachableAt(frames) != Some(200) || len(ReachTransitions(frames)) != 3 || UnreachableAt(nil).OK {
		t.Error("UnreachableAt")
	}
	// The log keeps whatever arrived. A frame with no state must not
	// manufacture a discovery time that never happened.
	bad := []Frame{{T: 100, Event: "reach:state"}, {T: 300, Event: "reach:state", D: FrameData{Failures: 3}}}
	if len(ReachTransitions(bad)) != 0 || UnreachableAt(bad).OK {
		t.Error("a malformed reach:state became a transition")
	}
}
