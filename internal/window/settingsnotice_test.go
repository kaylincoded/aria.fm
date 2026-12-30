package window

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/settings"
)

// noticeFor is what main does with a settings directory: the store boot
// opens, the app over it, and the shell told what the store had to do.
func noticeFor(t *testing.T, dir string, signedIn bool) (*Shell, *ui.Tester, *settings.Recovery) {
	t.Helper()
	RegisterFonts()
	a := app.New(nil, nil, nil, nil, nil, "", settings.Open(dir))
	newFlight()
	s := newShell(newFixture(), func(fn func()) { testUpdates <- fn })
	testShell = s
	settlesFor(t)
	tt, start := newTesterNow(t, s.view, 1280, 800)
	rec := a.SettingsRecovery()
	s.post(func() {
		if signedIn {
			loadFixture(s, start, false)
		}
		s.noticeSettings(rec)
		s.touch()
	})
	settle(tt)
	checksReactivity(t, tt)
	return s, tt, rec
}

func toastTexts(tt *ui.Tester, prefix string) []string {
	var out []string
	for _, x := range tt.Texts() {
		if strings.HasPrefix(x, prefix) {
			out = append(out, x)
		}
	}
	return out
}

// A settings.json that cannot be loaded: the app comes up on the defaults
// and says so once, in the window, naming where the old file went
// (aria.fm-i24e.19.13). Signed out too, where the stage is all there is.
func TestUnloadableSettingsAreAnnouncedOnce(t *testing.T) {
	for _, signedIn := range []bool{true, false} {
		dir := t.TempDir()
		const body = `{"cache":{"audio_limit_bytes":"8GiB"}}`
		if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		s, tt, rec := noticeFor(t, dir, signedIn)
		if rec == nil || rec.MovedTo == "" {
			t.Fatalf("signedIn=%v: Recovery = %+v", signedIn, rec)
		}
		name := "settings-notice-stage"
		if signedIn {
			name = "settings-notice"
		}
		shot(t, tt, name)
		got := toastTexts(tt, "Your settings file couldn't be read")
		if len(got) != 1 {
			t.Fatalf("signedIn=%v: %d notices on screen, want one: %q", signedIn, len(got), tt.Texts())
		}
		if !strings.Contains(got[0], rec.MovedTo) || !strings.Contains(got[0], "aria.fm started from the defaults") {
			t.Errorf("the notice doesn't say where the old file went (%s): %q", rec.MovedTo, got[0])
		}
		if kept, _ := os.ReadFile(rec.MovedTo); string(kept) != body {
			t.Errorf("the file the notice names holds %q, want %q", kept, body)
		}
		// It stays until it is dismissed: a sticky toast has no countdown
		// (aria.fm-lyq1; it went 8s after the first sign of the listener).
		tt.Advance(time.Minute)
		settle(tt)
		if len(toastTexts(tt, "Your settings file couldn't be read")) != 1 {
			t.Errorf("signedIn=%v: the notice left before anyone dismissed it", signedIn)
		}
		if len(s.toasts.items) == 1 {
			handled(s, tt, func() { s.dismissToast(s.toasts.items[0].id) })
		}
		settle(tt)
		if n := len(toastTexts(tt, "Your settings file couldn't be read")); n != 0 {
			t.Errorf("signedIn=%v: the notice is still up after it was dismissed", signedIn)
		}
		// The next launch loads the defaults that were written: nothing to say.
		if _, tt2, rec2 := noticeFor(t, dir, signedIn); rec2 != nil || len(tt2.Texts()) == 0 ||
			len(toastTexts(tt2, "Your settings file")) != 0 {
			t.Errorf("signedIn=%v: second launch: Recovery %+v, notice %q", signedIn, rec2, toastTexts(tt2, "Your settings file"))
		}
	}
}

// A config dir that cannot be written: the app runs, and says its settings
// won't be kept.
func TestUnwritableConfigDirIsAnnounced(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores directory modes")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(dir, 0o755) }()
	_, tt, rec := noticeFor(t, dir, true)
	if rec == nil || !rec.Unsaved {
		t.Fatalf("Recovery = %+v", rec)
	}
	shot(t, tt, "settings-notice-unwritable")
	got := toastTexts(tt, "aria.fm can't write its settings to "+dir)
	if len(got) != 1 || !strings.Contains(got[0], "changes won't be saved") {
		t.Errorf("no notice for a config dir that can't be written: %q", tt.Texts())
	}
}

func TestSettingsNoticeText(t *testing.T) {
	for _, c := range []struct {
		name string
		rec  *settings.Recovery
		want []string
	}{
		{"nothing happened", nil, nil},
		{"loaded", &settings.Recovery{Path: "/c/aria.fm/settings.json"}, nil},
		{"moved aside", &settings.Recovery{Path: "/c/aria.fm/settings.json", Unreadable: true, MovedTo: "/c/aria.fm/settings.unreadable-1.json"},
			[]string{"couldn't be read", "started from the defaults", "kept at /c/aria.fm/settings.unreadable-1.json"}},
		{"moved aside, then no write", &settings.Recovery{Path: "/c/aria.fm/settings.json", Unreadable: true, MovedTo: "/c/aria.fm/settings.unreadable-1.json", Unsaved: true},
			[]string{"kept at /c/aria.fm/settings.unreadable-1.json", "Changes won't be saved", "can't write to /c/aria.fm"}},
		{"could not be moved", &settings.Recovery{Path: "/c/aria.fm/settings.json", Unreadable: true, Unsaved: true},
			[]string{"couldn't be read or moved aside", "won't save changes", "untouched at /c/aria.fm/settings.json"}},
		{"unwritable", &settings.Recovery{Path: "/c/aria.fm/settings.json", Unsaved: true},
			[]string{"can't write its settings to /c/aria.fm.", "changes won't be saved"}},
		{"no config dir", &settings.Recovery{Unsaved: true},
			[]string{"couldn't find a place to keep its settings", "changes won't be saved"}},
	} {
		got := settingsNoticeText(c.rec)
		if len(c.want) == 0 && got != "" {
			t.Errorf("%s: said %q, want nothing", c.name, got)
		}
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q lacks %q", c.name, got, w)
			}
		}
		if strings.Contains(strings.ReplaceAll(got, "aria.fm", ""), "aria") {
			t.Errorf("%s: bare product name in %q", c.name, got)
		}
	}
}
