package window

import (
	"errors"
	"strings"
	"testing"

	ariafm "aria.fm"
)

// About reaches the third-party notices (aria.fm-i24e.19.52): the row is in
// the definition list, and its button opens them once. About listed only
// the app's own license, and no package carried anyone else's.
func TestAboutOpensTheNotices(t *testing.T) {
	opened := 0
	openNotices = func() error { opened++; return nil }
	t.Cleanup(func() { openNotices = nil })

	_, tt, _ := openPrefs(t, 1280, 800)
	if err := tt.Click("About"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	shot(t, tt, "about-notices-1280")
	for _, want := range []string{"License", "MIT", "Third-party notices", "View"} {
		if !tt.HasText(want) {
			t.Fatalf("About lacks %q: %q", want, tt.Texts())
		}
	}
	// The row sits in the list, between License and Privacy.
	lic, _ := tt.Find("License")
	row, _ := tt.Find("Third-party notices")
	priv, _ := tt.Find("Privacy")
	if !(lic.Y < row.Y && row.Y < priv.Y) || row.X != lic.X {
		t.Errorf("rows: License %+v, notices %+v, Privacy %+v", lic, row, priv)
	}
	if err := tt.Click("View third-party notices"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if opened != 1 {
		t.Errorf("the notices were opened %d times, want 1", opened)
	}
}

// A viewer that can't be started says so, in a toast.
func TestNoticesFailureToasts(t *testing.T) {
	openNotices = func() error { return errors.New("no application is registered for text files") }
	t.Cleanup(func() { openNotices = nil })

	_, tt, _ := openPrefs(t, 1280, 800)
	if err := tt.Click("About"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("View third-party notices"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if want := "Could not open the notices: no application is registered for text files"; !tt.HasText(want) {
		t.Errorf("no toast %q: %q", want, tt.Texts())
	}
}

// What About opens is what the executable carries, not an empty file.
func TestTheExecutableCarriesTheNotices(t *testing.T) {
	if len(ariafm.Notices) < 10_000 || !strings.HasPrefix(ariafm.Notices, "aria.fm: third-party notices\n") {
		t.Fatalf("the embedded notices are %d bytes and begin %q", len(ariafm.Notices), firstLine(ariafm.Notices))
	}
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
