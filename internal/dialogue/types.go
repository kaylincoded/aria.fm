package dialogue

import "time"

type Event struct {
	Type      string    `json:"type"`
	Song      *SongInfo `json:"song,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

type SongInfo struct {
	Energy float64 `json:"energy"`
	Genre  string  `json:"genre"`
}

type HostTraits struct {
	Ego        float64 `json:"ego"`
	Bitterness float64 `json:"bitterness"`
	Chaos      float64 `json:"chaos"`
}

type HostRelationships struct {
	Annoyance     float64 `json:"annoyance,omitempty"`
	InterruptBias float64 `json:"interrupt_bias,omitempty"`
}

type HostState struct {
	ID            string             `json:"id"`
	Traits        HostTraits         `json:"traits"`
	Relationships HostRelationships  `json:"relationships,omitempty"`
}

type RuleMatch struct {
	RuleName string  `json:"rule_name"`
	Matched  bool    `json:"matched"`
	Priority float64 `json:"priority"`
	Reason   string  `json:"reason,omitempty"`
}

type HostEvaluation struct {
	HostID       string      `json:"host_id"`
	Priority     float64     `json:"priority"`
	MatchedRules []RuleMatch `json:"matched_rules"`
	SelectedRule string      `json:"selected_rule"`
	LineText     string      `json:"line_text,omitempty"`
	Tone         string      `json:"tone,omitempty"`
	Interrupt    bool        `json:"interrupt"`
}

type ConflictResolution struct {
	Winner     string           `json:"winner"`
	Candidates []HostEvaluation `json:"candidates"`
	TieBreak   string           `json:"tie_break,omitempty"`
}

type LineResult struct {
	Text      string  `json:"text"`
	Tone      string  `json:"tone"`
	Interrupt bool    `json:"interrupt"`
	Priority  float64 `json:"priority"`
	DelayMs   int     `json:"delay_ms,omitempty"`
}

type DialogueTrace struct {
	ID                 string              `json:"id"`
	Timestamp          time.Time           `json:"timestamp"`
	Event              Event               `json:"event"`
	HostEvaluations    []HostEvaluation    `json:"host_evaluations"`
	ConflictResolution *ConflictResolution `json:"conflict_resolution,omitempty"`
	Line               *LineResult         `json:"line,omitempty"`
	DurationMs         int64               `json:"duration_ms"`
}

type TraceSummary struct {
	ID             string    `json:"id"`
	Timestamp      time.Time `json:"timestamp"`
	EventType      string    `json:"event_type"`
	HostCount      int       `json:"host_count"`
	Winner         string    `json:"winner,omitempty"`
	LinePreview    string    `json:"line_preview,omitempty"`
	DurationMs     int64     `json:"duration_ms"`
}
