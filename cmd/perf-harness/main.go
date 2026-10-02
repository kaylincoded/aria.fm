// perf-harness measures the numbers the Providers SDK migration may not
// make worse by more than 10% (plan D12, aria.fm-lf48.13): cold and warm
// library load, search latency, and time-to-first-audio.
//
// It is driven by scripts/perf-harness.sh, which starts a fresh server per
// sample. The subcommands:
//
//	sample   measure one fresh server, write one sample file
//	report   fold sample files into one run (median, min, max per metric)
//	jitter   fold two runs of the same build into a baseline, recording the
//	         run-to-run difference per metric
//	compare  check a run against a baseline; exit 1 on a regression
//
// Everything is measured through the server's HTTP API, the way the
// frontend reaches it. Time-to-first-audio is measured at the audio output:
// the server plays into a null sink, and the time runs from the Play request
// to the first non-silent sample read from the sink's monitor.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"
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

// Sample is one fresh server's measurements, in milliseconds by metric.
type Sample struct {
	Metrics map[string]float64 `json:"metrics"`
}

type client struct {
	origin, credential string
	http               *http.Client
}

// call posts one RPC and returns how long it took. A non-200 is an error:
// a failed call is not a fast call.
func (c *client) call(method string, args any, out any) (time.Duration, error) {
	body, err := json.Marshal(args)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequest(http.MethodPost, c.origin+"/api/"+method, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.credential)
	start := time.Now()
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", method, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	took := time.Since(start)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", method, err)
	}
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("%s: %s: %s", method, resp.Status, strings.TrimSpace(string(raw)))
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return 0, fmt.Errorf("%s: decode: %w", method, err)
		}
	}
	return took, nil
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func sampleCmd(args []string) error {
	fs := flag.NewFlagSet("sample", flag.ExitOnError)
	origin := fs.String("origin", "", "server origin")
	credential := fs.String("credential", os.Getenv("ARIA_API_CREDENTIAL"), "the server's api credential")
	query := fs.String("query", "", "search query")
	track := fs.String("track", "", "track to play for time-to-first-audio")
	monitor := fs.String("monitor", "", "PulseAudio source to read the server's audio from")
	out := fs.String("out", "", "sample file to write")
	_ = fs.Parse(args)
	if *origin == "" || *credential == "" || *query == "" || *track == "" || *monitor == "" || *out == "" {
		return errors.New("sample needs -origin, -credential, -query, -track, -monitor and -out")
	}
	c := &client{origin: *origin, credential: *credential, http: &http.Client{Timeout: 60 * time.Second}}
	s := Sample{Metrics: map[string]float64{}}

	if err := waitReady(c); err != nil {
		return err
	}

	// Library load: the four calls the library surfaces make together on
	// first open. Cold is the first time this server makes them; warm is the
	// same calls again.
	for _, phase := range []string{"cold", "warm"} {
		if err := libraryLoad(c, phase, s.Metrics); err != nil {
			return err
		}
	}

	// Search, as the search page asks for it: every kind, one page.
	for _, phase := range []string{"cold", "warm"} {
		d, err := c.call("Search", []any{*query, []string{"track", "album", "artist", "playlist"}, 20, 0}, nil)
		if err != nil {
			return err
		}
		s.Metrics["search."+phase] = ms(d)
	}

	// Time to first audio. Cold: this server has never played the track,
	// and its audio cache starts empty. Warm: the same track again.
	for _, phase := range []string{"cold", "warm"} {
		d, err := firstAudio(c, *track, *monitor)
		if errors.Is(err, errNoAudio) {
			// Play was accepted but nothing played: a delivery failure,
			// not a latency. The wrapper retries the sample on a fresh
			// server and records that it did.
			fmt.Fprintf(os.Stderr, "perf-harness: first audio (%s): %v\n", phase, err)
			os.Exit(exitNoAudio)
		}
		if err != nil {
			return fmt.Errorf("first audio (%s): %w", phase, err)
		}
		s.Metrics["first_audio."+phase] = ms(d)
		// The audio heard has to be the track asked for, not whatever
		// the account was playing before.
		var st struct {
			Item *struct {
				URI string `json:"uri"`
			} `json:"item"`
		}
		if _, err := c.call("GetPlaybackState", nil, &st); err != nil {
			return err
		}
		if st.Item == nil || st.Item.URI != *track {
			return fmt.Errorf("first audio (%s): the server reports %+v playing, not %s", phase, st.Item, *track)
		}
		if _, err := c.call("Pause", nil, nil); err != nil {
			return err
		}
		time.Sleep(time.Second)
	}

	return writeJSON(*out, s)
}

// waitReady waits until the server is signed in and its playback session is
// connected, so cold numbers measure the calls, not startup.
func waitReady(c *client) error {
	var signedIn bool
	if _, err := c.call("IsSignedIn", nil, &signedIn); err != nil {
		return err
	}
	if !signedIn {
		return errors.New("the server isn't signed in; sign in to aria.fm once, then rerun")
	}
	deadline := time.Now().Add(90 * time.Second)
	for {
		var st struct {
			State string `json:"state"`
		}
		if _, err := c.call("GetSessionState", nil, &st); err != nil {
			return err
		}
		if st.State == "connected" {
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
	args   any
}{
	{"GetSavedTracks", []any{50, 0}},
	{"GetSavedAlbumsAll", nil},
	{"GetFollowedArtistsAll", nil},
	{"GetMyPlaylistsAll", nil},
}

func libraryLoad(c *client, phase string, m map[string]float64) error {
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
			d, err := c.call(lc.method, lc.args, nil)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, err)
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

// errNoAudio is a Play the server accepted that never produced sound. The
// one cause seen so far: each harness server registers the same Connect
// device id, and the service can deliver to the previous, killed server's
// connection before it notices that one is gone.
var errNoAudio = errors.New("no audio reached the sink within 15s of Play")

// exitNoAudio tells scripts/perf-harness.sh to retry the sample.
const exitNoAudio = 3

// silence is the loudest sample still counted as silence. A null sink is
// digital silence until something plays, so anything above this is audio.
const silence = 64

// firstAudio plays track and returns the time from the Play request to the
// first non-silent sample read from monitor.
func firstAudio(c *client, track, monitor string) (time.Duration, error) {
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
	// the server.
	time.Sleep(300 * time.Millisecond)
	start := time.Now()
	playErr := make(chan error, 1)
	go func() {
		_, err := c.call("Play", []any{map[string]any{"uris": []string{track}}}, nil)
		playErr <- err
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
	fmt.Fprintf(w, "commit %s  %s\n", r.Commit, r.Date)
	fmt.Fprintf(w, "%-44s %10s %10s %10s %4s %10s\n", "metric (ms)", "median", "min", "max", "n", "jitter")
	for _, k := range sortedKeys(r.Metrics) {
		st := r.Metrics[k]
		j := ""
		if st.Jitter > 0 {
			j = fmt.Sprintf("%.1f", st.Jitter)
		}
		fmt.Fprintf(w, "%-44s %10.1f %10.1f %10.1f %4d %10s\n", k, st.Median, st.Min, st.Max, st.N, j)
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

// headline reports whether a metric gates. The six headline metrics
// (library, search and first audio, each cold and warm) gate; the per-call
// rows under library.cold and library.warm are diagnostics. One call's
// latency moved 12% between two runs of an unchanged build, so gating on
// each call alone fails phases for noise (aria.fm-lf48.13).
func headline(metric string) bool { return strings.Count(metric, ".") == 1 }

// alpha is the significance a slowdown needs before it counts.
const alpha = 0.05

// Exit statuses for compare.
const (
	statusOK           = 0
	statusRegression   = 1
	statusInconclusive = 4
)

// compareCmd reports each metric's change against the baseline.
//
// A headline metric regresses when its median is more than the 10% budget
// slower (or more than the baseline's jitter, when that is wider) and a
// one-sided Mann-Whitney test says the run's samples are slower than the
// baseline's (p < 0.05). Per-sample spread on these network-bound metrics
// runs 20-100%, so a median difference alone flagged an unchanged build
// and missed an injected 200ms (aria.fm-lf48.13). A slowdown past the budget
// that the test can't confirm is INCONCLUSIVE: it doesn't pass, and the fix
// is more samples, not a waiver.
//
// The gate compares two builds sampled alternately in one session
// (scripts/perf-harness.sh --base). A stored baseline taken earlier still
// works, but the network's drift since then lands in the comparison.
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
	fmt.Printf("baseline %s, run %s\n", base.Commit, cur.Commit)
	fmt.Printf("%-44s %10s %10s %8s %10s %7s  %s\n", "metric (ms)", "baseline", "run", "change", "allowed", "p", "")
	status := statusOK
	for _, k := range sortedKeys(base.Metrics) {
		b := base.Metrics[k]
		c, ok := cur.Metrics[k]
		if !ok {
			fmt.Printf("%-44s missing from the run\n", k)
			status = statusRegression
			continue
		}
		allowed := b.Median * budget
		note := ""
		if b.Jitter > allowed {
			allowed = b.Jitter
			note = " (jitter wider than 10%)"
		}
		diff := c.Median - b.Median
		p := slowerP(c.Values, b.Values)
		pText := fmt.Sprintf("%.3f", p)
		if p < 0 {
			pText = "-"
		}
		verdict := "ok"
		switch {
		case !headline(k) && diff > allowed:
			verdict = "slower (diagnostic, doesn't gate)"
		case !headline(k):
			verdict = "(diagnostic)"
		case diff <= allowed:
		case p < 0:
			// No samples to test (an older run file): the median rule alone.
			verdict = "REGRESSION (untested: no samples)"
			status = statusRegression
		case p < alpha:
			verdict = "REGRESSION"
			status = statusRegression
		default:
			verdict = "INCONCLUSIVE (rerun with more samples)"
			if status == statusOK {
				status = statusInconclusive
			}
		}
		change := 0.0
		if b.Median > 0 {
			change = diff / b.Median * 100
		}
		fmt.Printf("%-44s %10.1f %10.1f %+7.1f%% %10.1f %7s  %s%s\n", k, b.Median, c.Median, change, allowed, pText, verdict, note)
	}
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
