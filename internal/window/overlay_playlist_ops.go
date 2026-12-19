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
// order the provider renders them.
func (s *Shell) playlistOpsOverlay(w float32) {
	op := featureState(s, "playlistops", newPlaylistOps)
	if op.editing != nil {
		s.editDetailsDialog(op, w)
	}
	if op.deleting != nil {
		s.deleteConfirmDialog(op, w)
	}
	switch {
	case s.newPlaylistOpen && !op.armed:
		op.armed, op.newName, op.busy = true, "New Playlist", false
		op.selectName = true
	case !s.newPlaylistOpen:
		op.armed = false
	}
	if s.newPlaylistOpen {
		s.newPlaylistDialog(op, w)
	}
}

// newPlaylistDialog is NewPlaylistModal: a name for the playlist the
// track menu's "+ New playlist" is seeding with its URIs.
func (s *Shell) newPlaylistDialog(op *playlistOps, w float32) {
	open := true
	s.dialog(&open, "New playlist", 420, w, func() {
		s.dialogTitle("New playlist")
		// autoFocus and onFocus={select()}: the default name is selected
		// as the prompt arrives, so typing replaces it
		// (aria.fm-i24e.19.22).
		create := s.dialogField("name", "Name", &op.newName, true, &op.selectName)
		s.dialogButtons(op, "Create", "Creating…", op.newName == "", false,
			func() { s.newPlaylistOpen = false },
			func() { s.createPlaylist(op) })
		if create {
			s.createPlaylist(op)
		}
	})
	if !open {
		s.newPlaylistOpen = false
	}
}

// editDetailsDialog is EditDetailsModal: the name, description and
// visibility of a playlist the listener owns.
func (s *Shell) editDetailsDialog(op *playlistOps, w float32) {
	k := &s.k
	open := true
	s.dialog(&open, "Edit playlist details", 460, w, func() {
		s.dialogTitle("Edit details")
		s.dialogField("name", "Name", &op.name, true, nil)
		ui.Column().Style(style.Gap(4)).Children(func() {
			s.dialogLabel("Description")
			// TODO(mygo 1.0): ui.TextAreaBase takes a signal in 1.0, not a pointer: keep op.desc in a *ui.Signal and pass it
			s.dialogInput(textSM.on(ui.TextAreaBase(&op.desc).Lines(3, 3).Key("desc").Label("Description")))
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textSM.on(ui.Text("Public playlist")).Style(style.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
			if s.toggleSwitch("public", op.public, "Public playlist") {
				op.public = !op.public
			}
		})
		s.dialogButtons(op, "Save", "Saving…", op.name == "", true,
			func() { op.editing = nil },
			func() { s.savePlaylistDetails(op) })
	})
	if !open {
		op.editing = nil
	}
}

// deleteConfirmDialog is the one removal that asks first: a playlist of
// the listener's own does not come back from here (aria.fm-0hrx.21). The
// question names it, and under it is what deleting does: how many songs it
// has, where the list said, and that the people who follow it keep it,
// since deleting is the owner leaving the playlist (app.UnfollowPlaylist).
func (s *Shell) deleteConfirmDialog(op *playlistOps, w float32) {
	k := &s.k
	open := true
	// The panel is named by its question, and "Delete playlist" is the
	// button's alone.
	title := "Delete " + quoted(op.deleting.Name) + "?"
	s.dialog(&open, title, 400, w, func() {
		s.dialogTitle(title)
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textXS.on(ui.Text(deleteWords(op.deleting))).Style(style.LineHeight(1.5), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.9)))
		s.dialogButtons(op, "Delete playlist", "Deleting…", false, false,
			func() { op.deleting = nil },
			func() { s.confirmDeletePlaylist(op) })
	})
	if !open {
		op.deleting = nil
	}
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
// card centered on it. A press on the scrim or Escape closes it.
func (s *Shell) dialog(open *bool, label string, width, w float32, body func()) {
	k := &s.k
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		// Blurred as the command palette's scrim is (aria.fm-owz3).
		backdropBlur(backdrop, 8, theme.WithAlpha(k.Scrim, 0.75), 0)
		// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		s.body(panel).Style(style.Width(min(width, w*0.9)), style.Padding(20), style.Gap(16), style.Radius(rounded), style.Background(k.Card), style.BorderWidth(1), style.BorderColor(k.Border), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Label(label)
		body()
	})
}

func (s *Shell) dialogTitle(title string) {
	// TODO(mygo 1.0): .TextColor(theme.WithAlpha(s.k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	textSM.on(ui.Text(title)).Style(style.FontWeight(500), style.TextColor(theme.WithAlpha(s.k.Foreground, 0.9)))
}

func (s *Shell) dialogLabel(label string) {
	// TODO(mygo 1.0): .TextColor(theme.WithAlpha(s.k.MutedForeground, 0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	text10.on(ui.Text(strings.ToUpper(label))).Style(style.LetterSpacing(1), style.TextColor(theme.WithAlpha(s.k.MutedForeground, 0.7)))
}

// dialogInput is the look playlistOps.tsx gives its input and its textarea:
// `px-3 py-2 bg-secondary/40 border border-border rounded
// focus:border-muted-foreground/40`. in is one of MyGo's Base inputs: the
// styled ones paint the theme's border over this one, the accent with the
// focus and a brighter one under the pointer, and hold a text area to 80
// tall (aria.fm-i24e.23).
func (s *Shell) dialogInput(in ui.Element) ui.Element {
	k := &s.k
	// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .PaddingY is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .PaddingX is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	in.PaddingX(12).PaddingY(8).Radius(rounded).Background(theme.WithAlpha(k.Secondary, 0.4)).BorderWidth(1)
	if in.Focused() {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		return in.BorderColor(theme.WithAlpha(k.MutedForeground, 0.4))
	}
	// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
	return in.BorderColor(k.Border)
}

// dialogField is a labeled single-line input; it reports Enter, which the
// new-playlist prompt takes as Create. With selectAll set, the field
// selects what it holds once, and clears the flag.
func (s *Shell) dialogField(key, label string, value *string, focus bool, selectAll *bool) bool {
	submitted := false
	ui.Column().Key(key + "-field").Style(style.Gap(4)).Children(func() {
		s.dialogLabel(label)
		in := s.dialogInput(textSM.on(ui.TextInputBase(value).Key(key).Label(label)))
		if focus {
			in.AutoFocus()
		}
		if selectAll != nil && *selectAll {
			*selectAll = false
			in.SetTextSelection(0, utf8.RuneCountInString(*value))
		}
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		submitted = in.Submitted()
	})
	return submitted
}

// dialogButtons are the Cancel / confirm pair every one of the three
// dialogs ends with; danger draws the confirm in the destructive color.
func (s *Shell) dialogButtons(op *playlistOps, label, busyLabel string, blocked, topMargin bool, cancel, confirm func()) {
	k := &s.k
	row := ui.Row().Key("buttons").Style(style.Gap(8), style.Justify(style.End))
	if topMargin {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		row.Margin(4, 0, 0, 0)
	}
	row.Children(func() {
		b := ui.ButtonBase().Key("cancel").Style(style.Padding(6, 12, 6, 12)).Label("Cancel")
		ink := theme.WithAlpha(k.MutedForeground, 0.8)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			ink = k.Foreground
		}
		b.OnClick(func() {
			cancel()
		})
		b.Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text("Cancel")).Style(style.TextColor(ink))
		})

		text, disabled := label, op.busy || blocked
		if op.busy {
			text = busyLabel
		}
		ink2, bg := k.PrimaryFg, k.Primary
		if strings.HasPrefix(label, "Delete") {
			ink2, bg = k.DestructiveFg, k.Destructive
		}
		d := ui.ButtonBase().Key("confirm").Style(style.Padding(6, 16, 6, 16), style.Radius(roundFull)).
			Label(label).Disabled(disabled)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if d.Hovered() && !disabled {
			bg = theme.WithAlpha(bg, 0.9)
		}
		d.OnClick(func() {
			confirm()
		})
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		d.Background(bg).Style(ui.LiveOpacity(dim(disabled, 0.4))).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text(text)).Style(style.TextColor(ink2))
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
