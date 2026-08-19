package app

import (
	"aria.fm/internal/dialogue"
	"aria.fm/internal/settings"
)

func (a *App) GetDialogueTraces() []dialogue.TraceSummary {
	if a.dialogueStore == nil {
		return nil
	}
	return a.dialogueStore.RecentSummaries()
}

func (a *App) GetDialogueTrace(id string) (dialogue.DialogueTrace, error) {
	if a.dialogueStore == nil {
		return dialogue.DialogueTrace{}, nil
	}
	return a.dialogueStore.Get(id)
}

// GetDialogueTuning returns the engine's active rule-weight tuning.
func (a *App) GetDialogueTuning() dialogue.Tuning {
	if a.dialogueEngine == nil {
		return dialogue.DefaultTuning()
	}
	return a.dialogueEngine.Tuning()
}

// SetDialogueTuning applies t to the engine (clamped to [0,2] per
// weight; the all-zero payload falls back to defaults), persists it to
// settings.json, and returns the tuning as applied so the UI can
// reflect the clamped values.
func (a *App) SetDialogueTuning(t dialogue.Tuning) (dialogue.Tuning, error) {
	if a.dialogueEngine == nil {
		return dialogue.DefaultTuning(), nil
	}
	a.dialogueEngine.SetTuning(t)
	applied := a.dialogueEngine.Tuning()
	if a.settings != nil {
		if err := a.settings.Update(func(s *settings.Settings) {
			s.Dialogue = settingsFromTuning(applied)
		}); err != nil {
			return applied, err
		}
	}
	return applied, nil
}

// RunDialogueDemo replays the canonical demo events through the engine
// with the current tuning. Traces land in the store and are emitted as
// dialogue:trace events; the full summary list is returned so the
// Inspector can refresh in one call.
func (a *App) RunDialogueDemo() []dialogue.TraceSummary {
	if a.dialogueEngine == nil || a.dialogueStore == nil {
		return nil
	}
	for _, ev := range dialogue.DemoEvents() {
		trace := a.dialogueEngine.Evaluate(ev)
		a.emitEvent("dialogue:trace", summaryOf(trace))
	}
	return a.dialogueStore.RecentSummaries()
}

func summaryOf(t dialogue.DialogueTrace) dialogue.TraceSummary {
	preview := ""
	if t.Line != nil {
		preview = t.Line.Text
	}
	winner := ""
	if t.ConflictResolution != nil {
		winner = t.ConflictResolution.Winner
	}
	return dialogue.TraceSummary{
		ID:          t.ID,
		Timestamp:   t.Timestamp,
		EventType:   t.Event.Type,
		HostCount:   len(t.HostEvaluations),
		Winner:      winner,
		LinePreview: preview,
		DurationMs:  t.DurationMs,
	}
}

func tuningFromSettings(d settings.DialogueSettings) dialogue.Tuning {
	return dialogue.Tuning{
		EnergyWeight: d.EnergyWeight,
		ChaosWeight:  d.ChaosWeight,
		EgoWeight:    d.EgoWeight,
		BitterWeight: d.BitterWeight,
		CalmWeight:   d.CalmWeight,
	}
}

func settingsFromTuning(t dialogue.Tuning) settings.DialogueSettings {
	return settings.DialogueSettings{
		EnergyWeight: t.EnergyWeight,
		ChaosWeight:  t.ChaosWeight,
		EgoWeight:    t.EgoWeight,
		BitterWeight: t.BitterWeight,
		CalmWeight:   t.CalmWeight,
	}
}
