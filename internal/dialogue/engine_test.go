package dialogue

import (
	"reflect"
	"testing"
)

func TestEvaluateDeterministic(t *testing.T) {
	for _, ev := range DemoEvents() {
		a := NewEngine(DefaultHosts(), nil).Evaluate(ev)
		b := NewEngine(DefaultHosts(), nil).Evaluate(ev)

		// Compare every decision output; timestamps/ID/duration are the
		// only fields allowed to differ.
		a.ID, b.ID = "", ""
		a.DurationMs, b.DurationMs = 0, 0
		a.Timestamp, b.Timestamp = b.Event.Timestamp, b.Event.Timestamp
		a.Event.Timestamp = b.Event.Timestamp

		if !reflect.DeepEqual(a, b) {
			t.Errorf("event %s: two evaluations differ:\n%+v\nvs\n%+v", eventKey(ev), a, b)
		}
	}
}

func TestDefaultTuningWinnerDistribution(t *testing.T) {
	engine := NewEngine(DefaultHosts(), nil)

	wins := map[string]bool{}
	for _, ev := range DemoEvents() {
		trace := engine.Evaluate(ev)
		if trace.ConflictResolution == nil {
			t.Fatalf("event %s: no conflict resolution", eventKey(ev))
		}
		wins[trace.ConflictResolution.Winner] = true
	}

	for _, host := range []string{"chaz", "kaylin", "bella"} {
		if !wins[host] {
			t.Errorf("host %s never wins across the demo events with default tuning", host)
		}
	}
}

func TestBellaWinsLowEnergy(t *testing.T) {
	engine := NewEngine(DefaultHosts(), nil)
	trace := engine.Evaluate(Event{
		Type: "song_end",
		Song: &SongInfo{Energy: 0.22, Genre: "ambient"},
	})

	if got := trace.ConflictResolution.Winner; got != "bella" {
		t.Errorf("low-energy track winner = %s, want bella", got)
	}
	if got := trace.Line.Tone; got != "calm" {
		t.Errorf("low-energy line tone = %s, want calm", got)
	}
}

func TestTuningShiftsWinner(t *testing.T) {
	// Doubling EgoWeight should let kaylin outbid bella even on a quiet
	// track — proves the knobs actually steer conflict resolution.
	engine := NewEngine(DefaultHosts(), nil)
	ev := Event{Type: "song_end", Song: &SongInfo{Energy: 0.22, Genre: "ambient"}}

	if got := engine.Evaluate(ev).ConflictResolution.Winner; got != "bella" {
		t.Fatalf("baseline low-energy winner = %s, want bella", got)
	}

	tuning := DefaultTuning()
	tuning.EgoWeight = 2
	engine.SetTuning(tuning)
	if got := engine.Evaluate(ev).ConflictResolution.Winner; got != "kaylin" {
		t.Errorf("with ego doubled, low-energy winner = %s, want kaylin", got)
	}
}

func TestNormalizedZeroValueFallsBack(t *testing.T) {
	if got := (Tuning{}).Normalized(); got != DefaultTuning() {
		t.Errorf("zero-value tuning normalized to %+v, want defaults", got)
	}
	clamped := (Tuning{EnergyWeight: 5, ChaosWeight: -1, EgoWeight: 1, BitterWeight: 1, CalmWeight: 1}).Normalized()
	if clamped.EnergyWeight != 2 || clamped.ChaosWeight != 0 {
		t.Errorf("clamping failed: %+v", clamped)
	}
}
