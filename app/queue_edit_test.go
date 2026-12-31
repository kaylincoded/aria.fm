package app

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"aria.fm/pkg/types"
)

// Queue editing (aria.fm-0hrx.9), against the fake player.

// editApp is an App whose own player is playing, with a, b and c queued.
func editApp(t *testing.T) (*App, *fakePlayer, *fakeAPI) {
	return editAppAs(t, func(p player) player { return p })
}

// editAppAs is editApp with its player as wrap makes it.
func editAppAs(t *testing.T, wrap func(player) player) (*App, *fakePlayer, *fakeAPI) {
	t.Helper()
	a, api := queueApp(t)
	p := &fakePlayer{canEdit: true, queue: []queuedTrack{
		{ID: "q1", URI: track("a").URI}, {ID: "q2", URI: track("b").URI}, {ID: "q3", URI: track("c").URI},
	}}
	a.librespot = wrap(p)
	a.ariaDeviceID = "here"
	a.lastState = &types.PlaybackState{Device: types.Device{ID: "here", Name: "aria.fm"}}
	return a, p, api
}

func heldURIs(p *fakePlayer) []string {
	q, _ := heldQueue(p)
	out := make([]string, len(q))
	for i, t := range q {
		out[i] = strings.TrimPrefix(t.URI, track("").URI)
	}
	return out
}

func TestTheQueueIsEditedOnlyWhereThisComputerPlays(t *testing.T) {
	a, p, _ := editApp(t)
	if got, note := a.queueEditState(); got == nil || note != "" {
		t.Fatalf("this computer playing: editable %v, note %q", got != nil, note)
	}

	a.lastState.Device = types.Device{ID: "phone", Name: "Pixel"}
	if got, note := a.queueEditState(); got != nil || note != "Playing on Pixel. Change the queue there." {
		t.Errorf("another device playing: editable %v, note %q", got != nil, note)
	}
	a.lastState.Device = types.Device{ID: "here"}
	a.remote = &types.Device{ID: "spk", Name: "Kitchen"}
	if got, note := a.queueEditState(); got != nil || note != "Playing on Kitchen. Change the queue there." {
		t.Errorf("remote of a speaker: editable %v, note %q", got != nil, note)
	}
	a.remote = nil

	solo, _, _ := editAppAs(t, func(p player) player { return &engine{player: p, solo: &fakeSolo{}} })
	if got, note := solo.queueEditState(); got != nil || note != "The queue can't be changed while Soloist plays." {
		t.Errorf("Soloist playing: editable %v, note %q", got != nil, note)
	}

	// Nothing to say: nothing plays, or the build cannot edit at all, which
	// is every listener on a cdylib older than queue editing.
	a.lastState = nil
	if got, note := a.queueEditState(); got != nil || note != "" {
		t.Errorf("nothing playing: editable %v, note %q", got != nil, note)
	}
	a.lastState = &types.PlaybackState{Device: types.Device{ID: "here"}}
	p.canEdit = false
	if got, note := a.queueEditState(); got != nil || note != "" {
		t.Errorf("an old build: editable %v, note %q", got != nil, note)
	}
}

func TestEditQueueRemovesMovesClearsAndPutsBack(t *testing.T) {
	a, p, _ := editApp(t)

	if err := a.EditQueue([]string{"q1", "q3"}); err != nil {
		t.Fatal(err)
	}
	if got := heldURIs(p); !reflect.DeepEqual(got, []string{"a", "c"}) {
		t.Fatalf("after removing b: %v", got)
	}
	// Undo: b by its URI, the others by their ids.
	if err := a.EditQueue([]string{"q1", track("b").URI, "q3"}); err != nil {
		t.Fatal(err)
	}
	if got := heldURIs(p); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Fatalf("after the undo: %v", got)
	}
	q, _ := heldQueue(p)
	if err := a.EditQueue([]string{q[2].ID, q[0].ID, q[1].ID}); err != nil {
		t.Fatal(err)
	}
	if got := heldURIs(p); !reflect.DeepEqual(got, []string{"c", "a", "b"}) {
		t.Fatalf("after moving c first: %v", got)
	}
	if err := a.EditQueue(nil); err != nil {
		t.Fatal(err)
	}
	if got := heldURIs(p); len(got) != 0 {
		t.Fatalf("after clearing: %v", got)
	}
}

// An edit the player takes and never applies is not a success: the panel
// rolls back on the error, and the listener reads it.
func TestEditQueueSaysSoWhenTheEditNeverLands(t *testing.T) {
	a, p, _ := editApp(t)
	p.ignoreEdits = true
	if err := a.EditQueue([]string{"q1"}); !errors.Is(err, errQueueNotChanged) {
		t.Fatalf("ignored edit: %v", err)
	}
	p.ignoreEdits, p.setErr = false, errors.New("refused")
	if err := a.EditQueue([]string{"q1"}); !errors.Is(err, errQueueNotChanged) {
		t.Fatalf("refused edit: %v", err)
	}
	if got := heldURIs(p); len(got) != 3 {
		t.Fatalf("a refused edit changed the queue: %v", got)
	}
}

func TestEditQueueElsewhereSaysWhereAndSendsNothing(t *testing.T) {
	a, p, _ := editApp(t)
	a.lastState.Device = types.Device{ID: "phone", Name: "Pixel"}
	err := a.EditQueue(nil)
	if err == nil || err.Error() != "Playing on Pixel. Change the queue there." {
		t.Fatalf("err %v", err)
	}
	if len(p.edits) != 0 {
		t.Fatalf("sent %v to a player that is not playing", p.edits)
	}
}

// The song at the head of an edit may start playing before the edit lands:
// the rest is still the edit.
func TestAnEditStillLandsWhenItsFirstSongStartedMeanwhile(t *testing.T) {
	held := []queuedTrack{{ID: "q2", URI: "b"}, {ID: "q3", URI: "c"}}
	if !queueShows(held, []string{"a", "b", "c"}) {
		t.Error("a played meanwhile: the rest is the edit")
	}
	if queueShows(held, []string{"c", "b"}) {
		t.Error("a different order passed")
	}
	if got := expectedQueue([]queuedTrack{{ID: "q1", URI: "x:track:a"}}, []string{"q1", "q1", "gone", "x:track:b", "x:album:c"}); !reflect.DeepEqual(got, []string{"x:track:a", "x:track:b"}) {
		t.Errorf("expected %v", got)
	}
}

// The panel lists the queue as the player holds it, not as the Web API's
// snapshot still has it a moment after an edit.
func TestTheHeldQueueIsWhatThePanelLists(t *testing.T) {
	a, b, c, x, y := track("a"), track("b"), track("c"), track("x"), track("y")
	stale := &types.Queue{CurrentlyPlaying: &types.Track{URI: "cur"}, Queue: []types.Track{a, b, c, x, y}}
	held := []queuedTrack{{ID: "q3", URI: c.URI}, {ID: "q1", URI: a.URI}, {ID: "q9", URI: track("new").URI}}
	upcoming := []string{"cur", c.URI, a.URI, track("new").URI, x.URI, y.URI, track("unnamed").URI}
	meta := func(uri string) *types.Track {
		if uri == track("new").URI {
			t := track("new")
			return &t
		}
		return nil
	}
	q := withHeldQueue(stale, held, upcoming, meta)
	if got := names(q.Queue); !reflect.DeepEqual(got, []string{"c", "a", "new", "x", "y"}) {
		t.Errorf("rows %v: b was removed, c moved first, new put back, and the list ends where the snapshot's names do", got)
	}
	if !reflect.DeepEqual(q.QueuedAt, []int{0, 1, 2}) || q.Queued != 3 || !reflect.DeepEqual(q.QueueIDs, []string{"q3", "q1", "q9"}) || !q.Editable {
		t.Errorf("queued at %v (%d), ids %v, editable %v", q.QueuedAt, q.Queued, q.QueueIDs, q.Editable)
	}
	if !reflect.DeepEqual(names(stale.Queue), []string{"a", "b", "c", "x", "y"}) {
		t.Error("the snapshot itself was changed")
	}
	// A song queued twice is two rows with their own ids; one the player
	// knows and no snapshot names is still a row, so an edit keeps it.
	held = []queuedTrack{{ID: "q1", URI: a.URI}, {ID: "q2", URI: a.URI}, {ID: "q4", URI: track("lost").URI}}
	q = withHeldQueue(stale, held, nil, func(string) *types.Track { return nil })
	if got := names(q.Queue); !reflect.DeepEqual(got, []string{"a", "a", "Unknown song", "b", "c", "x", "y"}) {
		t.Errorf("rows %v", got)
	}
}

func TestGetQueueCarriesWhetherItCanBeEdited(t *testing.T) {
	a, p, api := editApp(t)
	p.upcoming = []string{"cur", track("a").URI, track("b").URI, track("c").URI, track("d").URI}
	api.returns("GetQueue", &types.Queue{CurrentlyPlaying: &types.Track{URI: "cur"},
		Queue: []types.Track{track("a"), track("b"), track("c"), track("d")}})
	q, err := a.GetQueue()
	if err != nil {
		t.Fatal(err)
	}
	if !q.Editable || !reflect.DeepEqual(q.QueueIDs, []string{"q1", "q2", "q3"}) || q.EditNote != "" {
		t.Fatalf("editable %v, ids %v, note %q", q.Editable, q.QueueIDs, q.EditNote)
	}
	a.lastState.Device = types.Device{ID: "phone", Name: "Pixel"}
	q, err = a.GetQueue()
	if err != nil {
		t.Fatal(err)
	}
	if q.Editable || q.QueueIDs != nil || q.EditNote != "Playing on Pixel. Change the queue there." {
		t.Fatalf("elsewhere: editable %v, ids %v, note %q", q.Editable, q.QueueIDs, q.EditNote)
	}
}
