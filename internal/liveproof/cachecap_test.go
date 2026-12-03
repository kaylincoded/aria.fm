package liveproof

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

const gib = int64(1 << 30)

func settingsJSON(capBytes int64, theme string) []byte {
	return []byte(fmt.Sprintf(`{"cache":{"audio_limit_bytes":%d},"theme":{"id":%q},"volume":64,"normalisation":{"mode":"auto"}}`, capBytes, theme))
}

func ccGood() CacheCapRun {
	target := 23 * gib
	lg := &Log{
		Cmds: []CmdAt{{T: 10_000, Cmd: Cmd{Name: "cache-limit", Arg: &target, Ms: 12}}},
		Frames: []Frame{
			ss(5_000, "connected", 0, 0),
			{T: 10_400, Event: "connect:ended"},
			ss(10_500, "connecting", 0, 0),
			ss(12_100, "connected", 0, 0),
		},
		Samples: []Sample{{T: 10_500, UI: UI{Toasts: []string{"Cache cap applied — restarting session"}}}},
	}
	before := settingsJSON(8*gib, "aria-dark")
	return CacheCapRun{
		Before: before, Draft: before,
		After:       []byte(fmt.Sprintf(`{"cache":{"audio_limit_bytes":%d},"theme":{"id":"aria-dark"},"volume":64,"normalisation":{"mode":"auto"},"new_field":false}`, target)),
		TargetBytes: target, Log: lg,
		AppLogSinceApply: fmt.Sprintf("2026/11/13 10:00:02 aria.fm: startSession: audio cache cap %d bytes\n", target),
	}
}

func status(v CacheCapVerdict, name string) string {
	for _, a := range v.Assertions {
		if a.Name == name {
			return a.Status
		}
	}
	return ""
}

func TestCacheCapGreen(t *testing.T) {
	v := DecideCacheCap(ccGood())
	if !v.Pass {
		t.Fatalf("%+v", v.Assertions)
	}
	if len(v.Added) != 1 || v.Added[0] != "new_field=false" {
		t.Errorf("a field the newer build writes is reported, not failed: %v", v.Added)
	}
	if strings.Join(v.Sequence, " ") != "connecting@+500ms connected@+2100ms" {
		t.Errorf("%v", v.Sequence)
	}
}

func TestCacheCapRed(t *testing.T) {
	cases := []struct {
		name, check, want string
		mutate            func(r *CacheCapRun)
	}{
		{"a slider that writes before Apply makes the disk check vacuous", "no-apply-no-write", Fail,
			func(r *CacheCapRun) { r.Draft = settingsJSON(23*gib, "aria-dark") }},
		{"a draft never read is not a control", "no-apply-no-write", Fail, func(r *CacheCapRun) { r.Draft = nil }},
		{"Apply that never reached the backend", "apply-called", Fail, func(r *CacheCapRun) { r.Log.Cmds = nil }},
		{"Apply with the wrong number", "apply-called", Fail, func(r *CacheCapRun) { n := 8 * gib; r.Log.Cmds[0].Arg = &n }},
		{"Apply that failed", "apply-called", Fail, func(r *CacheCapRun) { r.Log.Cmds[0].Err = "settings store unavailable" }},
		{"a cap the toast announced and the disk never got", "cap-persisted-to-disk", Fail,
			func(r *CacheCapRun) { r.After = settingsJSON(8*gib, "aria-dark") }},
		{"a restart that never tore the session down", "session-torn-down", Fail, func(r *CacheCapRun) {
			r.Log.Frames = []Frame{ss(5_000, "connected", 0, 0)}
		}},
		{"a session that never came back", "session-came-back", Fail, func(r *CacheCapRun) {
			r.Log.Frames = r.Log.Frames[:3]
		}},
		{"a restart through the failure path", "no-reconnect-backoff", Fail, func(r *CacheCapRun) {
			r.Log.Frames = append(r.Log.Frames, ss(11_000, "reconnecting", 1, 2000))
		}},
		{"a session restarted under the old cap", "restarted-under-new-cap", Fail, func(r *CacheCapRun) {
			r.AppLogSinceApply = fmt.Sprintf("aria.fm: startSession: audio cache cap %d bytes\n", 8*gib)
		}},
		{"no cap witness at all is inconclusive, not a pass", "restarted-under-new-cap", Inconclusive, func(r *CacheCapRun) {
			r.AppLogSinceApply = ""
		}},
		{"the rewrite lost another setting", "siblings-survived", Fail, func(r *CacheCapRun) {
			r.After = []byte(fmt.Sprintf(`{"cache":{"audio_limit_bytes":%d},"theme":{"id":"aria-light"},"volume":64,"normalisation":{"mode":"auto"}}`, 23*gib))
		}},
		{"no toast", "toast-shown", Fail, func(r *CacheCapRun) { r.Log.Samples = nil }},
		{"a target equal to the cap already there changes nothing", "target-differs", Fail, func(r *CacheCapRun) {
			r.TargetBytes = 8 * gib
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := ccGood()
			tc.mutate(&r)
			v := DecideCacheCap(r)
			if got := status(v, tc.check); got != tc.want || v.Pass {
				t.Errorf("%s = %s (pass=%v), want %s: %+v", tc.check, got, v.Pass, tc.want, v.Assertions)
			}
		})
	}
}

// The library logs its own "audio cap N bytes" where it logs at all; the
// backend's marker is read beside it.
func TestCapsLogged(t *testing.T) {
	log := "x aria.fm: startSession: audio cache cap 100 bytes\ny [player] audio cap 200 bytes\nz cap 5 bytes\n" +
		"2026-12-03 14:05:09.123 INFO  session   startSession: audio cache cap  bytes=300\n"
	if got := CapsLogged(log); fmt.Sprint(got) != "[100 200 300]" {
		t.Errorf("%v", got)
	}
}

// The marker the rig greps for must be what app/session.go logs.
func TestCapMarkerIsWhatTheSessionLogs(t *testing.T) {
	src, err := os.ReadFile("../../app/session.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `sessionLog.Info("`+CapMarker+`", "bytes", limit)`) {
		t.Errorf("app/session.go logs no %q", CapMarker)
	}
	if n := strings.Count(string(src), "logSessionCap(limit)"); n != 2 {
		t.Errorf("logSessionCap is called %d times; both session starts (token and stored credential) must log the cap", n)
	}
}
