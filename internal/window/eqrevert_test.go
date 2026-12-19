package window

import (
	"slices"
	"testing"
	"time"
)

// A failed EQ save puts the faders, the preset and the switch back to what
// is stored, as every other Preferences control does on its failure
// (prefsSave). SetEQ changes nothing when its save fails (aria.fm-i24e.24),
// so the faders showed a curve neither playing nor saved until Preferences
// was reopened (aria.fm-i24e.33).
func TestFailedEQSaveRevertsTheFaders(t *testing.T) {
	s, tt, calls := eqOnPlayback(t)
	p := s.prefs()
	stored := s.b.GetSettings().Audio.EQ
	s.b.(*fixture).failSet = true
	pickRock(t, tt, calls)
	if p.settings.Audio.EQ.Preset != "rock" || slices.Equal(p.gains, stored.Gains) {
		t.Fatalf("setup: Rock didn't show: preset %q, gains %v", p.settings.Audio.EQ.Preset, p.gains)
	}
	tt.Advance(300 * time.Millisecond)
	if !settleUntil(tt, func() bool { return tt.HasText("Couldn't save EQ: nope") }) {
		t.Fatalf("no toast for the failed save: %q", tt.Texts())
	}
	if got := eqCalls(calls); len(got) != 1 || got[0] != "set-eq:rock" {
		t.Errorf("the save called %q", got)
	}
	if got := p.settings.Audio.EQ; got.Preset != stored.Preset || got.Enabled != stored.Enabled || !slices.Equal(got.Gains, stored.Gains) {
		t.Errorf("after the failed save the EQ reads %+v; what is stored is %+v", got, stored)
	}
	if !slices.Equal(p.gains, stored.Gains) {
		t.Errorf("after the failed save the faders show %v; what is stored is %v", p.gains, stored.Gains)
	}
	if tt.HasText("Rock") {
		t.Errorf("the preset list still shows Rock: %q", tt.Texts())
	}
}

// A change made while a failing save is out is the user's newest word: the
// failure doesn't put the older curve back over it.
func TestFailedEQSaveDoesNotRevertANewerChange(t *testing.T) {
	s, tt, calls := eqOnPlayback(t)
	p := s.prefs()
	f := s.b.(*fixture)
	f.failSet = true
	f.holdEQ = make(chan struct{})
	pickRock(t, tt, calls)
	tt.Advance(300 * time.Millisecond)
	settle(tt)
	// The failing save is out; a fader moves meanwhile (commitEQ's
	// effect, its own save still inside the debounce).
	p.gains[0] = 6
	p.settings.Audio.EQ.Preset = "custom"
	p.settings.Audio.EQ.Gains = append([]float64(nil), p.gains...)
	p.eqDue = clockNow(s, tt).Add(250 * time.Millisecond)
	openGate(f.holdEQ)
	if !settleUntil(tt, func() bool { return tt.HasText("Couldn't save EQ: nope") }) {
		t.Fatalf("no toast for the failed save: %q", tt.Texts())
	}
	if p.gains[0] != 6 || p.settings.Audio.EQ.Preset != "custom" {
		t.Errorf("the failure put the older curve back over a newer change: preset %q, gains %v", p.settings.Audio.EQ.Preset, p.gains)
	}
}
