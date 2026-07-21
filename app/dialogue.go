package app

import "aria.fm/internal/dialogue"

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
