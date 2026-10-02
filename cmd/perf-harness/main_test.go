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
	tight = []float64{1150, 1152, 1155, 1157, 1160, 1162, 1165}  // first_audio.warm-like
	noisy = []float64{1400, 1500, 1600, 1700, 1900, 2100, 2300} // library-like, ~50% spread
	// A median past 10% over noisy's, with samples overlapping almost
	// entirely: noise could have done it.
	noisyByChance = []float64{1400, 1600, 1900, 1900, 1900, 2000, 2300}
)

// The verdicts the gate can reach, seven samples per side as --base takes.
func TestCompare(t *testing.T) {
	cases := []struct {
		name      string
		cur, base []float64
		want      int
	}{
		{"unchanged", tight, tight, statusOK},
		{"faster", shift(tight, -300), tight, statusOK},
		{"200ms on a tight metric", shift(tight, 200), tight, statusRegression},
		{"just inside 10%", shift(tight, 110), tight, statusOK},
		{"noisy, past 10% by chance", noisyByChance, noisy, statusInconclusive},
		{"noisy, everything 600ms slower", shift(noisy, 600), noisy, statusRegression},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := compare(t, run(map[string]Stat{"m.cold": stat(c.base...)}), run(map[string]Stat{"m.cold": stat(c.cur...)}))
			if got != c.want {
				t.Errorf("status = %d, want %d", got, c.want)
			}
		})
	}
}

// A regression outranks an inconclusive result in the exit status.
func TestCompareRegressionOutranksInconclusive(t *testing.T) {
	base := run(map[string]Stat{"a.cold": stat(noisy...), "b.cold": stat(tight...)})
	cur := run(map[string]Stat{"a.cold": stat(noisyByChance...), "b.cold": stat(shift(tight, 200)...)})
	if got := compare(t, base, cur); got != statusRegression {
		t.Errorf("status = %d, want %d", got, statusRegression)
	}
}

// A run file without samples falls back to the median rule.
func TestCompareWithoutSamples(t *testing.T) {
	base := run(map[string]Stat{"m.cold": {Median: 1000}})
	if got := compare(t, base, run(map[string]Stat{"m.cold": {Median: 1200}})); got != statusRegression {
		t.Errorf("status = %d, want %d", got, statusRegression)
	}
	if got := compare(t, base, run(map[string]Stat{"m.cold": {Median: 1050}})); got != statusOK {
		t.Errorf("status = %d, want %d", got, statusOK)
	}
}

// A baseline's jitter widens the budget when it is wider than 10%.
func TestCompareJitterWidensTheBudget(t *testing.T) {
	b := stat(1000, 1000, 1000, 1000, 1000, 1000, 1000)
	b.Jitter = 300
	if got := compare(t, run(map[string]Stat{"m.cold": b}), run(map[string]Stat{"m.cold": stat(shift(b.Values, 250)...)})); got != statusOK {
		t.Errorf("a slowdown inside the jitter failed: status %d", got)
	}
}

// Per-call rows are diagnostics: a slow call alone doesn't fail the gate,
// a slow headline metric does.
func TestCompareGatesOnlyHeadlineMetrics(t *testing.T) {
	base := run(map[string]Stat{"library.warm": stat(tight...), "library.warm.GetThing": stat(tight...)})
	slowCall := run(map[string]Stat{"library.warm": stat(tight...), "library.warm.GetThing": stat(shift(tight, 500)...)})
	if got := compare(t, base, slowCall); got != statusOK {
		t.Errorf("a slower per-call row failed the gate: status %d", got)
	}
	slowTotal := run(map[string]Stat{"library.warm": stat(shift(tight, 500)...), "library.warm.GetThing": stat(tight...)})
	if got := compare(t, base, slowTotal); got != statusRegression {
		t.Errorf("a slower headline metric passed the gate: status %d", got)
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
	base := run(map[string]Stat{"m.cold": {Median: 1}, "gone.cold": {Median: 1}})
	cur := run(map[string]Stat{"m.cold": {Median: 1}})
	if got := compare(t, base, cur); got != statusRegression {
		t.Fatalf("a metric missing from the run must count as a regression (status %d)", got)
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
