package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"aria.fm/internal/liveproof"
)

// runSoak decides the soak (aria.fm-0fdd). The judgements are
// liveproof.AnalyzeSoak's; this adds what needs the files: the two
// recorders cross-checked, the negative controls at both ends read back,
// and where an event went missing between aria.log and the rig log.
func runSoak(args []string) error {
	fs := flag.NewFlagSet("soak", flag.ContinueOnError)
	required := fs.Float64("minutes", 0, "the coverage required, overriding run.json's required_minutes (default 60)")
	dir, err := dirArg(fs, args)
	if err != nil {
		return err
	}
	run, lg, err := liveproof.ReadRun(dir)
	if err != nil {
		return err
	}
	read := func(name string) string {
		b, _ := os.ReadFile(filepath.Join(dir, name))
		return string(b)
	}
	t0 := run.AudioStartedAt
	if t0 == 0 {
		t0 = run.StartedAt
	}
	wav := liveproof.ParseFFmpegRMS(read("rms.txt"), t0)
	live := liveproof.ReadRMSLines(strings.NewReader(read("rms-live.jsonl")))
	// The wav is authoritative because anyone can reduce it again; the
	// live stream is the fallback, and always cross-checked.
	rms, source := wav, "audio.wav via ffmpeg (authoritative)"
	if len(wav) == 0 {
		rms, source = live, "rms-live.jsonl (the wav is missing — FALLBACK)"
	}
	req := run.RequiredMinutes
	if *required > 0 {
		req = *required
	}
	v := liveproof.AnalyzeSoak(liveproof.SoakRun{Frames: lg.Frames, Samples: lg.Samples, RMS: rms,
		StartedAt: run.StartedAt, EndedAt: run.EndedAt, Phases: run.Phases, RequiredMinutes: req})

	ms := func(t int64) string { return time.UnixMilli(t).UTC().Format(time.RFC3339) }
	fmt.Printf("soak %s\n", dir)
	fmt.Printf("run %s .. %s (%.1f min wall)\n", ms(run.StartedAt), ms(run.EndedAt), float64(run.EndedAt-run.StartedAt)/60000)
	fmt.Printf("body %s .. %s (%.1f min)\n", ms(v.Body.From), ms(v.Body.To), float64(v.Body.To-v.Body.From)/60000)
	fmt.Printf("RMS from %s\n", source)
	fmt.Printf("events %d  ui samples %d  rms(wav) %d  rms(live) %d  unreadable lines %d\n", len(lg.Frames), len(lg.Samples), len(wav), len(live), lg.Bad)
	if run.Error != "" {
		fmt.Printf("RUN ERROR: %s\n", run.Error)
	}
	fmt.Println("\nchecks")
	fmt.Print(v.Render())

	// The controls decide whether the checks above are about anything.
	fmt.Println("\nnegative controls — the app silencing its own pipeline with volume 0")
	controls := map[string]liveproof.Control{}
	for _, tag := range []string{"open", "close"} {
		var ph *liveproof.Phase
		for i := range run.Phases {
			if run.Phases[i].Name == "control-"+tag {
				ph = &run.Phases[i]
			}
		}
		if ph == nil {
			fmt.Printf("  %-6s NOT RUN — without it, nothing here is vouched for at that end of the run\n", tag)
			continue
		}
		c := liveproof.ReadControl(tag, *ph, lg.Frames, rms)
		controls[tag] = c
		switch {
		case !c.Ran:
			fmt.Printf("  %-6s NOT RUN — no volume 0 then back inside the phase\n", tag)
		default:
			fmt.Printf("  %-6s %s  muted: %d/%d windows audible   restored: %d/%d audible\n", tag, passWord(c.Pass),
				c.MutedAudible, c.MutedWindows, c.RestoredAudible, c.RestoredWindows)
		}
	}
	controlsOK := controls["open"].Pass && controls["close"].Pass
	if controlsOK {
		fmt.Println("  the PCM channel was measuring this app at BOTH ends of the run")
	} else {
		fmt.Println("  the PCM channel measuring this app is NOT ESTABLISHED at both ends")
	}

	fmt.Println("\nthe two recorders, cross-checked (independently built, same monitor)")
	xc := liveproof.CrossCheckRecorders(wav, live)
	if xc.Why != "" {
		fmt.Printf("  CANNOT COMPARE — %s (wav %d windows, live %d)\n", xc.Why, len(wav), len(live))
	} else {
		word := "DISAGREE"
		if xc.OK {
			word = "AGREE"
		}
		fmt.Printf("  %s  %d/%d aligned 100ms windows agree on audible-vs-silent and within 6 dB (%.1f%%)\n", word, xc.Agree, xc.N, xc.Ratio*100)
		for _, d := range xc.Disagree {
			fmt.Printf("    %s  wav %.1f dB  live %.1f dB\n", ms(d.T), d.Wav, d.Live)
		}
	}

	appLog := read("app.log")
	inGo := liveproof.LoggedEvents(appLog)
	fmt.Println("\nthe three events aria.fm-2ve says get swallowed")
	fmt.Printf("  %-24s %-24s %s\n", "event", "in aria.log (Go got it)", "in the rig log (the window got it)")
	for _, n := range liveproof.NamedEvents {
		fmt.Printf("  %-24s %-24d %d\n", n, inGo[n], v.Named[n])
	}
	if appLog == "" {
		fmt.Println("  (no app.log in the run directory — the aria.log column is not evidence of anything)")
	}
	fmt.Printf("  frozen as paused %d time(s)\n", liveproof.Freezes(appLog))
	fmt.Printf("  track changes in playback:state: %d; player:end-of-track in the body: %d\n", v.TrackChanges, v.EndOfTrackCount)

	fmt.Println("\nevery topic seen")
	type kv struct {
		k string
		v int
	}
	var topics []kv
	for k, n := range v.Counts {
		topics = append(topics, kv{k, n})
	}
	sort.Slice(topics, func(i, j int) bool {
		return topics[i].v > topics[j].v || (topics[i].v == topics[j].v && topics[i].k < topics[j].k)
	})
	for _, t := range topics {
		fmt.Printf("  %-30s %d\n", t.k, t.v)
	}
	fmt.Printf("\ntracks played: %d\n", len(v.Tracks))
	for _, t := range v.Tracks {
		fmt.Printf("  %s  %s\n", ms(t.T), t.Name)
	}
	if end := strings.TrimSpace(read("audio-end.json")); end != "" && !strings.Contains(end, `"moved": false`) {
		fmt.Printf("\naudio route at the end: %s\n", end)
	}

	// Fold in what AnalyzeSoak can't see: the controls and the
	// cross-check.
	verdict := v.Verdict
	var extra []string
	if !controlsOK {
		extra = append(extra, "the negative controls did not pass at both ends")
	}
	if !xc.OK {
		if xc.Why != "" {
			extra = append(extra, "the recorders could not be compared ("+xc.Why+")")
		} else {
			extra = append(extra, "the two recorders do not agree")
		}
	}
	if len(extra) > 0 && verdict != liveproof.Fail {
		verdict = liveproof.Inconclusive
	}
	fmt.Printf("\nVERDICT: %s%s\n", strings.ToUpper(verdict), dashJoin(extra))
	fmt.Printf("asserted playback under all three channels: %.2f min (required %g)\n", v.AssertedMinutes, v.RequiredMinutes)
	if v.Check("C6-recovery").Status == liveproof.NotExercised {
		fmt.Println("NOTE: nothing stopped during this run. That is coverage, not a verdict on aria.fm-2ve:")
		fmt.Println("      an intermittent bug that did not appear in one hour has not been disproven.")
	}
	if err := writeVerdict(dir, map[string]any{"rig": "soak", "verdict": verdict, "extra": extra, "rms_source": source,
		"cross_check": xc, "controls": controls, "controls_ok": controlsOK, "named_in_aria_log": inGo,
		"freezes": liveproof.Freezes(appLog), "result": v}); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if verdict == liveproof.Fail {
		return errFailed
	}
	return nil
}

func passWord(ok bool) string {
	if ok {
		return "PASS"
	}
	return "FAIL"
}

func dashJoin(xs []string) string {
	if len(xs) == 0 {
		return ""
	}
	return " — " + strings.Join(xs, "; ")
}

// runRMS is the live tripwire: raw PCM on stdin, one window a line on
// stdout as each completes. Not ffmpeg, whose astats output is buffered
// for minutes; it is cross-checked against the wav afterwards.
func runRMS(args []string) error {
	fs := flag.NewFlagSet("rms", flag.ContinueOnError)
	t0 := fs.Int64("t0", time.Now().UnixMilli(), "Unix ms of the first sample")
	rate := fs.Int("rate", 48000, "sample rate")
	channels := fs.Int("channels", 2, "channels")
	window := fs.Int("window", 100, "window, ms")
	if err := fs.Parse(args); err != nil {
		return err
	}
	w := bufio.NewWriter(os.Stdout)
	err := liveproof.WriteRMS(bufio.NewReaderSize(os.Stdin, 1<<16), w, *t0, *rate, *channels, *window)
	if ferr := w.Flush(); err == nil {
		err = ferr
	}
	return err
}
