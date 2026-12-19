package window

import "github.com/egoist/mygo/ui"

// The order the overlays stack in (aria.fm-gt8g.18, aria.fm-gt8g.25).
//
// The TSX stacks them by z-index: the dialogs under the toasts (Preferences
// z-30, What's New and the playlist dialogs z-40, Credits and the report
// form z-50 earlier in the tree), the toasts (z-50), the palette (z-60) and
// the sign-out confirm (z-70), the zoom readout (z-70, later in the tree),
// then the context menu, the date picker and the tooltips. v0.11 drew them
// in that order every frame. MyGo 1.0 stacks layers in the order they open
// instead, and has no public way to put a layer under one already open.
//
// One rule keeps the TSX's order whatever opens when:
//
//   - The shell's own layers, the toast stack and the zoom readout, are
//     rungs. They hold no state of their own (the toasts and the readout's
//     timing live outside their layers), so they can open again without
//     it showing. They open as the shell does, the toasts' even with no
//     toast in it, so that a toast arriving opens nothing above what is
//     already up.
//   - Every other overlay says its rank as its layer is made, the first
//     thing in its ui.Overlay or ui.DialogBase: s.opened(underToasts) or
//     s.opened(overToasts). Each time one opens, every rung over it opens
//     again, on top, in order. So a dialog opened after the toasts is under them,
//     and the palette opened after the zoom readout is under it.
//   - The overlays opened on a press or a hover (the context menu, the date
//     picker, the popovers and the tooltips) rank over everything and say
//     nothing: they open last, above what is up.
//
// What it cannot order: an overlay that opens under a dialog already ranked
// over the rung it raises (Preferences opening over the palette) puts the
// rung over that dialog too. Nothing in the app opens one so.

// layerRank is where an overlay stacks, among the rungs.
type layerRank int

const (
	// underToasts: Preferences, What's New, Credits, the report form and
	// the playlist dialogs.
	underToasts layerRank = iota
	// overToasts: the palette and the sign-out confirm, under the zoom
	// readout.
	overToasts
	layerRanks
)

// layerOpens counts the openings of the overlays of each rank. Written as
// an overlay's layer is made, inside a view, so it is an owned write.
type layerOpens [layerRanks]uint64

func newLayerOpens() *ui.Signal[layerOpens] { return ui.NewSignal(layerOpens{}).OwnedWrite() }

// opened notes an overlay of rank r opened: called inside its layer, which
// MyGo has put on top before it makes the layer's elements. The rungs over
// it open again after it, in the same flush.
func (s *Shell) opened(r layerRank) {
	o := s.layerOpens.Peek()
	o[r]++
	s.layerOpens.Set(o)
}

// shellLayers makes the rungs: the toast stack, and over it the zoom
// readout. Each opens again when an overlay ranked under it opens; the
// readout is inside the toasts' rung, so it opens again after them.
func (s *Shell) shellLayers() {
	toasts, zoom := s.toastStack(), s.zoomHud()
	ui.DynamicOn(func() uint64 { return s.layerOpens.Get()[underToasts] }, func(uint64) {
		toasts()
		ui.DynamicOn(func() uint64 { return s.layerOpens.Get()[overToasts] }, func(uint64) {
			zoom()
		})
	})
}
