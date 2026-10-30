package main

import "github.com/egoist/mygo/ui"

// EmptyState.tsx: the centered icon, title, hint and optional action every
// list shows when it has nothing to show.
//
// glyph is drawn at size DIPs; action draws whatever sits under the hint,
// and is nil for the states that offer nothing to do.
func (s *shell) emptyState(c *ui.Context, key string, glyph *ui.SVG, size float32, title, hint string, action func()) {
	k := &s.k
	ui.Column(c.Key(key)).PaddingY(64).PaddingX(24).Gap(12).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		if glyph != nil {
			ui.Icon(c, glyph).FontSize(size).TextColor(withAlpha(k.mutedForeground, 0.4))
		}
		ui.Text(c, title).FontSize(textSM).TextColor(withAlpha(k.foreground, 0.8)).TextAlign(ui.Center)
		if hint != "" {
			ui.Text(c, hint).FontSize(textXS).TextColor(withAlpha(k.mutedForeground, 0.6)).
				MaxWidth(384).LineHeight(1.625).TextAlign(ui.Center)
		}
		if action != nil {
			ui.Column(c.Key("action")).Margin(4, 0, 0, 0).AlignItems(ui.Center).Children(action)
		}
	})
}
