package profile

import (
	"strings"
	"testing"
)

func TestTheDefaultProfileKeepsTodaysNames(t *testing.T) {
	t.Setenv(Env, "")
	if ID() != "aria.fm" || Title() != "aria.fm" || BusSuffix() != "aria" {
		t.Errorf("got %q, %q, %q", ID(), Title(), BusSuffix())
	}
}

func TestANamedProfileHasItsOwnNames(t *testing.T) {
	t.Setenv(Env, "test-2")
	if ID() != "aria.fm-test-2" || Title() != "aria.fm (test-2)" || BusSuffix() != "aria_test_2" {
		t.Errorf("got %q, %q, %q", ID(), Title(), BusSuffix())
	}
}

func TestOnlySafeNamesAreProfiles(t *testing.T) {
	for _, ok := range []string{"", "a", "test", "test-2", "2", strings.Repeat("a", 32)} {
		if err := Check(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"Test", "../main", "a/b", ".", "-a", "a-", "a b", "a_b", "é", "a\n", strings.Repeat("a", 33)} {
		if Check(bad) == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

func TestABadNameNeverMeansTheDefaultProfile(t *testing.T) {
	t.Setenv(Env, "../main")
	defer func() {
		if recover() == nil {
			t.Error("a bad name was passed over")
		}
	}()
	ID()
}
