//go:build linux

package mpris

import "testing"

// OpenUri does nothing (no OpenURI callback is wired), so no URI scheme is
// advertised: advertising one promised something the app doesn't do
// (aria.fm-lf48.3.1).
func TestNoURISchemesAdvertised(t *testing.T) {
	root := propSpec("aria", State{}, Callbacks{})["org.mpris.MediaPlayer2"]
	got, ok := root["SupportedUriSchemes"].Value.([]string)
	if !ok {
		t.Fatalf("SupportedUriSchemes is %T", root["SupportedUriSchemes"].Value)
	}
	if len(got) != 0 {
		t.Errorf("SupportedUriSchemes = %v, want none", got)
	}
}
