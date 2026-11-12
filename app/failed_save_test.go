package app

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"aria.fm/internal/settings"
)

// settings.Store.Update no longer keeps an edit whose write failed
// (aria.fm-i24e.21). Two callers leaned on it keeping one: the volume in
// effect was read back from the store, and SetEQ changed the sound before it
// knew the save had worked.

// savingApp is an App over a real settings store in a temp dir. block makes
// every save fail from then on, unblock lets them through again.
func savingApp(t *testing.T) (a *App, st *settings.Store, block, unblock func()) {
	t.Helper()
	st, err := settings.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a = New(nil, nil, nil, nil, nil, "", nil)
	a.cancel()
	a.settings = st
	// The name a save writes its temp file under, taken by a directory:
	// fails whoever runs the test.
	tmp := st.Path() + ".tmp"
	block = func() {
		t.Helper()
		if err := os.Mkdir(tmp, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	unblock = func() {
		t.Helper()
		if err := os.Remove(tmp); err != nil {
			t.Fatal(err)
		}
	}
	return a, st, block, unblock
}

// persistVolumeNow runs the debounced volume write in the test's own time.
func persistVolumeNow(a *App) {
	a.mu.Lock()
	if a.volumePersistTimer != nil {
		a.volumePersistTimer.Stop()
	}
	a.mu.Unlock()
	a.persistVolume()
}

// The slider, MPRIS and the next frame ask GetLocalVolume what the volume
// is. It answered from the store, so it lagged the debounce, and once a
// failed write no longer leaves its edit behind it would have answered with
// the old volume for the rest of the run while the sound stayed at the new.
func TestLocalVolumeIsTheOneInEffect(t *testing.T) {
	a, st, block, unblock := savingApp(t)
	if got := a.GetLocalVolume(); got != settings.DefaultVolumePercent {
		t.Fatalf("with nothing set this run GetLocalVolume = %d, want the stored %d", got, settings.DefaultVolumePercent)
	}

	block()
	if err := a.SetVolume(30); err != nil {
		t.Fatal(err)
	}
	if got := a.GetLocalVolume(); got != 30 {
		t.Errorf("right after SetVolume(30), GetLocalVolume = %d", got)
	}
	persistVolumeNow(a)
	if got := a.GetLocalVolume(); got != 30 {
		t.Errorf("after the save failed, GetLocalVolume = %d, want 30: the sound is still at 30", got)
	}
	if got := st.Get().Audio.VolumePercent; got != settings.DefaultVolumePercent {
		t.Errorf("the store holds volume %d after a failed save, want what the file holds", got)
	}

	unblock()
	if err := a.SetVolume(55); err != nil {
		t.Fatal(err)
	}
	persistVolumeNow(a)
	re, err := settings.NewStore(filepath.Dir(st.Path()))
	if err != nil {
		t.Fatal(err)
	}
	if got := re.Get().Audio.VolumePercent; got != 55 || a.GetLocalVolume() != 55 {
		t.Errorf("saved volume %d, GetLocalVolume %d, want 55 and 55", got, a.GetLocalVolume())
	}
}

// A stored volume is what a run starts from.
func TestLocalVolumeStartsFromTheStore(t *testing.T) {
	a, st, _, _ := savingApp(t)
	if err := st.Update(func(s *settings.Settings) { s.Audio.VolumePercent = 40 }); err != nil {
		t.Fatal(err)
	}
	if got := a.GetLocalVolume(); got != 40 {
		t.Errorf("GetLocalVolume = %d, want the stored 40", got)
	}
}

// SetEQ handed the curve to the player and then saved it. With the save
// failing it returned the error ("Couldn't save EQ") with the sound already
// changed, and the store, now rightly, still holding the old curve.
func TestFailedEQSaveChangesNothing(t *testing.T) {
	a, st, block, unblock := savingApp(t)
	var live [][]float64
	a.liveEQ = func(gains []float64) { live = append(live, append([]float64(nil), gains...)) }

	rock := []float64{4, 3, 2, 0, -1, -1, 0, 2, 3, 4}
	if err := a.SetEQ(true, "rock", rock); err != nil {
		t.Fatal(err)
	}
	if len(live) != 1 || !reflect.DeepEqual(live[0], rock) {
		t.Fatalf("the player was handed %v, want the saved curve once", live)
	}

	block()
	mine := []float64{9, 9, 9, 0, 0, 0, 0, 0, 0, 0}
	if err := a.SetEQ(true, "custom", mine); err == nil {
		t.Fatal("SetEQ reported success for a save that failed")
	}
	if len(live) != 1 {
		t.Errorf("the player was handed %v, a curve that was not saved", live[len(live)-1])
	}
	if got := st.Get().Audio.EQ; got.Preset != "rock" || !reflect.DeepEqual(got.Gains, rock) {
		t.Errorf("the store holds %+v after a failed save, want the rock curve", got)
	}

	unblock()
	if err := a.SetEQ(false, "custom", mine); err != nil {
		t.Fatal(err)
	}
	if len(live) != 2 || live[1] != nil {
		t.Errorf("switching the EQ off handed the player %v, want a bypass", live)
	}
}

// With no store at all the EQ still reaches the player: there is nothing to
// disagree with.
func TestEQWithoutAStoreStillApplies(t *testing.T) {
	a := New(nil, nil, nil, nil, nil, "", nil)
	a.cancel()
	var live [][]float64
	a.liveEQ = func(gains []float64) { live = append(live, gains) }
	if err := a.SetEQ(true, "custom", []float64{1}); err != nil {
		t.Fatal(err)
	}
	if len(live) != 1 {
		t.Errorf("the player was handed %v", live)
	}
}
