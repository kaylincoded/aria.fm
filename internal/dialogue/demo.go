package dialogue

import (
	"time"
)

// DemoEvents returns the canonical demo event set: one event per energy
// band so the default tuning's intended winner distribution (chaz high,
// kaylin mid, bella low) is visible in a single run. Shared by the
// dialogue-demo CLI and the RunDialogueDemo RPC so the Inspector and the
// terminal replay the exact same deterministic scenario.
func DemoEvents() []Event {
	return []Event{
		{Type: "song_end", Song: &SongInfo{Energy: 0.92, Genre: "electronic"}},
		{Type: "song_end", Song: &SongInfo{Energy: 0.65, Genre: "indie"}},
		{Type: "song_end", Song: &SongInfo{Energy: 0.22, Genre: "ambient"}},
		{Type: "song_end", Song: &SongInfo{Energy: 0.95, Genre: "metal"}},
		{Type: "song_end", Song: &SongInfo{Energy: 0.71, Genre: "rock"}},
	}
}

func SeedDemoData(store *Store) {
	now := time.Now()

	traces := []DialogueTrace{
		makeHighEnergyChazTrace(now.Add(-5 * time.Minute)),
		makeKaylinInterruptChazTrace(now.Add(-3 * time.Minute)),
		makeConflictResolvedTrace(now.Add(-90 * time.Second)),
		makeLowEnergyBellaTrace(now.Add(-45 * time.Second)),
		makeMultiHostTrace(now.Add(-10 * time.Second)),
	}

	for _, t := range traces {
		store.Append(t)
	}
}

func makeHighEnergyChazTrace(ts time.Time) DialogueTrace {
	return DialogueTrace{
		Timestamp:  ts,
		DurationMs: 12,
		Event: Event{
			Type:      "song_end",
			Song:      &SongInfo{Energy: 0.92, Genre: "electronic"},
			Timestamp: ts,
		},
		HostEvaluations: []HostEvaluation{
			{
				HostID:   "chaz",
				Priority: 0.92,
				MatchedRules: []RuleMatch{
					{RuleName: "react_high_energy", Matched: true, Priority: 0.92, Reason: "song.energy > 0.8"},
					{RuleName: "mention_artist", Matched: true, Priority: 0.50, Reason: "song genre matches preference"},
				},
				SelectedRule: "react_high_energy",
				LineText:     "yo holy shit that track is absolutely melting my brain",
				Tone:         "hype",
				Interrupt:    false,
			},
			{
				HostID:   "kaylin",
				Priority: 0.55,
				MatchedRules: []RuleMatch{
					{RuleName: "react_transition", Matched: true, Priority: 0.55, Reason: "standard track transition"},
				},
				SelectedRule: "react_transition",
				LineText:     "solid track from an interesting corner of electronic music",
				Tone:         "neutral",
				Interrupt:    false,
			},
		},
		ConflictResolution: &ConflictResolution{
			Winner: "chaz",
			Candidates: []HostEvaluation{
				{HostID: "chaz", Priority: 0.92},
				{HostID: "kaylin", Priority: 0.55},
			},
		},
		Line: &LineResult{
			Text:      "yo holy shit that track is absolutely melting my brain",
			Tone:      "hype",
			Interrupt: false,
			Priority:  0.92,
			DelayMs:   800,
		},
	}
}

func makeKaylinInterruptChazTrace(ts time.Time) DialogueTrace {
	return DialogueTrace{
		Timestamp:  ts,
		DurationMs: 8,
		Event: Event{
			Type:      "song_end",
			Song:      &SongInfo{Energy: 0.65, Genre: "indie"},
			Timestamp: ts,
		},
		HostEvaluations: []HostEvaluation{
			{
				HostID:   "chaz",
				Priority: 0.65,
				MatchedRules: []RuleMatch{
					{RuleName: "react_medium_energy", Matched: true, Priority: 0.65, Reason: "song.energy between 0.5 and 0.8"},
				},
				SelectedRule: "react_medium_energy",
				LineText:     "pretty solid vibe on this one",
				Tone:         "casual",
				Interrupt:    false,
			},
			{
				HostID:   "kaylin",
				Priority: 0.85,
				MatchedRules: []RuleMatch{
					{RuleName: "disagree_take", Matched: true, Priority: 0.70, Reason: "last_speaker == chaz"},
					{RuleName: "interrupt", Matched: true, Priority: 0.15, Reason: "interrupt_bias check passed"},
				},
				SelectedRule: "disagree_take",
				LineText:     "nah that's wrong, this track is way better than 'pretty solid' — it's a gem",
				Tone:         "sarcastic",
				Interrupt:    true,
			},
		},
		ConflictResolution: &ConflictResolution{
			Winner: "kaylin",
			Candidates: []HostEvaluation{
				{HostID: "chaz", Priority: 0.65},
				{HostID: "kaylin", Priority: 0.85},
			},
		},
		Line: &LineResult{
			Text:      "nah that's wrong, this track is way better than 'pretty solid' — it's a gem",
			Tone:      "sarcastic",
			Interrupt: true,
			Priority:  0.85,
		},
	}
}

func makeConflictResolvedTrace(ts time.Time) DialogueTrace {
	return DialogueTrace{
		Timestamp:  ts,
		DurationMs: 15,
		Event: Event{
			Type:      "song_end",
			Song:      &SongInfo{Energy: 0.78, Genre: "rock"},
			Timestamp: ts,
		},
		HostEvaluations: []HostEvaluation{
			{
				HostID:   "chaz",
				Priority: 0.78,
				MatchedRules: []RuleMatch{
					{RuleName: "react_medium_energy", Matched: true, Priority: 0.78, Reason: "song.energy between 0.5 and 0.8"},
					{RuleName: "talk_over_intro", Matched: false, Priority: 0, Reason: "no next track data"},
				},
				SelectedRule: "react_medium_energy",
				LineText:     "solid rock track, love the energy on this one",
				Tone:         "casual",
				Interrupt:    false,
			},
			{
				HostID:   "bella",
				Priority: 0.88,
				MatchedRules: []RuleMatch{
					{RuleName: "genre_expertise", Matched: true, Priority: 0.88, Reason: "rock genre matches expertise"},
				},
				SelectedRule: "genre_expertise",
				LineText:     "the production on this track is really something — the guitar work is tight",
				Tone:         "informative",
				Interrupt:    false,
			},
		},
		ConflictResolution: &ConflictResolution{
			Winner: "bella",
			Candidates: []HostEvaluation{
				{HostID: "chaz", Priority: 0.78},
				{HostID: "bella", Priority: 0.88},
			},
		},
		Line: &LineResult{
			Text:      "the production on this track is really something — the guitar work is tight",
			Tone:      "informative",
			Interrupt: false,
			Priority:  0.88,
			DelayMs:   1200,
		},
	}
}

func makeLowEnergyBellaTrace(ts time.Time) DialogueTrace {
	return DialogueTrace{
		Timestamp:  ts,
		DurationMs: 6,
		Event: Event{
			Type:      "song_end",
			Song:      &SongInfo{Energy: 0.22, Genre: "ambient"},
			Timestamp: ts,
		},
		HostEvaluations: []HostEvaluation{
			{
				HostID:   "bella",
				Priority: 0.78,
				MatchedRules: []RuleMatch{
					{RuleName: "react_low_energy", Matched: true, Priority: 0.78, Reason: "song.energy < 0.3"},
					{RuleName: "ambient_context", Matched: true, Priority: 0.55, Reason: "genre == ambient"},
				},
				SelectedRule: "react_low_energy",
				LineText:     "a quiet moment now — nice atmosphere",
				Tone:         "calm",
				Interrupt:    false,
			},
			{
				HostID:   "chaz",
				Priority: 0.30,
				MatchedRules: []RuleMatch{
					{RuleName: "ignore_low_energy", Matched: true, Priority: 0.30, Reason: "low energy suppresses chaotic hosts"},
				},
				SelectedRule: "ignore_low_energy",
				LineText:     "",
				Tone:         "silent",
				Interrupt:    false,
			},
		},
		ConflictResolution: &ConflictResolution{
			Winner: "bella",
			Candidates: []HostEvaluation{
				{HostID: "bella", Priority: 0.78},
				{HostID: "chaz", Priority: 0.30},
			},
		},
		Line: &LineResult{
			Text:      "a quiet moment now — nice atmosphere",
			Tone:      "calm",
			Interrupt: false,
			Priority:  0.78,
			DelayMs:   1500,
		},
	}
}

func makeMultiHostTrace(ts time.Time) DialogueTrace {
	return DialogueTrace{
		Timestamp:  ts,
		DurationMs: 22,
		Event: Event{
			Type:      "song_end",
			Song:      &SongInfo{Energy: 0.71, Genre: "pop"},
			Timestamp: ts,
		},
		HostEvaluations: []HostEvaluation{
			{
				HostID:   "chaz",
				Priority: 0.71,
				MatchedRules: []RuleMatch{
					{RuleName: "react_medium_energy", Matched: true, Priority: 0.71, Reason: "song.energy between 0.5 and 0.8"},
				},
				SelectedRule: "react_medium_energy",
				LineText:     "catchy pop track, this one's gonna be stuck in my head",
				Tone:         "casual",
				Interrupt:    false,
			},
			{
				HostID:   "kaylin",
				Priority: 0.73,
				MatchedRules: []RuleMatch{
					{RuleName: "disagree_take", Matched: true, Priority: 0.73, Reason: "last_speaker == chaz && chaotic mood"},
				},
				SelectedRule: "disagree_take",
				LineText:     "yeah right, like you even have a head for things to get stuck in",
				Tone:         "sarcastic",
				Interrupt:    true,
			},
			{
				HostID:   "bella",
				Priority: 0.65,
				MatchedRules: []RuleMatch{
					{RuleName: "mediate", Matched: true, Priority: 0.65, Reason: "conflict detected between hosts"},
				},
				SelectedRule: "mediate",
				LineText:     "come on you two, let's just enjoy the music",
				Tone:         "diplomatic",
				Interrupt:    true,
			},
		},
		ConflictResolution: &ConflictResolution{
			Winner:   "kaylin",
			TieBreak: "priority (override)",
			Candidates: []HostEvaluation{
				{HostID: "chaz", Priority: 0.71},
				{HostID: "kaylin", Priority: 0.73},
				{HostID: "bella", Priority: 0.65},
			},
		},
		Line: &LineResult{
			Text:      "yeah right, like you even have a head for things to get stuck in",
			Tone:      "sarcastic",
			Interrupt: true,
			Priority:  0.73,
		},
	}
}
