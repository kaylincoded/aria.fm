package main

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

func init() { registerOverlay("playlist-ops", (*shell).playlistOpsOverlay) }

// playlistOps is lib/playlistOps.tsx's provider state: the three dialogs
// it owns for the listener's own playlists, and the fields they edit.
// Only one shows at a time, so one busy flag covers all three.
type playlistOps struct {
	// armed is whether the new-playlist prompt has taken its default name
	// since menus.go's "+ New playlist" raised newPlaylistOpen.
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
func (s *shell) editPlaylist(p *types.Playlist) {
	op := featureState(s, "playlistops", newPlaylistOps)
	e := *p
	op.editing, op.name, op.desc, op.public, op.busy = &e, p.Name, p.Description, p.Public, false
}

func (s *shell) deletePlaylist(p *types.Playlist) {
	op := featureState(s, "playlistops", newPlaylistOps)
	d := *p
	op.deleting, op.busy = &d, false
}

// playlistOpsOverlay draws whichever of the three dialogs is open, in the
// order the provider renders them.
func (s *shell) playlistOpsOverlay(c *ui.Context, w float32) {
	op := featureState(s, "playlistops", newPlaylistOps)
	if op.editing != nil {
		s.editDetailsDialog(c, op, w)
	}
	if op.deleting != nil {
		s.deleteConfirmDialog(c, op, w)
	}
	switch {
	case s.newPlaylistOpen && !op.armed:
		op.armed, op.newName, op.busy = true, "New Playlist", false
		op.selectName = true
	case !s.newPlaylistOpen:
		op.armed = false
	}
	if s.newPlaylistOpen {
		s.newPlaylistDialog(c, op, w)
	}
}

// newPlaylistDialog is NewPlaylistModal: a name for the playlist the
// track menu's "+ New playlist" is seeding with its URIs.
func (s *shell) newPlaylistDialog(c *ui.Context, op *playlistOps, w float32) {
	open := true
	s.dialog(c, &open, "New playlist", 420, w, func() {
		s.dialogTitle(c, "New playlist")
		// autoFocus and onFocus={select()}: the default name is selected
		// as the prompt arrives, so typing replaces it
		// (aria.fm-i24e.19.22).
		create := s.dialogField(c, "name", "Name", &op.newName, true, &op.selectName)
		s.dialogButtons(c, op, "Create", "Creating…", op.newName == "", false,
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
func (s *shell) editDetailsDialog(c *ui.Context, op *playlistOps, w float32) {
	k := &s.k
	open := true
	s.dialog(c, &open, "Edit playlist details", 460, w, func() {
		s.dialogTitle(c, "Edit details")
		s.dialogField(c, "name", "Name", &op.name, true, nil)
		ui.Column(c).Gap(4).Children(func() {
			s.dialogLabel(c, "Description")
			s.dialogInput(textSM.on(ui.TextAreaBase(c.Key("desc"), &op.desc).Lines(3, 3).Label("Description")))
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			textSM.on(ui.Text(c, "Public playlist")).TextColor(withAlpha(k.foreground, 0.9))
			// Toggle.tsx: the native checkbox renders as an unstyled
			// square in WebKitGTK, so a boolean preference is this pill.
			b := ui.ButtonBase(c.Key("public")).Size(36, 20).Radius(roundFull).Shrink(0).
				Label("Public playlist")
			if b.Clicked() {
				op.public = !op.public
			}
			if op.public {
				b.Background(k.primary)
			} else {
				b.Background(k.secondary).BorderWidth(1).BorderColor(k.border)
			}
			b.AlignItems(ui.Center).Children(func() {
				x := float32(3)
				if op.public {
					x = 18
				}
				ui.Box(c).Absolute().Left(x).Size(14, 14).Radius(roundFull).Background(k.primaryFg).
					Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.25))
			})
		})
		s.dialogButtons(c, op, "Save", "Saving…", op.name == "", true,
			func() { op.editing = nil },
			func() { s.savePlaylistDetails(op) })
	})
	if !open {
		op.editing = nil
	}
}

// deleteConfirmDialog is DeleteConfirm: unfollowing a playlist the
// listener owns, which is as close to deleting as Spotify allows.
func (s *shell) deleteConfirmDialog(c *ui.Context, op *playlistOps, w float32) {
	k := &s.k
	open := true
	name := op.deleting.Name
	s.dialog(c, &open, "Delete playlist", 400, w, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon("trash-2")).FontSize(16).TextColor(k.destructive)
			textSM.on(ui.Text(c, "Delete playlist")).FontWeight(500).TextColor(k.destructive)
		})
		textSM.on(ui.RichText(c,
			ui.Span{Text: "Delete ", Color: withAlpha(k.mutedForeground, 0.9)},
			ui.Span{Text: name, Color: k.foreground},
			ui.Span{Text: "? This removes it from your library. Spotify keeps it recoverable for a while from the web player.", Color: withAlpha(k.mutedForeground, 0.9)},
		))
		s.dialogButtons(c, op, "Delete", "Deleting…", false, false,
			func() { op.deleting = nil },
			func() { s.confirmDeletePlaylist(op) })
	})
	if !open {
		op.deleting = nil
	}
}

// dialog is playlistOps' modal shell: the scrim over the window, and the
// card centered on it. A press on the scrim or Escape closes it.
func (s *shell) dialog(c *ui.Context, open *bool, label string, width, w float32, body func()) {
	k := &s.k
	ui.DialogBase(c, open, func(backdrop, panel ui.Element) {
		backdrop.Background(withAlpha(k.scrim, 0.75))
		s.body(panel).Width(min(width, w*0.9)).Padding(20).Gap(16).Radius(rounded).
			Background(k.card).BorderWidth(1).BorderColor(k.border).
			Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Label(label)
		body()
	})
}

func (s *shell) dialogTitle(c *ui.Context, title string) {
	textSM.on(ui.Text(c, title)).FontWeight(500).TextColor(withAlpha(s.k.foreground, 0.9))
}

func (s *shell) dialogLabel(c *ui.Context, label string) {
	text10.on(ui.Text(c, strings.ToUpper(label))).LetterSpacing(1).
		TextColor(withAlpha(s.k.mutedForeground, 0.7))
}

// dialogInput is the look playlistOps.tsx gives its input and its textarea:
// `px-3 py-2 bg-secondary/40 border border-border rounded
// focus:border-muted-foreground/40`. in is one of MyGo's Base inputs: the
// styled ones paint the theme's border over this one, the accent with the
// focus and a brighter one under the pointer, and hold a text area to 80
// tall (aria.fm-i24e.23).
func (s *shell) dialogInput(in ui.Element) ui.Element {
	k := &s.k
	in.PaddingX(12).PaddingY(8).Radius(rounded).Background(withAlpha(k.secondary, 0.4)).BorderWidth(1)
	if in.Focused() {
		return in.BorderColor(withAlpha(k.mutedForeground, 0.4))
	}
	return in.BorderColor(k.border)
}

// dialogField is a labeled single-line input; it reports Enter, which the
// new-playlist prompt takes as Create. With selectAll set, the field
// selects what it holds once, and clears the flag.
func (s *shell) dialogField(c *ui.Context, key, label string, value *string, focus bool, selectAll *bool) bool {
	submitted := false
	ui.Column(c).Key(key + "-field").Gap(4).Children(func() {
		s.dialogLabel(c, label)
		in := s.dialogInput(textSM.on(ui.TextInputBase(c.Key(key), value).Label(label)))
		if focus {
			in.AutoFocus()
		}
		if selectAll != nil && *selectAll {
			*selectAll = false
			in.SetTextSelection(0, utf8.RuneCountInString(*value))
		}
		submitted = in.Submitted()
	})
	return submitted
}

// dialogButtons are the Cancel / confirm pair every one of the three
// dialogs ends with; danger draws the confirm in the destructive color.
func (s *shell) dialogButtons(c *ui.Context, op *playlistOps, label, busyLabel string, blocked, topMargin bool, cancel, confirm func()) {
	k := &s.k
	row := ui.Row(c).Key("buttons").Gap(8).Justify(ui.End)
	if topMargin {
		row.Margin(4, 0, 0, 0)
	}
	row.Children(func() {
		b := ui.ButtonBase(c.Key("cancel")).PaddingX(12).PaddingY(6).Label("Cancel")
		ink := withAlpha(k.mutedForeground, 0.8)
		if b.Hovered() {
			ink = k.foreground
		}
		if b.Clicked() {
			cancel()
		}
		b.Children(func() { textXS.on(ui.Text(c, "Cancel")).TextColor(ink) })

		text, disabled := label, op.busy || blocked
		if op.busy {
			text = busyLabel
		}
		ink2, bg := k.primaryFg, k.primary
		if label == "Delete" {
			ink2, bg = k.destructiveFg, k.destructive
		}
		d := ui.ButtonBase(c.Key("confirm")).PaddingX(16).PaddingY(6).Radius(roundFull).
			Label(label).Disabled(disabled)
		if d.Hovered() && !disabled {
			bg = withAlpha(bg, 0.9)
		}
		if d.Clicked() {
			confirm()
		}
		d.Background(bg).Opacity(dim(disabled, 0.4)).Children(func() {
			textXS.on(ui.Text(c, text)).TextColor(ink2)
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
func (s *shell) createPlaylist(op *playlistOps) {
	name := strings.TrimSpace(op.newName)
	if name == "" || op.busy {
		return
	}
	op.busy = true
	uris := append([]string{}, s.newPlaylistURIs...)
	b := s.b
	go func() {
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
	}()
}

// savePlaylistDetails is EditDetailsModal's save: the open playlist page
// takes the new values without a refetch, as PLAYLIST_CHANGED does.
func (s *shell) savePlaylistDetails(op *playlistOps) {
	name := strings.TrimSpace(op.name)
	if name == "" || op.busy {
		return
	}
	op.busy = true
	id, desc, public := op.editing.ID, op.desc, op.public
	b := s.b
	go func() {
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
	}()
}

// confirmDeletePlaylist is DeleteConfirm's: unfollow, drop it from the
// cached list, and leave the page showing it, as PLAYLIST_DELETED does.
func (s *shell) confirmDeletePlaylist(op *playlistOps) {
	if op.busy {
		return
	}
	op.busy = true
	id := op.deleting.ID
	b := s.b
	go func() {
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
	}()
}

// addCreatedPlaylist is lib/userContext.ts's: the new playlist goes to
// the front of the cached list, so the add-to-playlist submenu and the
// Library tab show it with no refetch.
func (s *shell) addCreatedPlaylist(p types.Playlist) {
	e, ok := s.cache["user:playlists"]
	if !ok || !e.done || e.err != nil {
		return
	}
	lists, _ := e.v.([]types.Playlist)
	e.v = append([]types.Playlist{p}, lists...)
}

// dropPlaylist is userContext's: the playlist leaves the cached list, its
// own entity is forgotten, and the page showing it goes back.
func (s *shell) dropPlaylist(id string) {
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
		s.nav.back()
	}
}

// playlistChanged is the PLAYLIST_CHANGED listener: the cached entity
// takes the new values, so the open page's hero reflects the edit.
func (s *shell) playlistChanged(id, name, desc string, public bool) {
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
