package window

import (
	"path/filepath"

	"aria.fm/internal/settings"
)

// settingsNoticeText says, in the app, what the settings store did instead
// of loading settings.json, and where the old file is (aria.fm-i24e.19.13).
// Empty when there is nothing to say.
func settingsNoticeText(r *settings.Recovery) string {
	if r == nil {
		return ""
	}
	switch {
	case r.Unreadable && r.MovedTo != "":
		msg := "Your settings file couldn't be read, so aria.fm started from the defaults. The old file is kept at " + r.MovedTo
		if r.Unsaved {
			msg += ". Changes won't be saved: aria.fm can't write to " + filepath.Dir(r.Path)
		}
		return msg
	case r.Unreadable:
		return "Your settings file couldn't be read or moved aside. aria.fm is running on the defaults and won't save changes. The file is untouched at " + r.Path
	case r.Unsaved && r.Path == "":
		return "aria.fm couldn't find a place to keep its settings. It's running on the defaults, and changes won't be saved."
	case r.Unsaved:
		return "aria.fm can't write its settings to " + filepath.Dir(r.Path) + ". It's running on the defaults, and changes won't be saved."
	}
	return ""
}

// noticeSettings shows that once: a toast that waits for the listener
// before it starts counting, so one raised at launch isn't gone before the
// window is looked at.
func (s *Shell) noticeSettings(r *settings.Recovery) {
	s.toastSticky(settingsNoticeText(r), toastWarn, "")
}
