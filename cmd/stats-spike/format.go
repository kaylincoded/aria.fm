package main

import (
	"fmt"
	"strings"
)

func fmtTime(ms int) string {
	sec := max(ms, 0) / 1000
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

// plural is lib/plural.ts: the count and the noun agreeing in number,
// grouped — a four-figure library reads badly without it. The plural form
// is the noun plus "s" unless one is given, for anything irregular.
func plural(n int, noun string, pluralForm ...string) string {
	if n == 1 {
		return "1 " + noun
	}
	word := noun + "s"
	if len(pluralForm) > 0 {
		word = pluralForm[0]
	}
	return comma(n) + " " + word
}

// comma groups a count in threes, as JavaScript's toLocaleString did for
// the 0.8.x app's captions.
func comma(n int) string {
	s := itoa(n)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, d := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}
