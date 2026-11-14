// perf-harness measures the numbers the Providers SDK migration may not
// make worse by more than 10% (plan D12, aria.fm-lf48.13): cold and warm
// library load, search latency, and time-to-first-audio.
//
// It is driven by scripts/perf-harness.sh, which runs a fresh harness
// process per sample. The subcommands:
//
//	sample   measure one fresh process, write one sample file
//	report   fold sample files into one run (median, min, max per metric)
//	jitter   fold two runs of the same build into a baseline, recording the
//	         run-to-run difference per metric
//	compare  check a run against a baseline; exit 1 on a regression
//
// Everything is measured in-process, through app.App as the window calls it
// (internal/boot opens it for both; aria.fm-i24e.8, after the HTTP layer
// went in aria.fm-i24e.3). Time-to-first-audio is measured at the audio
// output: the app plays into a null sink, and the time runs from the Play
// call to the first non-silent sample read from the sink's monitor.
package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"sort"
	"sync"
	"time"

	"aria.fm/app"
	"aria.fm/internal/boot"
	"aria.fm/internal/upstream"
	"aria.fm/pkg/types"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "sample":
		err = sampleCmd(os.Args[2:])
	case "report":
		err = reportCmd(os.Args[2:])
	case "jitter":
		err = jitterCmd(os.Args[2:])
	case "compare":
		var status int
		status, err = compareCmd(os.Args[2:])
		if err == nil && status != 0 {
			os.Exit(status)
		}
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "perf-harness:", err)
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: perf-harness sample|report|jitter|compare [flags]")
	os.Exit(2)
}

// ---- sample ------------------------------------------------------------

// Sample is one fresh process's measurements, in milliseconds by metric.
type Sample struct {
	Metrics map[string]float64 `json:"metrics"`
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func sampleCmd(args []string) error {
	fs := flag.NewFlagSet("sample", flag.ExitOnError)
	query := fs.String("query", "", "search query")
	track := fs.String("track", "", "track to play for time-to-first-audio")
	monitor := fs.String("monitor", "", "PulseAudio source to read the app's audio from")
	out := fs.String("out", "", "sample file to write")
	_ = fs.Parse(args)
	if *query == "" || *track == "" || *monitor == "" || *out == "" {
		return errors.New("sample needs -query, -track, -monitor and -out")
	}
	// The app the window runs, opened as cmd/aria.fm opens it, minus the
	// window: no emitter, so its events go nowhere.
	a, _, err := boot.Open()
	if err != nil {
		return err
	}
	go a.Startup()
	defer a.Shutdown()
	s := Sample{Metrics: map[string]float64{}}

	if err := waitReady(a); err != nil {
		return err
	}

	// Library load: the four calls the library surfaces make together on
	// first open. Cold is the first time this process makes them; warm is
	// the same calls again.
	for _, phase := range []string{"cold", "warm"} {
		if err := libraryLoad(a, phase, s.Metrics); err != nil {
			return err
		}
	}

	// The library calls again, one at a time, so each one's upstream time
	// is its own. library.seq is their end-to-end total; library.local is
	// aria.fm's own time across them.
	for _, lc := range libraryCalls {
		wall, local, err := timed(func() error { return lc.call(a) })
		if err != nil {
			return fmt.Errorf("%s: %w", lc.method, err)
		}
		s.Metrics["library.seq"] += wall
		s.Metrics["library.local"] += local
		s.Metrics["library.seq."+lc.method+".local"] = local
	}

	// Search, as the search page asks for it: every kind, one page.
	for _, phase := range []string{"cold", "warm"} {
		wall, local, err := timed(func() error {
			_, err := a.Search(*query, []string{"track", "album", "artist", "playlist"}, 20, 0)
			return err
		})
		if err != nil {
			return fmt.Errorf("search: %w", err)
		}
		s.Metrics["search."+phase] = wall
		s.Metrics["search."+phase+".local"] = local
	}

	// Time to first audio. Cold: this process has never played the track,
	// and its audio cache starts empty. Warm: the same track again.
	for _, phase := range []string{"cold", "warm"} {
		d, err := firstAudio(a, *track, *monitor)
		if errors.Is(err, errNoAudio) {
			// Play was accepted but nothing played: a delivery failure,
			// not a latency. The wrapper retries the sample in a fresh
			// process and records that it did.
			fmt.Fprintf(os.Stderr, "perf-harness: first audio (%s): %v\n", phase, err)
			a.Shutdown()
			os.Exit(exitNoAudio)
		}
		if err != nil {
			return fmt.Errorf("first audio (%s): %w", phase, err)
		}
		s.Metrics["first_audio."+phase] = ms(d)
		// The audio heard has to be the track asked for, not whatever
		// the account was playing before.
		st, err := a.GetPlaybackState()
		if err != nil {
			return err
		}
		if st == nil || st.Item == nil || st.Item.URI != *track {
			return fmt.Errorf("first audio (%s): the app reports %+v playing, not %s", phase, st, *track)
		}
		if err := a.Pause(); err != nil {
			return err
		}
		time.Sleep(time.Second)
	}

	return writeJSON(*out, s)
}

// timed runs f and returns its end-to-end time and aria.fm's own time in
// it, in milliseconds: the wall time minus the time a request to the
// services behind it was in flight (internal/upstream, aria.fm-lf48.17).
// The in-process form of the old server's ARIA_TIMING lines.
func timed(f func() error) (wall, local float64, err error) {
	b0, t0 := upstream.Busy(), time.Now()
	err = f()
	w, u := time.Since(t0), upstream.Busy()-b0
	return ms(w), ms(w - u), err
}

// waitReady waits until the app is signed in and its playback session is
// connected, so cold numbers measure the calls, not startup.
func waitReady(a *app.App) error {
	if !a.IsSignedIn() {
		return errors.New("aria.fm isn't signed in; sign in once, then rerun")
	}
	deadline := time.Now().Add(90 * time.Second)
	for {
		st := a.GetSessionState()
		if st.State == app.SessionConnected {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("playback session still %q after 90s", st.State)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

var libraryCalls = []struct {
	method string
	call   func(a *app.App) error
}{
	{"GetSavedTracks", func(a *app.App) error { _, err := a.GetSavedTracks(50, 0); return err }},
	{"GetSavedAlbumsAll", func(a *app.App) error { _, err := a.GetSavedAlbumsAll(); return err }},
	{"GetFollowedArtistsAll", func(a *app.App) error { _, err := a.GetFollowedArtistsAll(); return err }},
	{"GetMyPlaylistsAll", func(a *app.App) error { _, err := a.GetMyPlaylistsAll(); return err }},
}

func libraryLoad(a *app.App, phase string, m map[string]float64) error {
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)
	start := time.Now()
	for _, lc := range libraryCalls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t0 := time.Now()
			err := lc.call(a)
			d := time.Since(t0)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", lc.method, err))
				return
			}
			m["library."+phase+"."+lc.method] = ms(d)
		}()
	}
	wg.Wait()
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	m["library."+phase] = ms(time.Since(start))
	return nil
}

// errNoAudio is a Play the app accepted that never produced sound. Each
// harness process registers the same Connect device id, so the service can
// deliver to the previous, exited process's connection.
var errNoAudio = errors.New("no audio reached the sink within 15s of Play")

// exitNoAudio tells scripts/perf-harness.sh to retry the sample.
const exitNoAudio = 3

// silence is the loudest sample still counted as silence. A null sink is
// digital silence until something plays, so anything above this is audio.
const silence = 64

// firstAudio plays track and returns the time from the Play call to the
// first non-silent sample read from monitor.
func firstAudio(a *app.App, track, monitor string) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	rec := exec.CommandContext(ctx, "parec", "-d", monitor, "--format=s16le", "--rate=48000",
		"--channels=2", "--raw", "--latency-msec=5")
	stdout, err := rec.StdoutPipe()
	if err != nil {
		return 0, err
	}
	if err := rec.Start(); err != nil {
		return 0, fmt.Errorf("parec: %w", err)
	}
	defer func() { cancel(); _ = rec.Wait() }()

	heard := make(chan time.Time, 1)
	go func() {
		r := bufio.NewReaderSize(stdout, 4096)
		buf := make([]byte, 1024)
		for {
			n, err := io.ReadFull(r, buf)
			now := time.Now()
			for i := 0; i+1 < n; i += 2 {
				v := int16(binary.LittleEndian.Uint16(buf[i:]))
				if v > silence || v < -silence {
					heard <- now
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	// Let the recorder settle so its first reads aren't counted against
	// the app.
	time.Sleep(300 * time.Millisecond)
	start := time.Now()
	playErr := make(chan error, 1)
	go func() {
		playErr <- a.Play(types.PlayRequest{URIs: []string{track}})
	}()
	select {
	case at := <-heard:
		return at.Sub(start), nil
	case err := <-playErr:
		if err != nil {
			return 0, err
		}
		select {
		case at := <-heard:
			return at.Sub(start), nil
		case <-ctx.Done():
			return 0, errNoAudio
		}
	case <-ctx.Done():
		return 0, errNoAudio
	}
}

// ---- report ------------------------------------------------------------

// Stat summarizes one metric across samples, in milliseconds.
type Stat struct {
	Median float64 `json:"median"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
	N      int     `json:"n"`
	// Jitter is set on a baseline: how far apart two runs of the same
	// build landed. Differences within it are noise.
	Jitter float64 `json:"jitter,omitempty"`
	// Values are the samples themselves, for compare's significance test.
	Values []float64 `json:"values,omitempty"`
}

// Run is a set of samples folded together, or a baseline built from two.
type Run struct {
	Commit  string          `json:"commit"`
	Date    string          `json:"date"`
	Query   string          `json:"query,omitempty"`
	Track   string          `json:"track,omitempty"`
	Metrics map[string]Stat `json:"metrics"`
	Runs    []string        `json:"runs,omitempty"`
}

func median(v []float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

func reportCmd(args []string) error {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	out := fs.String("out", "", "run file to write")
	commit := fs.String("commit", "", "commit measured")
	query := fs.String("query", "", "search query used")
	track := fs.String("track", "", "track used")
	_ = fs.Parse(args)
	if *out == "" || fs.NArg() == 0 {
		return errors.New("report needs -out and one or more sample files")
	}
	values := map[string][]float64{}
	for _, f := range fs.Args() {
		var s Sample
		if err := readJSON(f, &s); err != nil {
			return err
		}
		for k, v := range s.Metrics {
			values[k] = append(values[k], v)
		}
	}
	r := Run{Commit: *commit, Date: time.Now().UTC().Format(time.RFC3339), Query: *query, Track: *track, Metrics: map[string]Stat{}}
	for k, v := range values {
		st := Stat{Median: median(v), Min: v[0], Max: v[0], N: len(v), Values: v}
		for _, x := range v {
			st.Min = min(st.Min, x)
			st.Max = max(st.Max, x)
		}
		r.Metrics[k] = st
	}
	if err := writeJSON(*out, r); err != nil {
		return err
	}
	printRun(os.Stdout, r)
	return nil
}

func printRun(w io.Writer, r Run) {
	_, _ = fmt.Fprintf(w, "commit %s  %s\n", r.Commit, r.Date)
	_, _ = fmt.Fprintf(w, "%-44s %10s %10s %10s %4s %10s\n", "metric (ms)", "median", "min", "max", "n", "jitter")
	for _, k := range sortedKeys(r.Metrics) {
		st := r.Metrics[k]
		j := ""
		if st.Jitter > 0 {
			j = fmt.Sprintf("%.1f", st.Jitter)
		}
		_, _ = fmt.Fprintf(w, "%-44s %10.1f %10.1f %10.1f %4d %10s\n", k, st.Median, st.Min, st.Max, st.N, j)
	}
}

func sortedKeys(m map[string]Stat) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// ---- jitter ------------------------------------------------------------

// jitterCmd folds two runs of the same build into a baseline. Each metric's
// median is the mean of the two runs' medians, and its jitter is how far
// apart they were.
func jitterCmd(args []string) error {
	fs := flag.NewFlagSet("jitter", flag.ExitOnError)
	out := fs.String("out", "", "baseline file to write")
	_ = fs.Parse(args)
	if *out == "" || fs.NArg() != 2 {
		return errors.New("jitter needs -out and exactly two run files")
	}
	var a, b Run
	if err := readJSON(fs.Arg(0), &a); err != nil {
		return err
	}
	if err := readJSON(fs.Arg(1), &b); err != nil {
		return err
	}
	if a.Commit != b.Commit {
		return fmt.Errorf("the runs measured different commits (%s, %s); jitter is only meaningful on one build", a.Commit, b.Commit)
	}
	base := Run{Commit: a.Commit, Date: time.Now().UTC().Format(time.RFC3339), Query: a.Query, Track: a.Track,
		Metrics: map[string]Stat{}, Runs: []string{fs.Arg(0), fs.Arg(1)}}
	for k, sa := range a.Metrics {
		sb, ok := b.Metrics[k]
		if !ok {
			return fmt.Errorf("metric %s is missing from %s", k, fs.Arg(1))
		}
		jit := sa.Median - sb.Median
		if jit < 0 {
			jit = -jit
		}
		base.Metrics[k] = Stat{Median: (sa.Median + sb.Median) / 2, Min: min(sa.Min, sb.Min),
			Max: max(sa.Max, sb.Max), N: sa.N + sb.N, Jitter: jit,
			Values: append(append([]float64(nil), sa.Values...), sb.Values...)}
	}
	if err := writeJSON(*out, base); err != nil {
		return err
	}
	printRun(os.Stdout, base)
	return nil
}

// ---- compare -----------------------------------------------------------

// budget is the slowdown a phase may cost (plan D12).
const budget = 0.10

// gated are the metrics the D12 gate decides on (aria.fm-lf48.17); every
// other metric is a diagnostic. Where time can be split, the gate looks only
// at aria.fm's share ("local": wall time minus upstream time), since
// the service's latency drifts by more than the budget between runs. That
// share may grow by at most 10% of the end-to-end median named by budgetOf.
// First audio can't be split, so it gates end to end.
var gated = []struct{ metric, budgetOf string }{
	{"search.cold.local", "search.cold"},
	{"search.warm.local", "search.warm"},
	{"library.local", "library.seq"},
	{"first_audio.cold", "first_audio.cold"},
	{"first_audio.warm", "first_audio.warm"},
}

// alpha is the family-wise significance across the gated metrics, held by
// Holm's method: testing five metrics at 0.05 each would fail an unchanged
// build far more often than one time in twenty.
const alpha = 0.05

// Exit statuses for compare.
const (
	statusOK           = 0
	statusRegression   = 1
	statusInconclusive = 4
)

type verdictRow struct {
	metric        string
	base, run     Stat
	allowed, diff float64
	p             float64
	gated         bool
}

// compareCmd reports each metric's change against the baseline and decides
// the gate.
//
// A gated metric regresses when its median grew by more than its budget (or
// the baseline's jitter, when that is wider) and the one-sided Mann-Whitney
// test says the run is slower, after Holm's correction across the gated
// metrics. A growth past budget the test can't confirm is INCONCLUSIVE: it
// doesn't pass, and the answer is more samples. The gate compares two builds
// sampled alternately in one session (scripts/perf-harness.sh --base).
func compareCmd(args []string) (int, error) {
	fs := flag.NewFlagSet("compare", flag.ExitOnError)
	_ = fs.Parse(args)
	if fs.NArg() != 2 {
		return 0, errors.New("compare needs a baseline file and a run file")
	}
	var base, cur Run
	if err := readJSON(fs.Arg(0), &base); err != nil {
		return 0, err
	}
	if err := readJSON(fs.Arg(1), &cur); err != nil {
		return 0, err
	}
	if base.Track != cur.Track || base.Query != cur.Query {
		return 0, fmt.Errorf("baseline and run used different inputs (track %q vs %q, query %q vs %q)",
			base.Track, cur.Track, base.Query, cur.Query)
	}
	status := statusOK
	for _, g := range gated {
		_, inBase := base.Metrics[g.metric]
		_, inRun := cur.Metrics[g.metric]
		if !inBase || !inRun {
			fmt.Printf("%s is missing from the %s; both builds need the timing lines (aria.fm-lf48.17)\n",
				g.metric, map[bool]string{true: "run", false: "baseline"}[inBase])
			status = statusRegression
		}
	}

	var rows []verdictRow
	isGated := map[string]string{}
	for _, g := range gated {
		isGated[g.metric] = g.budgetOf
	}
	for _, k := range sortedKeys(base.Metrics) {
		b := base.Metrics[k]
		c, ok := cur.Metrics[k]
		if !ok {
			continue
		}
		r := verdictRow{metric: k, base: b, run: c, diff: c.Median - b.Median, p: slowerP(c.Values, b.Values)}
		budgetOf, g := isGated[k]
		r.gated = g
		ref := b.Median
		if g {
			if bm, ok := base.Metrics[budgetOf]; ok {
				ref = bm.Median
			}
		}
		r.allowed = ref * budget
		if b.Jitter > r.allowed {
			r.allowed = b.Jitter
		}
		rows = append(rows, r)
	}

	// Holm: order the gated p-values; the i-th smallest (from 0) must be
	// below alpha/(m-i), stopping at the first that isn't.
	var gp []int
	for i, r := range rows {
		if r.gated {
			gp = append(gp, i)
		}
	}
	sort.Slice(gp, func(a, b int) bool { return rows[gp[a]].p < rows[gp[b]].p })
	confirmed := map[int]bool{}
	for rank, i := range gp {
		p := rows[i].p
		if p < 0 || p >= alpha/float64(len(gp)-rank) {
			break
		}
		confirmed[i] = true
	}

	fmt.Printf("baseline %s, run %s\n", base.Commit, cur.Commit)
	fmt.Printf("%-44s %10s %10s %8s %10s %7s  %s\n", "metric (ms)", "baseline", "run", "change", "allowed", "p", "")
	for i, r := range rows {
		pText := fmt.Sprintf("%.3f", r.p)
		if r.p < 0 {
			pText = "-"
		}
		verdict := "(diagnostic)"
		switch {
		case !r.gated && r.diff > r.allowed:
			verdict = "slower (diagnostic, doesn't gate)"
		case !r.gated:
		case r.diff <= r.allowed:
			verdict = "ok"
		case r.p < 0:
			verdict = "REGRESSION (untested: no samples)"
			status = statusRegression
		case confirmed[i]:
			verdict = "REGRESSION"
			status = statusRegression
		default:
			verdict = "INCONCLUSIVE (rerun with more samples)"
			if status == statusOK {
				status = statusInconclusive
			}
		}
		change := 0.0
		if r.base.Median > 0 {
			change = r.diff / r.base.Median * 100
		}
		fmt.Printf("%-44s %10.1f %10.1f %+7.1f%% %10.1f %7s  %s\n", r.metric, r.base.Median, r.run.Median, change, r.allowed, pText, verdict)
	}
	fmt.Printf("gated: %d metrics, Holm-corrected at %.2f; local = aria.fm's own time, budget = 10%% of the base's end-to-end\n", len(gp), alpha)
	return status, nil
}

// slowerP is the one-sided Mann-Whitney p-value for "run is slower than
// base", using the normal approximation with tie and continuity
// corrections. It is -1 when either side has no samples.
func slowerP(run, base []float64) float64 {
	n1, n2 := float64(len(run)), float64(len(base))
	if n1 == 0 || n2 == 0 {
		return -1
	}
	// U counts the pairs where the run sample is slower, ties as half.
	u := 0.0
	for _, x := range run {
		for _, y := range base {
			switch {
			case x > y:
				u++
			case x == y:
				u += 0.5
			}
		}
	}
	// Tie correction needs the tie groups across both samples.
	all := append(append([]float64(nil), run...), base...)
	sort.Float64s(all)
	ties := 0.0
	for i := 0; i < len(all); {
		j := i
		for j < len(all) && all[j] == all[i] {
			j++
		}
		t := float64(j - i)
		ties += t*t*t - t
		i = j
	}
	n := n1 + n2
	mean := n1 * n2 / 2
	variance := n1 * n2 / 12 * ((n + 1) - ties/(n*(n-1)))
	if variance <= 0 {
		return 0.5
	}
	z := (u - mean - 0.5) / math.Sqrt(variance)
	return 0.5 * math.Erfc(z/math.Sqrt2)
}

// ---- files -------------------------------------------------------------

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
