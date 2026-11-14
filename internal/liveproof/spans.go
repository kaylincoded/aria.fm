package liveproof

import "sort"

// Span is [From, To) in Unix ms, From <= To. An off-by-one here would turn
// a coverage hole into full coverage and make every soak check pass
// vacuously, so the algebra has its own tests. Ported from soak-analyze.mjs.
type Span struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

// MergeSpans merges overlapping or touching spans and drops empty ones.
func MergeSpans(spans []Span) []Span {
	var s []Span
	for _, x := range spans {
		if x.To > x.From {
			s = append(s, x)
		}
	}
	sort.SliceStable(s, func(i, j int) bool { return s[i].From < s[j].From })
	var out []Span
	for _, x := range s {
		if n := len(out); n > 0 && x.From <= out[n-1].To {
			out[n-1].To = max(out[n-1].To, x.To)
			continue
		}
		out = append(out, x)
	}
	return out
}

// IntersectSpans is a ∩ b.
func IntersectSpans(a, b []Span) []Span {
	A, B := MergeSpans(a), MergeSpans(b)
	var out []Span
	for i, j := 0, 0; i < len(A) && j < len(B); {
		from, to := max(A[i].From, B[j].From), min(A[i].To, B[j].To)
		if to > from {
			out = append(out, Span{from, to})
		}
		if A[i].To < B[j].To {
			i++
		} else {
			j++
		}
	}
	return out
}

// SubtractSpans is a minus b.
func SubtractSpans(a, b []Span) []Span {
	B := MergeSpans(b)
	var out []Span
	for _, x := range MergeSpans(a) {
		cur := []Span{x}
		for _, y := range B {
			var next []Span
			for _, c := range cur {
				if y.To <= c.From || y.From >= c.To {
					next = append(next, c)
					continue
				}
				if y.From > c.From {
					next = append(next, Span{c.From, y.From})
				}
				if y.To < c.To {
					next = append(next, Span{y.To, c.To})
				}
			}
			cur = next
		}
		out = append(out, cur...)
	}
	return out
}

// SpanMs is the total length of spans, overlaps counted once.
func SpanMs(spans []Span) int64 {
	var n int64
	for _, s := range MergeSpans(spans) {
		n += s.To - s.From
	}
	return n
}
