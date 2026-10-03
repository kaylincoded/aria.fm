package main

import (
	"math"
	"path/filepath"
	"reflect"
	"testing"
)

func TestMedian(t *testing.T) {
	cases := []struct {
		in   []float64
		want float64
	}{
		{[]float64{5}, 5},
		{[]float64{3, 1, 2}, 2},
		{[]float64{4, 1, 3, 2}, 2.5},
	}
	for _, c := range cases {
		if got := median(c.in); got != c.want {
			t.Errorf("median(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func run(metrics map[string]Stat) Run {
	return Run{Commit: "c", Query: "q", Track: "t", Metrics: metrics}
}

// stat builds a Stat from samples the way report does.
func stat(v ...float64) Stat {
	st := Stat{Median: median(v), Min: v[0], Max: v[0], N: len(v), Values: v}
	for _, x := range v {
		st.Min, st.Max = min(st.Min, x), max(st.Max, x)
	}
	return st
}

// shift adds d to every sample.
func shift(v []float64, d float64) []float64 {
	out := make([]float64, len(v))
	for i, x := range v {
		out[i] = x + d
	}
	return out
}

func writeRun(t *testing.T, r Run) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "run.json")
	if err := writeJSON(p, r); err != nil {
		t.Fatal(err)
	}
	return p
}

func compare(t *testing.T, base, cur Run) int {
	t.Helper()
	status, err := compareCmd([]string{writeRun(t, base), writeRun(t, cur)})
	if err != nil {
		t.Fatal(err)
	}
	return status
}

// Complete separation of 7 vs 7 is p = 1/C(14,7) = 0.00029 exactly; the
// normal approximation must land well under 0.05 there, and near 0.5 for
// identical samples.
func TestSlowerP(t *testing.T) {
	base := []float64{100, 110, 120, 130, 140, 150, 160}
	if p := slowerP(shift(base, 1000), base); p > 0.005 {
		t.Errorf("fully separated, slower: p = %v, want < 0.005", p)
	}
	if p := slowerP(base, shift(base, 1000)); p < 0.99 {
		t.Errorf("fully separated, faster: p = %v, want ~1", p)
	}
	if p := slowerP(base, base); math.Abs(p-0.5) > 0.1 {
		t.Errorf("identical samples: p = %v, want ~0.5", p)
	}
	if p := slowerP(nil, base); p != -1 {
		t.Errorf("no samples: p = %v, want -1", p)
	}
	if p := slowerP([]float64{5, 5, 5}, []float64{5, 5, 5}); p != 0.5 {
		t.Errorf("all ties: p = %v, want 0.5", p)
	}
}

var (
	tight = []float64{1150, 1152, 1155, 1157, 1160, 1162, 1165} // first_audio.warm-like
	noisy = []float64{1400, 1500, 1600, 1700, 1900, 2100, 2300} // library-like, ~50% spread
	// A median past 10% over noisy's, with samples overlapping almost
	// entirely: noise could have done it.
	noisyByChance = []float64{1400, 1600, 1900, 1900, 1900, 2000, 2300}
)

// full builds a run where every gated metric and its budget source exist,
// all at the given samples, then applies overrides.
func full(local, total []float64, over map[string][]float64) Run {
	m := map[string]Stat{}
	for _, g := range gated {
		if g.metric == g.budgetOf {
			m[g.metric] = stat(total...)
			continue
		}
		m[g.metric] = stat(local...)
		m[g.budgetOf] = stat(total...)
	}
	for k, v := range over {
		m[k] = stat(v...)
	}
	return run(m)
}

var (
	local12  = []float64{11.0, 11.2, 11.3, 11.4, 11.5, 11.6, 11.8} // aria.fm's own ms
	total600 = []float64{560, 580, 590, 600, 610, 630, 650}        // end-to-end ms
)

// The verdicts the gate can reach, seven samples per side as --base takes.
func TestCompare(t *testing.T) {
	cases := []struct {
		name string
		over map[string][]float64
		want int
	}{
		{"unchanged", nil, statusOK},
		// The case that started this (aria.fm-lf48.17): the service got
		// slower, aria.fm didn't. End-to-end is a diagnostic now.
		{"upstream 15% slower, local flat", map[string][]float64{"search.warm": shift(total600, 90)}, statusOK},
		// 200ms of aria.fm's own time is far past 10% of a 600ms call.
		{"200ms injected into aria.fm's time", map[string][]float64{"search.warm.local": shift(local12, 200)}, statusRegression},
		// A few ms of local growth is well inside 10% of the end-to-end.
		{"local +5ms, inside the budget", map[string][]float64{"search.warm.local": shift(local12, 5)}, statusOK},
		{"first audio 200ms slower", map[string][]float64{"first_audio.warm": shift(total600, 200)}, statusRegression},
		{"noisy first audio, past 10% by chance", map[string][]float64{"first_audio.cold": noisyByChance}, statusInconclusive},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base := full(local12, total600, map[string][]float64{"first_audio.cold": noisy})
			over := map[string][]float64{"first_audio.cold": noisy}
			for k, v := range c.over {
				over[k] = v
			}
			if got := compare(t, base, full(local12, total600, over)); got != c.want {
				t.Errorf("status = %d, want %d", got, c.want)
			}
		})
	}
}

// Holm's correction: one metric at p = 0.03 alone would pass an uncorrected
// 0.05 test, but across five gated metrics its threshold is 0.01.
func TestCompareCorrectsForFiveMetrics(t *testing.T) {
	// Seven vs seven, overlapping enough that p lands near 0.03.
	slightly := []float64{11.3, 11.6, 211.4, 211.5, 211.6, 211.7, 211.9}
	base := full(local12, total600, nil)
	cur := full(local12, total600, map[string][]float64{"search.warm.local": slightly})
	p := slowerP(slightly, local12)
	if p < 0.01 || p >= 0.05 {
		t.Fatalf("fixture p = %.4f, want between 0.01 and 0.05", p)
	}
	if got := compare(t, base, cur); got != statusInconclusive {
		t.Errorf("status = %d, want inconclusive: p %.3f is significant alone but not across five", got, p)
	}
}

// A regression outranks an inconclusive result in the exit status.
func TestCompareRegressionOutranksInconclusive(t *testing.T) {
	base := full(local12, total600, map[string][]float64{"first_audio.cold": noisy})
	cur := full(local12, total600, map[string][]float64{"first_audio.cold": noisyByChance, "search.cold.local": shift(local12, 200)})
	if got := compare(t, base, cur); got != statusRegression {
		t.Errorf("status = %d, want %d", got, statusRegression)
	}
}

// A run file without samples falls back to the median rule.
func TestCompareWithoutSamples(t *testing.T) {
	mk := func(v float64) Run {
		m := map[string]Stat{}
		for _, g := range gated {
			m[g.metric] = Stat{Median: 100}
			m[g.budgetOf] = Stat{Median: 1000}
		}
		m["search.warm.local"] = Stat{Median: v}
		return run(m)
	}
	if got := compare(t, mk(100), mk(300)); got != statusRegression {
		t.Errorf("status = %d, want %d", got, statusRegression)
	}
	if got := compare(t, mk(100), mk(150)); got != statusOK {
		t.Errorf("status = %d, want %d", got, statusOK)
	}
}

// Diagnostic rows never gate, however much slower.
func TestCompareGatesOnlyGatedMetrics(t *testing.T) {
	base := full(local12, total600, map[string][]float64{"library.warm": total600})
	cur := full(local12, total600, map[string][]float64{"library.warm": shift(total600, 900)})
	if got := compare(t, base, cur); got != statusOK {
		t.Errorf("a slower diagnostic failed the gate: status %d", got)
	}
}

// A build without the timing lines can't be judged on aria.fm's own time.
func TestCompareNeedsTheTimingMetrics(t *testing.T) {
	base := full(local12, total600, nil)
	delete(base.Metrics, "search.cold.local")
	if got := compare(t, base, full(local12, total600, nil)); got != statusRegression {
		t.Errorf("status = %d, want a refusal when the baseline lacks a gated metric", got)
	}
}

func TestCompareRefusesDifferentInputs(t *testing.T) {
	base := run(map[string]Stat{"m.cold": {Median: 1}})
	cur := base
	cur.Track = "other"
	if _, err := compareCmd([]string{writeRun(t, base), writeRun(t, cur)}); err == nil {
		t.Fatal("a run with a different track compared without complaint")
	}
}

func TestCompareFlagsAMissingMetric(t *testing.T) {
	cur := full(local12, total600, nil)
	delete(cur.Metrics, "library.local")
	if got := compare(t, full(local12, total600, nil), cur); got != statusRegression {
		t.Fatalf("a gated metric missing from the run must count as a regression (status %d)", got)
	}
}

func TestJitter(t *testing.T) {
	a := run(map[string]Stat{"m.cold": {Median: 100, Min: 90, Max: 120, N: 5, Values: []float64{90, 120}}})
	b := run(map[string]Stat{"m.cold": {Median: 130, Min: 110, Max: 150, N: 5, Values: []float64{110, 150}}})
	out := filepath.Join(t.TempDir(), "base.json")
	if err := jitterCmd([]string{"-out", out, writeRun(t, a), writeRun(t, b)}); err != nil {
		t.Fatal(err)
	}
	var base Run
	if err := readJSON(out, &base); err != nil {
		t.Fatal(err)
	}
	got := base.Metrics["m.cold"]
	want := Stat{Median: 115, Min: 90, Max: 150, N: 10, Jitter: 30, Values: []float64{90, 120, 110, 150}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("baseline stat = %+v, want %+v", got, want)
	}

	b.Commit = "other"
	if err := jitterCmd([]string{"-out", out, writeRun(t, a), writeRun(t, b)}); err == nil {
		t.Error("jitter across two different builds was accepted")
	}
}

func TestReport(t *testing.T) {
	dir := t.TempDir()
	var files []string
	for i, v := range []float64{30, 10, 20} {
		p := filepath.Join(dir, "s"+string(rune('a'+i))+".json")
		if err := writeJSON(p, Sample{Metrics: map[string]float64{"m": v}}); err != nil {
			t.Fatal(err)
		}
		files = append(files, p)
	}
	out := filepath.Join(dir, "run.json")
	if err := reportCmd(append([]string{"-out", out, "-commit", "c"}, files...)); err != nil {
		t.Fatal(err)
	}
	var r Run
	if err := readJSON(out, &r); err != nil {
		t.Fatal(err)
	}
	got := r.Metrics["m"]
	if got.Median != 20 || got.Min != 10 || got.Max != 30 || got.N != 3 || len(got.Values) != 3 {
		t.Errorf("stat = %+v, want median 20, min 10, max 30, n 3, three values", got)
	}
}
