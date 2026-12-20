package window

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A track list is one Tab stop, its rows moved among with the arrows
// (aria.fm-q8sq). The list chooses its rows (ui.List's Select): Up, Down,
// Home, End and the page keys choose a row and scroll it in, Enter plays
// it, Shift+F10 and the Menu key open its menu, and a ring in the focus
// color shows the row the keys are on while they are. A screen reader
// reads a list box, each track an option named for its song.
//
// Nothing inside a row is a stop of Tab: the row, its title, album and
// artist links, the heart and add-to-queue are the pointer's. The keyboard
// reaches what they do through the row's menu, which goes to the album and
// each artist, likes and queues (aria.fm-2eep). A press anywhere in a row
// gives the list the focus and chooses the row, as a press on it plays it.
//
// A list's other rows, a page's header among them, are no choice: the
// keys pass over them, and a control inside one stays a Tab stop of its
// own.

// The lists' names, read by a screen reader.
const (
	libraryListLabel = "Liked Songs"
	queueListLabel   = "Songs in the queue"
	albumListLabel   = "Album tracks"
	playlistLabel    = "Playlist tracks"
	stationListLabel = "Station tracks"
	searchListLabel  = "Songs found"
)

// trackOptions is a track list's hold on its rows' choice.
type trackOptions struct {
	sel  *ui.Signal[string]
	list ui.Element
	// rows are the rows the list has made, by key: what Enter and the
	// menu keys do to the chosen one.
	rows map[string]optionRow
	// keys are the list's rows in order, and which of them are tracks.
	keys    func() []string
	isTrack func(key string) bool
}

type optionRow struct {
	play func()
	menu func()
}

// trackOption is a row's place in a track list.
type trackOption struct {
	to  *trackOptions
	key string
}

// ring reports whether the row shows the keys are on it.
func (o *trackOption) ring() bool {
	return o != nil && o.to.sel.Get() == o.key && o.to.list.FocusVisible()
}

// choose gives the list the focus and chooses the row, as a press on the
// row does.
func (o *trackOption) choose() {
	if o == nil {
		return
	}
	o.to.sel.Set(o.key)
	if !o.to.list.FocusWithin() {
		o.to.list.Focus()
	}
}

// option is the row of key's place in the list, made as the list makes
// the row; its play and menu are what the keys do to it chosen.
// A screen reader names the option for its song: the list's row is the
// option, labeled by the list's builder (lr.Element().Label).
func (to *trackOptions) option(key string, play, menu func()) *trackOption {
	if to == nil {
		return nil
	}
	to.rows[key] = optionRow{play: play, menu: menu}
	return &trackOption{to: to, key: key}
}

// selectTracks makes l a track list labeled label: keys are its rows'
// keys in order, isTrack which of them are tracks.
func selectTracks[T any](s *Shell, l *ui.ListElement[T, string], label string, keys func() []string, isTrack func(key string) bool) *trackOptions {
	to := &trackOptions{
		sel:     ui.NewSignal(""),
		rows:    map[string]optionRow{},
		keys:    keys,
		isTrack: isTrack,
	}
	to.list = l.Element
	// The chosen row shows the ring, not a fill of its own: a row's own
	// ground is its hover and what is playing.
	l.Select(to.sel).SelectionColor(style.Transparent).Label(label)
	l.FocusRing(false)
	// The keys pass over the rows that are no track: a choice landing on
	// one goes on the way it came, else to the nearest track back the
	// other way (End on a list ending in "Loading…" lands on its last
	// track), else back where it was.
	prev := ""
	ui.Watch(to.sel.Get, func(key, _ string) {
		if key == "" || isTrack(key) {
			prev = key
			return
		}
		ks := keys()
		at, from := index(ks, key), index(ks, prev)
		d := 1
		if from > at {
			d = -1
		}
		for _, d := range []int{d, -d} {
			for i := at; i >= 0 && i < len(ks); i += d {
				if isTrack(ks[i]) {
					to.sel.Set(ks[i])
					return
				}
			}
		}
		to.sel.Set(prev)
	})
	// The list taking the focus with nothing chosen chooses its first
	// track, so the ring shows where the keys start.
	l.OnFocus(func(on bool) {
		if !on {
			return
		}
		if cur := to.sel.Peek(); cur != "" && isTrack(cur) && index(keys(), cur) >= 0 {
			return
		}
		for _, k := range keys() {
			if isTrack(k) {
				to.sel.Set(k)
				return
			}
		}
	})
	do := func(pick func(optionRow) func()) func() {
		return func() {
			if r, ok := to.rows[to.sel.Peek()]; ok {
				if fn := pick(r); fn != nil {
					fn()
				}
			}
		}
	}
	l.OnShortcut(0, ui.KeyEnter, do(func(r optionRow) func() { return r.play }))
	menu := do(func(r optionRow) func() { return r.menu })
	l.OnShortcut(ui.Shift, ui.KeyF10, menu)
	l.OnShortcut(0, ui.KeyContextMenu, menu)
	return to
}

// index is where key is in keys, -1 for nowhere.
func index(keys []string, key string) int {
	for i, k := range keys {
		if k == key {
			return i
		}
	}
	return -1
}
