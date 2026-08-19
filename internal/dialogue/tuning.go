package dialogue

// Tuning holds the rule-family weight multipliers that shape which host
// wins an event (aria.fm-k46j). Each weight scales the priority of one
// rule family: 1.0 is neutral, 0 mutes the family, 2 doubles its pull.
// With defaults the intended distribution is chaz on high-energy tracks
// (chaos_amplify), kaylin on mid-energy (ego_takeover), bella on quiet
// ones (low_energy_response).
type Tuning struct {
	EnergyWeight float64 `json:"energy_weight"`
	ChaosWeight  float64 `json:"chaos_weight"`
	EgoWeight    float64 `json:"ego_weight"`
	BitterWeight float64 `json:"bitter_weight"`
	CalmWeight   float64 `json:"calm_weight"`
}

// DefaultTuning returns the neutral tuning (all weights 1.0).
func DefaultTuning() Tuning {
	return Tuning{
		EnergyWeight: 1,
		ChaosWeight:  1,
		EgoWeight:    1,
		BitterWeight: 1,
		CalmWeight:   1,
	}
}

// Normalized returns a copy with every weight clamped to [0, 2]. The
// zero value (all fields 0 — e.g. decoded from a payload that predates
// the tuning schema) normalizes to DefaultTuning: muting every rule at
// once is never a useful configuration, silently going mute is a bug.
func (t Tuning) Normalized() Tuning {
	if t == (Tuning{}) {
		return DefaultTuning()
	}
	clamp := func(v float64) float64 {
		if v < 0 {
			return 0
		}
		if v > 2 {
			return 2
		}
		return v
	}
	return Tuning{
		EnergyWeight: clamp(t.EnergyWeight),
		ChaosWeight:  clamp(t.ChaosWeight),
		EgoWeight:    clamp(t.EgoWeight),
		BitterWeight: clamp(t.BitterWeight),
		CalmWeight:   clamp(t.CalmWeight),
	}
}
