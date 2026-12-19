package window

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// EmptyState.tsx: the centered icon, title, hint and optional action every
// list shows when it has nothing to show.
//
// glyph is drawn at size DIPs; action draws whatever sits under the hint,
// and is nil for the states that offer nothing to do. All of them are fixed
// for the element's life: a caller whose state moves makes it anew.
func (s *Shell) emptyState(key string, glyph *ui.SVG, size float32, title, hint string, action func()) {
	k := &s.k
	ui.Column().Key(key).Style(style.Padding(64, 24, 64, 24), style.Gap(12), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		if glyph != nil {
			ui.Icon(glyph).Style(style.FontSize(size), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.4) })))
		}
		textSM.on(ui.Text(title)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.8) })), style.TextAlign(style.Center))
		if hint != "" {
			textXS.on(ui.Text(hint)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.6) })), style.MaxWidth(384), style.LineHeight(1.625), style.TextAlign(style.Center))
		}
		if action != nil {
			ui.Column().Key("action").Style(style.Margin(4, 0, 0, 0), style.Align(style.Center)).Children(action)
		}
	})
}
