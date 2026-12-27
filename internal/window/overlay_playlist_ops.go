package window

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerOverlay("playlist-ops", (*Shell).playlistOpsOverlay) }

// playlistOps is lib/playlistOps.tsx's provider state: the three dialogs
// it owns for the listener's own playlists, and the fields they edit.
// Only one shows at a time, so one busy flag covers all three.
type playlistOps struct {
	// armed is whether the new-playlist prompt has taken its default name
	// since component_menus.go's "+ New playlist" raised newPlaylistOpen.
	armed   bool
	newName string
	// selectName is whether the prompt still has to select that name.
	selectName bool

	editing *types.Playlist
	name    string
	desc    string
	public  bool

	deleting *types.Playlist

	busy bool
}

func newPlaylistOps() *playlistOps { return &playlistOps{} }

// editPlaylist and deletePlaylist are the context's: the playlist menu's
// Edit details and Delete playlist, for a playlist the listener owns.
func (s *Shell) editPlaylist(p *types.Playlist) {
	op := featureState(s, "playlistops", newPlaylistOps)
	e := *p
	op.editing, op.name, op.desc, op.public, op.busy = &e, p.Name, p.Description, p.Public, false
}

func (s *Shell) deletePlaylist(p *types.Playlist) {
	op := featureState(s, "playlistops", newPlaylistOps)
	d := *p
	op.deleting, op.busy = &d, false
}

// playlistOpsOverlay draws whichever of the three dialogs is open, in the
// order the provider renders them. Each is made when it opens and goes
// when it closes; the edit and delete dialogs are keyed by the playlist
// they hold, so asking for another while one shows makes it anew
// (aria.fm-gt8g).
func (s *Shell) playlistOpsOverlay() {
	op := featureState(s, "playlistops", newPlaylistOps)
	ui.DynamicOn(bind(s, func() *types.Playlist { return op.editing }), func(p *types.Playlist) {
		if p != nil {
			s.editDetailsDialog(op)
		}
	})
	ui.DynamicOn(bind(s, func() *types.Playlist { return op.deleting }), func(p *types.Playlist) {
		if p != nil {
			s.deleteConfirmDialog(op)
		}
	})
	ui.Show(s.when(func() bool { return s.newPlaylistOpen }), func() {
		// The prompt takes its default name as it opens, and gives the
		// arming back as it closes.
		op.armed, op.newName, op.busy = true, "New Playlist", false
		op.selectName = true
		ui.OnCleanup(func() { op.armed = false })
		s.newPlaylistDialog(op)
	})
}

// closeWith is the dialog's open signal: true while the dialog is made,
// and set false by a press on the scrim or Escape, which runs close as a
// handler would.
func (s *Shell) closeWith(close func()) *ui.Signal[bool] {
	open := ui.NewSignal(true)
	ui.Watch(open.Get, func(on, _ bool) {
		if !on {
			s.act(close)()
		}
	})
	return open
}

// newPlaylistDialog is NewPlaylistModal: a name for the playlist the
// track menu's "+ New playlist" is seeding with its URIs.
func (s *Shell) newPlaylistDialog(op *playlistOps) {
	open := s.closeWith(func() { s.newPlaylistOpen = false })
	s.dialog(open, "New playlist", 420, func() {
		s.dialogTitle("New playlist")
		// autoFocus and onFocus={select()}: the default name is selected
		// as the prompt arrives, so typing replaces it
		// (aria.fm-i24e.19.22). Enter is Create.
		s.dialogField("name", "Name", &op.newName, true, &op.selectName, func() { s.createPlaylist(op) })
		s.dialogButtons(op, "Create", "Creating…", func() bool { return op.newName == "" }, false,
			func() { s.newPlaylistOpen = false },
			func() { s.createPlaylist(op) })
	})
}

// editDetailsDialog is EditDetailsModal: the name, description and
// visibility of a playlist the listener owns.
func (s *Shell) editDetailsDialog(op *playlistOps) {
	k := &s.k
	open := s.closeWith(func() { op.editing = nil })
	s.dialog(open, "Edit playlist details", 460, func() {
		s.dialogTitle("Edit details")
		s.dialogField("name", "Name", &op.name, true, nil, nil)
		ui.Column().Style(style.Gap(4)).Children(func() {
			s.dialogLabel("Description")
			// The field edits a signal; what is typed is mirrored into
			// op.desc, which the save reads (aria.fm-gt8g).
			desc := ui.NewSignal(op.desc)
			area := ui.TextAreaBase(desc).Lines(3, 3)
			area.OnChange(s.act(func() { op.desc = desc.Peek() }))
			s.dialogInput(textSM.on(area.Key("desc").Label("Description")))
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			textSM.on(ui.Text("Public playlist")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
			s.toggleSwitch("public", func() bool { return op.public }, "Public playlist", func() { op.public = !op.public })
		})
		s.dialogButtons(op, "Save", "Saving…", func() bool { return op.name == "" }, true,
			func() { op.editing = nil },
			func() { s.savePlaylistDetails(op) })
	})
}

// deleteConfirmDialog is the one removal that asks first: a playlist of
// the listener's own does not come back from here (aria.fm-0hrx.21). The
// question names it, and under it is what deleting does: how many songs it
// has, where the list said, and that the people who follow it keep it,
// since deleting is the owner leaving the playlist (app.UnfollowPlaylist).
// It is made for one playlist (playlistOpsOverlay's key), so what it says
// is fixed as it is made.
func (s *Shell) deleteConfirmDialog(op *playlistOps) {
	k := &s.k
	open := s.closeWith(func() { op.deleting = nil })
	// The panel is named by its question, and "Delete playlist" is the
	// button's alone.
	title := "Delete " + quoted(op.deleting.Name) + "?"
	words := deleteWords(op.deleting)
	s.dialog(open, title, 400, func() {
		s.dialogTitle(title)
		textXS.on(ui.Text(words)).Style(style.LineHeight(1.5), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.9) })))
		s.dialogButtons(op, "Delete playlist", "Deleting…", func() bool { return false }, false,
			func() { op.deleting = nil },
			func() { s.confirmDeletePlaylist(op) })
	})
}

// deleteWords is what the delete question says under the name.
func deleteWords(p *types.Playlist) string {
	const kept = "People who follow it keep their copy."
	if p.Tracks == nil || p.Tracks.Total <= 0 {
		return kept
	}
	return "It has " + plural(p.Tracks.Total, "song") + ". " + kept
}

// dialog is playlistOps' modal shell: the scrim over the window, and the
// card centered on it, at most 90% of the window wide. A press on the
// scrim or Escape sets open false.
func (s *Shell) dialog(open *ui.Signal[bool], label string, width float32, body func()) {
	k := &s.k
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		s.opened(underToasts)
		// Blurred as the command palette's scrim is (aria.fm-owz3).
		backdropBlur(backdrop, 8, theme.WithAlpha(k.Scrim, 0.75), 0)
		s.body(panel).Style(style.Width(bind(s, func() float32 { return min(width, s.winW*0.9) })), style.Padding(20), style.Gap(16), style.Radius(rounded),
			style.Background(s.color(func() style.Color { return k.Card })), style.BorderWidth(1),
			style.BorderColor(s.color(func() style.Color { return k.Border })),
			style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Label(label)
		body()
	})
}

func (s *Shell) dialogTitle(title string) {
	k := &s.k
	textSM.on(ui.Text(title)).Style(style.FontWeight(500), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
}

func (s *Shell) dialogLabel(label string) {
	k := &s.k
	text10.on(ui.Text(strings.ToUpper(label))).Style(style.LetterSpacing(1), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.7) })))
}

// dialogInput is the look playlistOps.tsx gives its input and its textarea:
// `px-3 py-2 bg-secondary/40 border border-border rounded
// focus:border-muted-foreground/40`. in is one of MyGo's Base inputs: the
// styled ones paint the theme's border over this one, the accent with the
// focus and a brighter one under the pointer, and hold a text area to 80
// tall (aria.fm-i24e.23). The focused border is a style state.
func (s *Shell) dialogInput(in ui.Element) ui.Element {
	k := &s.k
	return in.Style(style.Padding(8, 12, 8, 12), style.Radius(rounded),
		style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Secondary, 0.4) })), style.BorderWidth(1),
		style.BorderColor(s.color(func() style.Color { return k.Border })),
		style.Focused(style.BorderColor(theme.WithAlpha(k.MutedForeground, 0.4))))
}

// dialogField is a labeled single-line input editing *value; Enter runs
// submit, which the new-playlist prompt takes as Create. With selectAll
// set, the field selects what it holds as it first takes the focus, and
// clears the flag. The input edits a signal of its own; what is typed is
// mirrored into *value, which the rest of the code reads (aria.fm-gt8g).
func (s *Shell) dialogField(key, label string, value *string, focus bool, selectAll *bool, submit func()) {
	ui.Column().Key(key + "-field").Style(style.Gap(4)).Children(func() {
		s.dialogLabel(label)
		text := ui.NewSignal(*value)
		in := ui.TextInputBase(text)
		in.OnChange(s.act(func() { *value = text.Peek() }))
		if submit != nil {
			in.OnSubmit(s.act(submit))
		}
		if selectAll != nil && *selectAll {
			in.OnFocus(func(on bool) {
				if on && *selectAll {
					*selectAll = false
					in.SetTextSelection(0, utf8.RuneCountInString(text.Peek()))
				}
			})
		}
		el := s.dialogInput(textSM.on(in.Key(key).Label(label)))
		if focus {
			el.AutoFocus()
		}
	})
}

// dialogButtons are the Cancel / confirm pair every one of the three
// dialogs ends with; danger draws the confirm in the destructive color.
// blocked says when the confirm can't be pressed, besides while busy.
func (s *Shell) dialogButtons(op *playlistOps, label, busyLabel string, blocked func() bool, topMargin bool, cancel, confirm func()) {
	k := &s.k
	row := ui.Row().Key("buttons").Style(style.Gap(8), style.Justify(style.End))
	if topMargin {
		row.Style(style.Margin(4, 0, 0, 0))
	}
	row.Children(func() {
		ui.ButtonBase().Key("cancel").Style(style.Padding(6, 12, 6, 12)).Label("Cancel").
			OnClick(s.act(cancel)).
			Children(func() {
				textXS.on(ui.Text("Cancel")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })),
					style.GroupHover(style.TextColor(k.Foreground)))
			}).Group()

		disabled := s.when(func() bool { return op.busy || blocked() })
		danger := strings.HasPrefix(label, "Delete") || strings.HasPrefix(label, "Remove")
		bg := func() style.Color {
			if danger {
				return k.Destructive
			}
			return k.Primary
		}
		ink := func() style.Color {
			if danger {
				return k.DestructiveFg
			}
			return k.PrimaryFg
		}
		// The hover dims the fill a little, and not while the button
		// can't be pressed: Disabled merges over Hover, giving the fill
		// back, at 40% as the whole button is.
		ui.ButtonBase().Key("confirm").Style(style.Padding(6, 16, 6, 16), style.Radius(roundFull),
			style.Background(s.color(bg)),
			style.Hover(style.Background(theme.WithAlpha(bg(), 0.9))),
			style.Disabled(style.Background(bg()), style.Opacity(0.4))).
			Label(label).Disabled(disabled).DimDisabled(false).
			OnClick(s.act(confirm)).
			Children(func() {
				textXS.on(ui.Text(s.text(func() string {
					if op.busy {
						return busyLabel
					}
					return label
				}))).Style(style.TextColor(s.color(ink)))
			})
	})
}

// createPlaylist is NewPlaylistModal's create over lib/addToPlaylist.ts's
// addCreatedPlaylistWithUris: a private playlist, pushed into the cached
// list the moment it exists so the submenu and the Library tab show it,
// then seeded with the URIs. The helper never throws and the modal closes
// when it returns, so the prompt closes whatever happened: left open over
// a playlist whose seeding failed, its Create would make a second one
// (aria.fm-i24e.19.22).
func (s *Shell) createPlaylist(op *playlistOps) {
	name := strings.TrimSpace(op.newName)
	if name == "" || op.busy {
		return
	}
	op.busy = true
	uris := append([]string{}, s.newPlaylistURIs...)
	b := s.b
	background(func() {
		p, err := b.CreatePlaylist(name, "")
		if err == nil && p == nil {
			err = errors.New("no playlist returned")
		}
		if err == nil {
			created := *p
			s.update(func() { s.addCreatedPlaylist(created) })
			if len(uris) > 0 {
				err = b.AddTracksToPlaylist(p.ID, uris)
			}
		}
		s.update(func() {
			op.busy = false
			if err != nil {
				s.toast(formatError(err, "Couldn't create playlist"), toastError, "")
			} else {
				s.toast(`Created "`+p.Name+`"`, toastInfo, "")
			}
			s.newPlaylistOpen, s.newPlaylistURIs = false, nil
		})
	})
}

// savePlaylistDetails is EditDetailsModal's save: the open playlist page
// takes the new values without a refetch, as PLAYLIST_CHANGED does.
func (s *Shell) savePlaylistDetails(op *playlistOps) {
	name := strings.TrimSpace(op.name)
	if name == "" || op.busy {
		return
	}
	op.busy = true
	id, desc, public := op.editing.ID, op.desc, op.public
	b := s.b
	background(func() {
		err := b.ChangePlaylistDetails(id, name, desc, public)
		s.update(func() {
			op.busy = false
			if err != nil {
				s.toast(formatError(err, "Couldn't update playlist"), toastError, "")
				return
			}
			s.playlistChanged(id, name, desc, public)
			s.toast("Playlist updated", toastInfo, "")
			op.editing = nil
		})
	})
}

// confirmDeletePlaylist is DeleteConfirm's: unfollow, drop it from the
// cached list, and leave the page showing it, as PLAYLIST_DELETED does.
func (s *Shell) confirmDeletePlaylist(op *playlistOps) {
	if op.busy {
		return
	}
	op.busy = true
	id := op.deleting.ID
	b := s.b
	background(func() {
		err := b.UnfollowPlaylist(id)
		s.update(func() {
			op.busy = false
			if err != nil {
				s.toast(formatError(err, "Couldn't delete playlist"), toastError, "")
				return
			}
			s.dropPlaylist(id)
			s.toast("Playlist deleted", toastInfo, "trash")
			op.deleting = nil
		})
	})
}

// addCreatedPlaylist is lib/userContext.ts's: the new playlist goes to
// the front of the cached list, so the add-to-playlist submenu and the
// Library tab show it with no refetch.
func (s *Shell) addCreatedPlaylist(p types.Playlist) {
	e, ok := s.cache["user:playlists"]
	if !ok || !e.done || e.err != nil {
		return
	}
	lists, _ := e.v.([]types.Playlist)
	e.v = append([]types.Playlist{p}, lists...)
}

// dropPlaylist is userContext's: the playlist leaves the cached list, its
// own entity is forgotten, and the page showing it goes back.
func (s *Shell) dropPlaylist(id string) {
	if e, ok := s.cache["user:playlists"]; ok && e.done && e.err == nil {
		lists, _ := e.v.([]types.Playlist)
		kept := make([]types.Playlist, 0, len(lists))
		for _, p := range lists {
			if p.ID != id {
				kept = append(kept, p)
			}
		}
		e.v = kept
	}
	s.forget("playlist:" + id)
	s.forget("playlist-rest:" + id)
	s.invalidateSaved(libPlaylist, id)
	if r := s.nav.current(); r.kind == "playlist" && r.id == id {
		s.nav.drop()
	}
}

// playlistChanged is the PLAYLIST_CHANGED listener: the cached entity
// takes the new values, so the open page's hero reflects the edit.
func (s *Shell) playlistChanged(id, name, desc string, public bool) {
	e, ok := s.cache["playlist:"+id]
	if !ok || !e.done || e.err != nil {
		return
	}
	p, _ := e.v.(*types.Playlist)
	if p == nil {
		return
	}
	p.Name, p.Description, p.Public = name, desc, public
	if lists, found := s.cache["user:playlists"]; found && lists.done && lists.err == nil {
		all, _ := lists.v.([]types.Playlist)
		for i := range all {
			if all[i].ID == id {
				all[i].Name, all[i].Description, all[i].Public = name, desc, public
			}
		}
	}
}
