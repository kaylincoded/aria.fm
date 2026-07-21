package dialogue

import (
	"math"
	"math/rand"
	"time"
)

type Engine struct {
	Hosts  []HostState
	Store  *Store
	rng    *rand.Rand
}

func NewEngine(hosts []HostState, store *Store) *Engine {
	return &Engine{
		Hosts: hosts,
		Store: store,
		rng:   rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

func (e *Engine) Evaluate(event Event) DialogueTrace {
	start := time.Now()
	event.Timestamp = start

	evaluations := make([]HostEvaluation, 0, len(e.Hosts))
	for _, host := range e.Hosts {
		eval := e.evaluateHost(host, event)
		evaluations = append(evaluations, eval)
	}

	resolution := e.resolveConflict(evaluations)

	line := &LineResult{}
	if resolution.Winner != "" {
		for _, ev := range evaluations {
			if ev.HostID == resolution.Winner {
				line = &LineResult{
					Text:      ev.LineText,
					Tone:      ev.Tone,
					Interrupt: ev.Interrupt,
					Priority:  ev.Priority,
					DelayMs:   e.calcDelay(ev),
				}
				break
			}
		}
	}

	trace := DialogueTrace{
		Timestamp:          time.Now(),
		DurationMs:         time.Since(start).Microseconds() / 1000,
		Event:              event,
		HostEvaluations:    evaluations,
		ConflictResolution: &resolution,
		Line:               line,
	}

	if e.Store != nil {
		trace.ID = e.Store.Append(trace)
	}

	return trace
}

func (e *Engine) evaluateHost(host HostState, event Event) HostEvaluation {
	var matchedRules []RuleMatch
	selectedRule := ""
	highestPriority := 0.0

	pairs := e.rulesForHost(host, event)
	for _, pair := range pairs {
		matched := true
		if pair.check != nil {
			matched = pair.check(event, host)
		}
		ruleMatch := RuleMatch{
			RuleName: pair.name,
			Matched:  matched,
			Priority: pair.priority,
			Reason:   pair.reason(event, host),
		}
		matchedRules = append(matchedRules, ruleMatch)
		if matched && ruleMatch.Priority > highestPriority {
			highestPriority = ruleMatch.Priority
			selectedRule = ruleMatch.RuleName
		}
	}

	line := pickLine(selectedRule, event.Song)
	tone := toneFor(selectedRule)
	interrupt := e.shouldInterrupt(host, selectedRule, event)

	return HostEvaluation{
		HostID:       host.ID,
		Priority:     highestPriority,
		MatchedRules: matchedRules,
		SelectedRule: selectedRule,
		LineText:     line,
		Tone:         tone,
		Interrupt:    interrupt,
	}
}

type rulePair struct {
	name     string
	priority float64
	check    func(Event, HostState) bool
	reason   func(Event, HostState) string
}

func (e *Engine) rulesForHost(host HostState, event Event) []rulePair {
	base := []rulePair{
		{
			name:     "energy_response",
			priority: event.Song.Energy,
			check:    nil,
			reason:   func(ev Event, _ HostState) string { return energyReason(ev.Song.Energy) },
		},
		{
			name:     "genre_preference",
			priority: 0.0,
			check:    func(_ Event, _ HostState) bool { return false },
			reason:   func(_ Event, _ HostState) string { return "genre check" },
		},
	}

	if host.Traits.Chaos > 0.5 && event.Song.Energy > 0.8 {
		base = append(base, rulePair{
			name:     "chaos_amplify",
			priority: 0.8 + host.Traits.Chaos*0.2,
			check:    nil,
			reason:   func(_ Event, h HostState) string { return "chaotic host amplifies high energy" },
		})
	}

	if host.Traits.Ego > 0.6 {
		base = append(base, rulePair{
			name:     "ego_takeover",
			priority: 0.5 + host.Traits.Ego*0.5,
			check:    nil,
			reason:   func(_ Event, h HostState) string { return "ego-driven response" },
		})
	}

	if host.Traits.Bitterness > 0.7 {
		base = append(base, rulePair{
			name:     "bitter_comment",
			priority: 0.4 + host.Traits.Bitterness*0.4,
			check:    nil,
			reason:   func(_ Event, h HostState) string { return "bitterness color commentary" },
		})
	}

	if event.Song.Energy < 0.3 {
		base = append(base, rulePair{
			name:     "low_energy_response",
			priority: 0.3 + (1-host.Traits.Chaos)*0.5,
			check:    nil,
			reason:   func(_ Event, _ HostState) string { return "quiet moment response" },
		})
	}

	return base
}

func (e *Engine) resolveConflict(evaluations []HostEvaluation) ConflictResolution {
	if len(evaluations) == 0 {
		return ConflictResolution{}
	}

	candidates := make([]HostEvaluation, len(evaluations))
	copy(candidates, evaluations)

	best := candidates[0]
	for _, c := range candidates[1:] {
		if c.Priority > best.Priority {
			best = c
		}
	}

	ties := []HostEvaluation{}
	for _, c := range candidates {
		if math.Abs(c.Priority-best.Priority) < 0.001 {
			ties = append(ties, c)
		}
	}

	result := ConflictResolution{
		Candidates: candidates,
	}

	if len(ties) > 1 {
		idx := e.rng.Intn(len(ties))
		result.Winner = ties[idx].HostID
		result.TieBreak = "random"
	} else {
		result.Winner = best.HostID
	}

	return result
}

func (e *Engine) shouldInterrupt(host HostState, rule string, event Event) bool {
	if host.Traits.Chaos > 0.7 && e.rng.Float64() < 0.4 {
		return true
	}
	if host.Relationships.InterruptBias > 0.0 && e.rng.Float64() < host.Relationships.InterruptBias {
		return true
	}
	return false
}

func (e *Engine) calcDelay(eval HostEvaluation) int {
	base := 800
	if eval.Interrupt {
		base = 200
	}
	jitter := e.rng.Intn(400)
	return base + jitter
}

func energyReason(energy float64) string {
	switch {
	case energy > 0.8:
		return "high energy track"
	case energy > 0.5:
		return "medium energy track"
	default:
		return "low energy track"
	}
}

func pickLine(rule string, song *SongInfo) string {
	if song == nil {
		return ""
	}

	lines := map[string][]string{
		"energy_response": {
			"this track is something else",
			"love the energy on this one",
			"really feeling this track",
		},
		"chaos_amplify": {
			"this track is absolutely melting my brain",
			"this goes so hard i can't even",
			"turn it up, this is insane",
		},
		"ego_takeover": {
			"this is exactly why my taste is superior",
			"this one's got my stamp of approval",
			"finally, something worth listening to",
		},
		"bitter_comment": {
			"i guess this is what passes for music these days",
			"it's fine i suppose, if you're into that sort of thing",
			"they used to make better tracks than this",
		},
		"low_energy_response": {
			"a quiet moment now — nice atmosphere",
			"time to just breathe for a sec",
			"this is the calm before whatever's next",
		},
	}

	if l, ok := lines[rule]; ok {
		return l[rand.Intn(len(l))]
	}

	return "interesting track"
}

func toneFor(rule string) string {
	switch rule {
	case "chaos_amplify":
		return "hype"
	case "ego_takeover":
		return "smug"
	case "bitter_comment":
		return "sarcastic"
	case "low_energy_response":
		return "calm"
	default:
		return "neutral"
	}
}

func DefaultHosts() []HostState {
	return []HostState{
		{
			ID: "chaz",
			Traits: HostTraits{
				Ego:        0.3,
				Bitterness: 0.2,
				Chaos:      0.9,
			},
			Relationships: HostRelationships{
				Annoyance:     0.1,
				InterruptBias: 0.3,
			},
		},
		{
			ID: "kaylin",
			Traits: HostTraits{
				Ego:        0.7,
				Bitterness: 0.6,
				Chaos:      0.4,
			},
			Relationships: HostRelationships{
				Annoyance:     0.5,
				InterruptBias: 0.2,
			},
		},
		{
			ID: "bella",
			Traits: HostTraits{
				Ego:        0.2,
				Bitterness: 0.1,
				Chaos:      0.2,
			},
			Relationships: HostRelationships{
				Annoyance:     0.3,
				InterruptBias: 0.0,
			},
		},
	}
}
