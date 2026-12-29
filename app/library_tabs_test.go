package app

import (
	"slices"
	"testing"

	"aria.fm/internal/settings"
)

func TestHidingLibraryTabs(t *testing.T) {
	st := settings.Open(t.TempDir())
	a := &App{settings: st}
	if err := a.SetLibraryTabHidden("nope", true); err == nil {
		t.Error("a tab there is none of was hidden")
	}
	for _, tab := range settings.LibraryTabs[1:] {
		if err := a.SetLibraryTabHidden(tab, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.SetLibraryTabHidden(settings.LibraryTabs[0], true); err == nil {
		t.Error("the last tab was hidden")
	}
	if err := a.SetLibraryTabHidden("podcasts", false); err != nil {
		t.Fatal(err)
	}
	if got := st.Get().UI.HiddenLibraryTabs; slices.Contains(got, "podcasts") || len(got) != len(settings.LibraryTabs)-2 {
		t.Errorf("hidden: %v", got)
	}
}
