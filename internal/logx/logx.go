// Package logx is aria.fm's logging: log/slog, a line a person can read, and
// a level per area (aria.fm-supe.2).
//
// Each part of the app logs through its own area:
//
//	var playbackLog = logx.Area("playback")
//	playbackLog.Warn("snapshot failed", "err", err)
//
// and the line reads
//
//	2026-12-03 14:05:09.123 WARN  playback  snapshot failed  err="EOF"
//
// ARIA_LOG sets the levels, in the shape of Laravel's LOG_LEVEL: a default,
// then area=level overrides, so ARIA_LOG=info,playback=debug turns up one
// area without the rest. Install reads it once at startup.
//
// Area may be called from a package-level var, before Install runs: an area
// logger looks up the installed output when it logs, not when it is made.
// Until Install, lines go to stderr at info.
package logx

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

// EnvLevels is the variable Install's caller reads the level spec from.
const EnvLevels = "ARIA_LOG"

// BlockKey is the attribute whose value is written after the line, one
// indented line per line of it: a stack trace stays readable.
const BlockKey = "stack"

// areaWidth pads the area column so messages line up for the usual names.
const areaWidth = 8

// sink is the installed output and levels.
type sink struct {
	mu     sync.Mutex
	w      io.Writer
	levels Levels
	now    func() time.Time
}

var current atomic.Pointer[sink]

// fallback is where lines go before Install: stderr at info.
var fallback = &sink{w: os.Stderr, levels: Levels{Default: slog.LevelInfo}, now: time.Now}

func active() *sink {
	if s := current.Load(); s != nil {
		return s
	}
	return fallback
}

// Install sends every area's lines, and the standard log package's, to w,
// filtered by the level spec (see ParseLevels). A spec that does not parse
// leaves info everywhere and is reported in the returned error; the output
// is installed either way. restore puts back what was there before, for
// tests.
func Install(w io.Writer, spec string) (restore func(), err error) {
	levels, err := ParseLevels(spec)
	if err != nil {
		levels = Levels{Default: slog.LevelInfo}
	}
	prevSink := current.Load()
	prevDefault := slog.Default()
	prevFlags := log.Flags()

	current.Store(&sink{w: w, levels: levels, now: time.Now})
	// The standard log package now writes through the "" area at info, so a
	// log.Printf not yet moved to an area still lands, formatted alike. The
	// line's own timestamp is ours, so log's is turned off.
	slog.SetDefault(slog.New(&handler{}))
	log.SetFlags(0)

	return func() {
		current.Store(prevSink)
		slog.SetDefault(prevDefault)
		log.SetFlags(prevFlags)
	}, err
}

// Area returns the logger for one part of the app. name is what ARIA_LOG
// names it by and what the line shows.
func Area(name string) *slog.Logger { return slog.New(&handler{area: name}) }

// Levels is a default level and per-area overrides.
type Levels struct {
	Default slog.Level
	Areas   map[string]slog.Level
}

// Of returns area's level.
func (l Levels) Of(area string) slog.Level {
	if lv, ok := l.Areas[area]; ok {
		return lv
	}
	return l.Default
}

// ParseLevels reads "info,playback=debug,reach=warn": an optional bare
// default level, then area=level pairs. Empty means info. Levels are debug,
// info, warn and error, in any case.
func ParseLevels(spec string) (Levels, error) {
	l := Levels{Default: slog.LevelInfo}
	for part := range strings.SplitSeq(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		area, level, paired := strings.Cut(part, "=")
		if !paired {
			level, area = area, ""
		}
		var lv slog.Level
		if err := lv.UnmarshalText([]byte(strings.TrimSpace(level))); err != nil {
			return Levels{Default: slog.LevelInfo}, fmt.Errorf("logx: %s=%q: %v", EnvLevels, spec, err)
		}
		area = strings.TrimSpace(area)
		if !paired {
			l.Default = lv
			continue
		}
		if area == "" {
			return Levels{Default: slog.LevelInfo}, fmt.Errorf("logx: %s=%q: a level with no area before '='", EnvLevels, spec)
		}
		if l.Areas == nil {
			l.Areas = map[string]slog.Level{}
		}
		l.Areas[area] = lv
	}
	return l, nil
}

// handler formats one area's records. attrs is the preformatted text of
// what With added; group prefixes the keys of what follows WithGroup.
type handler struct {
	area  string
	attrs string
	group string
}

func (h *handler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= active().levels.Of(h.area)
}

func (h *handler) Handle(_ context.Context, r slog.Record) error {
	s := active()
	at := r.Time
	if at.IsZero() {
		at = s.now()
	}
	var b bytes.Buffer
	b.WriteString(at.Format("2006-01-02 15:04:05.000"))
	b.WriteByte(' ')
	b.WriteString(levelText(r.Level))
	b.WriteByte(' ')
	if h.area != "" {
		b.WriteString(h.area)
		for range areaWidth - len(h.area) {
			b.WriteByte(' ')
		}
		b.WriteString("  ")
	}
	b.WriteString(strings.TrimRightFunc(r.Message, unicode.IsSpace))
	var block string
	if h.attrs != "" || r.NumAttrs() > 0 {
		b.WriteString(" ")
		b.WriteString(h.attrs)
		r.Attrs(func(a slog.Attr) bool {
			// A multi-line block, a stack trace, follows the line
			// indented rather than as one escaped value (aria.fm-supe.4).
			if a.Key == BlockKey && h.group == "" {
				block = a.Value.String()
				return true
			}
			writeAttr(&b, h.group, a)
			return true
		})
	}
	b.WriteByte('\n')
	for line := range strings.SplitSeq(strings.TrimRight(block, "\n"), "\n") {
		if line != "" {
			b.WriteString("    ")
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.w.Write(b.Bytes())
	return err
}

func (h *handler) WithAttrs(as []slog.Attr) slog.Handler {
	next := *h
	var b bytes.Buffer
	b.WriteString(h.attrs)
	for _, a := range as {
		// An "area" attr outside any group renames the area, so
		// slog.Default().With("area", name) works too.
		if a.Key == "area" && h.group == "" {
			next.area = a.Value.String()
			continue
		}
		writeAttr(&b, h.group, a)
	}
	next.attrs = b.String()
	return &next
}

func (h *handler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	next := *h
	next.group = h.group + name + "."
	return &next
}

// levelText is the level, padded to five so messages line up.
func levelText(l slog.Level) string {
	switch {
	case l < slog.LevelInfo:
		return "DEBUG"
	case l < slog.LevelWarn:
		return "INFO "
	case l < slog.LevelError:
		return "WARN "
	default:
		return "ERROR"
	}
}

// writeAttr writes " key=value", with group prefixes, expanding groups.
func writeAttr(b *bytes.Buffer, group string, a slog.Attr) {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return
	}
	if a.Value.Kind() == slog.KindGroup {
		attrs := a.Value.Group()
		prefix := group
		if a.Key != "" {
			prefix += a.Key + "."
		}
		for _, ga := range attrs {
			writeAttr(b, prefix, ga)
		}
		return
	}
	b.WriteByte(' ')
	b.WriteString(group)
	b.WriteString(a.Key)
	b.WriteByte('=')
	b.WriteString(valueText(a.Value))
}

// valueText quotes a value only when it would not read back as one token.
func valueText(v slog.Value) string {
	var s string
	switch v.Kind() {
	case slog.KindString:
		s = v.String()
	case slog.KindTime:
		s = v.Time().Format(time.RFC3339Nano)
	case slog.KindAny:
		if err, ok := v.Any().(error); ok {
			s = err.Error()
		} else {
			s = fmt.Sprint(v.Any())
		}
	default:
		s = v.String()
	}
	if s == "" || strings.ContainsFunc(s, needsQuote) {
		return strconv.Quote(s)
	}
	return s
}

func needsQuote(r rune) bool {
	return unicode.IsSpace(r) || r == '"' || r == '=' || !unicode.IsPrint(r)
}

// String is the spec back, areas sorted, for a startup line that says what
// was turned up.
func (l Levels) String() string {
	parts := []string{strings.ToLower(l.Default.String())}
	names := make([]string, 0, len(l.Areas))
	for n := range l.Areas {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		parts = append(parts, n+"="+strings.ToLower(l.Areas[n].String()))
	}
	return strings.Join(parts, ",")
}
