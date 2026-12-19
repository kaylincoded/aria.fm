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
// and is nil for the states that offer nothing to do.
func (s *Shell) emptyState(key string, glyph *ui.SVG, size float32, title, hint string, action func()) {
	k := &s.k
	ui.Column().Key(key).Style(style.Padding(64, 24, 64, 24), style.Gap(12), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if glyph != nil {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(glyph).Style(style.FontSize(size), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.4)))
		}
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textSM.on(ui.Text(title)).Style(style.TextColor(theme.WithAlpha(k.Foreground, 0.8)), style.TextAlign(style.Center))
		if hint != "" {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text(hint)).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)), style.MaxWidth(384), style.LineHeight(1.625), style.TextAlign(style.Center))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if action != nil {
			ui.Column().Key("action").Style(style.Margin(4, 0, 0, 0), style.Align(style.Center)).Children(action)
		}
	})
}
