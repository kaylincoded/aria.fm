package main

import (
	"encoding/json"
	"fmt"

	"aria.fm/internal/dialogue"
)

func main() {
	store := dialogue.NewStore(100)
	engine := dialogue.NewEngine(dialogue.DefaultHosts(), store)

	events := dialogue.DemoEvents()

	fmt.Println("=== Dialogue Engine Demo ===")
	fmt.Println()
	fmt.Printf("Hosts:\n")
	for _, h := range dialogue.DefaultHosts() {
		fmt.Printf("  %s  (ego=%.1f  bitter=%.1f  chaos=%.1f  interrupt_bias=%.1f)\n",
			h.ID, h.Traits.Ego, h.Traits.Bitterness, h.Traits.Chaos, h.Relationships.InterruptBias)
	}
	fmt.Println()

	for _, ev := range events {
		fmt.Printf("--- Event: %s %s ---\n", ev.Type, ev.Song.Genre)
		fmt.Printf("  song.energy=%.2f  genre=%s\n\n", ev.Song.Energy, ev.Song.Genre)

		trace := engine.Evaluate(ev)

		fmt.Printf("  Host evaluations:\n")
		for _, h := range trace.HostEvaluations {
			fmt.Printf("    %s  priority=%.2f  tone=%q  interrupt=%v\n",
				h.HostID, h.Priority, h.Tone, h.Interrupt)
			fmt.Printf("      selected: %s\n", h.SelectedRule)
			for _, r := range h.MatchedRules {
				status := "✓"
				if !r.Matched {
					status = "✗"
				}
				fmt.Printf("      %s %s (%.2f)  %s\n", status, r.RuleName, r.Priority, r.Reason)
			}
			if h.LineText != "" {
				fmt.Printf("      → %q\n", h.LineText)
			}
		}

		if trace.ConflictResolution != nil {
			fmt.Printf("\n  Winner: %s", trace.ConflictResolution.Winner)
			if trace.ConflictResolution.TieBreak != "" {
				fmt.Printf("  (tie-break: %s)", trace.ConflictResolution.TieBreak)
			}
			fmt.Println()
		}

		if trace.Line != nil && trace.Line.Text != "" {
			fmt.Printf("  Spoken: %q  [tone=%q  delay=%dms]\n",
				trace.Line.Text, trace.Line.Tone, trace.Line.DelayMs)
		}
		fmt.Printf("  Resolved in: %dms\n\n", trace.DurationMs)
	}

	fmt.Println("\n=== All Traces (JSON) ===")
	b, _ := json.MarshalIndent(store.Recent(), "", "  ")
	fmt.Println(string(b))
}
