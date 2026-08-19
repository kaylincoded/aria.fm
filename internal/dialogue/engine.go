package dialogue

import (
	"fmt"
	"hash/fnv"
	"math"
	"sync"
	"time"
)

// Engine evaluates playback events against each host's personality rules
// and resolves which host speaks. Every decision output (winner, line,
// tone, interrupt, delay) is a pure function of the event content, the
// host roster, and the current Tuning — same input, same output. The
// only non-deterministic fields on a trace are timestamps and the trace
// ID (aria.fm-k46j).
type Engine struct {
	Hosts []HostState
	Store *Store

	mu     sync.RWMutex
	tuning Tuning
}

func NewEngine(hosts []HostState, store *Store) *Engine {
	return &Engine{
		Hosts:  hosts,
		Store:  store,
		tuning: DefaultTuning(),
	}
}

// Tuning returns the active tuning.
func (e *Engine) Tuning() Tuning {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.tuning
}

// SetTuning installs t (normalized) as the active tuning.
func (e *Engine) SetTuning(t Tuning) {
	e.mu.Lock()
	e.tuning = t.Normalized()
	e.mu.Unlock()
}

func (e *Engine) Evaluate(event Event) DialogueTrace {
	start := time.Now()
	event.Timestamp = start
	tuning := e.Tuning()

	evaluations := make([]HostEvaluation, 0, len(e.Hosts))
	for _, host := range e.Hosts {
		eval := evaluateHost(host, event, tuning)
		evaluations = append(evaluations, eval)
	}

	resolution := resolveConflict(evaluations, event)

	line := &LineResult{}
	if resolution.Winner != "" {
		for _, ev := range evaluations {
			if ev.HostID == resolution.Winner {
				line = &LineResult{
					Text:      ev.LineText,
					Tone:      ev.Tone,
					Interrupt: ev.Interrupt,
					Priority:  ev.Priority,
					DelayMs:   calcDelay(ev, event),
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

func evaluateHost(host HostState, event Event, tuning Tuning) HostEvaluation {
	var matchedRules []RuleMatch
	selectedRule := ""
	highestPriority := 0.0

	pairs := rulesForHost(host, event, tuning)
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

	line := pickLine(selectedRule, event)
	tone := toneFor(selectedRule)
	interrupt := shouldInterrupt(host, event)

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

func rulesForHost(host HostState, event Event, t Tuning) []rulePair {
	energy := 0.0
	if event.Song != nil {
		energy = event.Song.Energy
	}

	base := []rulePair{
		{
			name:     "energy_response",
			priority: energy * t.EnergyWeight,
			check:    nil,
			reason:   func(ev Event, _ HostState) string { return energyReason(energy) },
		},
		{
			name:     "genre_preference",
			priority: 0.0,
			check:    func(_ Event, _ HostState) bool { return false },
			reason:   func(_ Event, _ HostState) string { return "genre check" },
		},
	}

	if host.Traits.Chaos > 0.5 && energy > 0.8 {
		base = append(base, rulePair{
			name:     "chaos_amplify",
			priority: (0.8 + host.Traits.Chaos*0.2) * t.ChaosWeight,
			check:    nil,
			reason:   func(_ Event, h HostState) string { return "chaotic host amplifies high energy" },
		})
	}

	if host.Traits.Ego > 0.6 {
		// Scaled by track energy so ego fades on quiet tracks instead of
		// flatly outbidding every calm host (aria.fm-k46j).
		base = append(base, rulePair{
			name:     "ego_takeover",
			priority: (0.5 + host.Traits.Ego*0.5) * (0.5 + 0.6*energy) * t.EgoWeight,
			check:    nil,
			reason:   func(_ Event, h HostState) string { return "ego-driven response, scaled by energy" },
		})
	}

	if host.Traits.Bitterness > 0.7 {
		base = append(base, rulePair{
			name:     "bitter_comment",
			priority: (0.4 + host.Traits.Bitterness*0.4) * t.BitterWeight,
			check:    nil,
			reason:   func(_ Event, h HostState) string { return "bitterness color commentary" },
		})
	}

	if energy < 0.3 {
		base = append(base, rulePair{
			name:     "low_energy_response",
			priority: (0.3 + (1-host.Traits.Chaos)*0.5) * t.CalmWeight,
			check:    nil,
			reason:   func(_ Event, _ HostState) string { return "quiet moment response" },
		})
	}

	return base
}

func resolveConflict(evaluations []HostEvaluation, event Event) ConflictResolution {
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
		idx := int(hash01("tiebreak", eventKey(event)) * float64(len(ties)))
		result.Winner = ties[idx].HostID
		result.TieBreak = "deterministic-hash"
	} else {
		result.Winner = best.HostID
	}

	return result
}

// shouldInterrupt keeps the original interrupt rates (chaotic hosts ~40%,
// otherwise the host's interrupt bias) but derives the roll from the
// event+host hash instead of an RNG, so the same event always produces
// the same interrupt decision.
func shouldInterrupt(host HostState, event Event) bool {
	chance := host.Relationships.InterruptBias
	if host.Traits.Chaos > 0.7 && chance < 0.4 {
		chance = 0.4
	}
	return chance > 0 && hash01("interrupt", eventKey(event), host.ID) < chance
}

func calcDelay(eval HostEvaluation, event Event) int {
	base := 800
	if eval.Interrupt {
		base = 200
	}
	jitter := int(hash01("delay", eventKey(event), eval.HostID) * 400)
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

func pickLine(rule string, event Event) string {
	if event.Song == nil {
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
		return l[int(hash01("line", rule, eventKey(event))*float64(len(l)))]
	}

	return "interesting track"
}

// eventKey is the stable identity of an event's content, fed into every
// deterministic hash. Timestamps are deliberately excluded.
func eventKey(event Event) string {
	if event.Song == nil {
		return event.Type
	}
	return fmt.Sprintf("%s|%s|%.3f", event.Type, event.Song.Genre, event.Song.Energy)
}

// hash01 maps its inputs to a stable float in [0, 1) via FNV-1a.
func hash01(parts ...string) float64 {
	h := fnv.New64a()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return float64(h.Sum64()%1_000_000) / 1_000_000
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
