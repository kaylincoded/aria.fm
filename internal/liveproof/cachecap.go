package liveproof

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// The cache-capacity rig (aria.fm-80l): Preferences ▸ Cache ▸ Apply
// actually changes the cap. The toast proves nothing on its own — the
// window raises it whatever the backend did — so each link is its own
// check:
//
//	slider moved, NOT applied   -> settings.json unchanged (the control)
//	Apply                       -> the window calls UpdateCacheLimit
//	                            -> audio_limit_bytes ON DISK is the target
//	                            -> connect:ended, the session's teardown
//	                            -> back to connected with no reconnect backoff
//	                            -> the new session started under the target
//	                            -> every other setting survived the rewrite
//
// settings.json is read out of process, by the run script, at each step.
// Ported from cachecap-observe.mjs.

// CapMarker is the message app/session.go logs as it starts a session,
// with the cap as its bytes field (aria.fm-supe.2); the library's own
// "audio cap N bytes" is read too where it logs one, and so is the line
// before logx, "audio cache cap N bytes", in a log from an older build.
const CapMarker = "startSession: audio cache cap"

var capLine = regexp.MustCompile(`audio (?:cache )?cap(?: (\d+) bytes|  bytes=(\d+))`)

// CapsLogged are the caps aria.log says sessions were started under, in
// order.
func CapsLogged(appLog string) []int64 {
	var out []int64
	for _, m := range capLine.FindAllStringSubmatch(appLog, -1) {
		if n, err := strconv.ParseInt(m[1]+m[2], 10, 64); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// CacheCapRun is a recorded run: the three settings.json snapshots, the
// cap asked for, the rig log, and aria.log from the Apply on.
type CacheCapRun struct {
	Before, Draft, After []byte
	TargetBytes          int64
	Log                  *Log
	AppLogSinceApply     string
}

// Assertion is one link.
type Assertion struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

func digest(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// diskCap is audio_limit_bytes in a settings.json, or absent.
func diskCap(b []byte) (Opt, error) {
	var s struct {
		Cache struct {
			AudioLimitBytes *int64 `json:"audio_limit_bytes"`
		} `json:"cache"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return None, err
	}
	if s.Cache.AudioLimitBytes == nil {
		return None, nil
	}
	return Some(*s.Cache.AudioLimitBytes), nil
}

// ChangedPaths are the values present in before that differ in after,
// the cap under test aside. New keys are not changes: the store writes
// the whole struct, so a newer build adds fields at their zero value.
func ChangedPaths(before, after map[string]any, prefix string) []string {
	var out []string
	for k, bv := range before {
		if prefix == "" && k == "cache" {
			continue
		}
		p := k
		if prefix != "" {
			p = prefix + "." + k
		}
		av := after[k]
		if bm, ok := bv.(map[string]any); ok {
			am, _ := av.(map[string]any)
			out = append(out, ChangedPaths(bm, am, p)...)
			continue
		}
		bj, _ := json.Marshal(bv)
		aj, _ := json.Marshal(av)
		if !bytes.Equal(bj, aj) {
			out = append(out, fmt.Sprintf("%s: %s -> %s", p, bj, aj))
		}
	}
	sort.Strings(out)
	return out
}

// AddedPaths are the keys after has and before did not: reported, not
// failed.
func AddedPaths(before, after map[string]any, prefix string) []string {
	var out []string
	for k, av := range after {
		p := k
		if prefix != "" {
			p = prefix + "." + k
		}
		bv, had := before[k]
		if !had {
			j, _ := json.Marshal(av)
			out = append(out, p+"="+string(j))
			continue
		}
		if am, ok := av.(map[string]any); ok {
			bm, _ := bv.(map[string]any)
			out = append(out, AddedPaths(bm, am, p)...)
		}
	}
	sort.Strings(out)
	return out
}

// CacheCapVerdict is the run decided.
type CacheCapVerdict struct {
	Pass       bool        `json:"pass"`
	Assertions []Assertion `json:"assertions"`
	Sequence   []string    `json:"session_sequence"`
	Added      []string    `json:"added"`
}

// DecideCacheCap decides the run. Pass needs every link; an Inconclusive
// link (a witness that was not there to read) is not a pass.
func DecideCacheCap(r CacheCapRun) CacheCapVerdict {
	var v CacheCapVerdict
	add := func(name string, ok bool, detail string, a ...any) {
		st := Fail
		if ok {
			st = Pass
		}
		v.Assertions = append(v.Assertions, Assertion{name, st, fmt.Sprintf(detail, a...)})
	}
	unknown := func(name, detail string) {
		v.Assertions = append(v.Assertions, Assertion{name, Inconclusive, detail})
	}

	before, berr := diskCap(r.Before)
	if berr != nil || len(r.Before) == 0 {
		add("settings-readable", false, "settings.json before the run did not parse: %v", berr)
		return v
	}
	add("target-differs", before.V != r.TargetBytes, "the cap on disk was %d, the target %d", before.V, r.TargetBytes)

	// The control: a dirty slider without Apply writes nothing.
	same := len(r.Draft) > 0 && digest(r.Draft) == digest(r.Before)
	draft := "CHANGED"
	switch {
	case len(r.Draft) == 0:
		draft = "NOT READ"
	case same:
		draft = "unchanged"
	}
	add("no-apply-no-write", same, "settings.json after the slider moved and before Apply: %s", draft)

	var apply *CmdAt
	for i, c := range r.Log.Cmds {
		if c.Name == "cache-limit" {
			apply = &r.Log.Cmds[i]
			break
		}
	}
	switch {
	case apply == nil:
		add("apply-called", false, "the window never called UpdateCacheLimit: Apply was not pressed, or did nothing")
	case apply.Err != "":
		add("apply-called", false, "UpdateCacheLimit failed: %s", apply.Err)
	case apply.Arg == nil || *apply.Arg != r.TargetBytes:
		add("apply-called", false, "UpdateCacheLimit was called with %v, not the target %d", Optional(apply.Arg), r.TargetBytes)
	default:
		add("apply-called", true, "UpdateCacheLimit(%d), %dms", *apply.Arg, apply.Ms)
	}

	after, aerr := diskCap(r.After)
	add("cap-persisted-to-disk", aerr == nil && after == Some(r.TargetBytes), "settings.json audio_limit_bytes = %v after Apply, target %d", after, r.TargetBytes)

	var applyT int64
	if apply != nil {
		applyT = apply.T
	}
	var ended *Frame
	var seq []Transition
	for i, f := range r.Log.Frames {
		if f.T < applyT {
			continue
		}
		if f.Event == "connect:ended" && ended == nil {
			ended = &r.Log.Frames[i]
		}
		if f.Event == "session:state" && f.D.State != "" {
			seq = append(seq, Transition{f.T, f.D.State, f.D.Attempt, f.D.MaxAttempts, f.D.NextRetryInMs})
		}
	}
	for _, s := range seq {
		v.Sequence = append(v.Sequence, fmt.Sprintf("%s@+%dms", s.State, s.T-applyT))
	}
	if ended != nil {
		add("session-torn-down", apply != nil, "connect:ended at +%dms", ended.T-applyT)
	} else {
		add("session-torn-down", false, "connect:ended never arrived after Apply")
	}
	back := false
	for _, s := range seq {
		back = back || s.State == "connected"
	}
	add("session-came-back", back, "session:state after Apply: %s", orNone(strings.Join(v.Sequence, " -> ")))
	// The fast path is defined by what it doesn't do: it resets the
	// counter and skips the backoff. reconnecting, or a non-zero attempt,
	// means the restart went through the failure path.
	backoff := ""
	for _, s := range seq {
		if s.State == "reconnecting" || s.Attempt != 0 {
			backoff = fmt.Sprintf("%s attempt %d at +%dms", s.State, s.Attempt, s.T-applyT)
			break
		}
	}
	detail := "no reconnecting and attempt 0 throughout"
	switch {
	case len(seq) == 0:
		detail = "no session:state after Apply"
	case backoff != "":
		detail = "saw " + backoff
	}
	add("no-reconnect-backoff", backoff == "" && len(seq) > 0, "%s", detail)

	caps := CapsLogged(r.AppLogSinceApply)
	switch {
	case len(caps) == 0:
		unknown("restarted-under-new-cap", "aria.log since Apply names no session cap — the witness is missing, which is not evidence either way")
	default:
		got := false
		for _, c := range caps {
			got = got || c == r.TargetBytes
		}
		add("restarted-under-new-cap", got, "caps in aria.log since Apply: %v, target %d", caps, r.TargetBytes)
	}

	var bm, am map[string]any
	if json.Unmarshal(r.Before, &bm) != nil || json.Unmarshal(r.After, &am) != nil {
		add("siblings-survived", false, "a settings.json snapshot did not parse")
	} else {
		ch := ChangedPaths(bm, am, "")
		v.Added = AddedPaths(bm, am, "")
		add("siblings-survived", len(ch) == 0, "%s", orNone(strings.Join(ch, "; ")))
	}

	toast := ""
	for _, s := range r.Log.Samples {
		for _, t := range s.Toasts {
			if s.T >= applyT && strings.HasPrefix(t, "Cache cap applied") {
				toast = t
			}
		}
	}
	add("toast-shown", toast != "", "%s", orNone(toast))

	v.Pass = true
	for _, a := range v.Assertions {
		v.Pass = v.Pass && a.Status == Pass
	}
	return v
}

func orNone(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}
