package platform

import (
	"os"
	"slices"
	"testing"

	"aria.fm/internal/profile"
)

func TestTheProfileOption(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
		env  string
		want string
		ok   bool
	}{
		{"none", nil, "", "", true},
		{"from the environment", nil, "test", "test", true},
		{"a value after =", []string{"-profile=test"}, "", "test", true},
		{"a value of its own", []string{"--profile", "test"}, "", "test", true},
		{"over the environment", []string{"-profile", "two"}, "one", "two", true},
		// Never the default profile instead: that is another account.
		{"no name", []string{"-profile"}, "", "", false},
		{"an empty name", []string{"-profile="}, "one", "one", false},
		{"an option for a name", []string{"-profile", "--fixture"}, "", "", false},
		{"a path", []string{"-profile", "../x"}, "", "", false},
		{"a bad name in the environment", nil, "No", "No", false},
	} {
		t.Setenv(profile.Env, c.env)
		err := UseProfile(ParseArgs(c.args))
		if (err == nil) != c.ok || os.Getenv(profile.Env) != c.want {
			t.Errorf("%s: %q, %v", c.name, os.Getenv(profile.Env), err)
		}
	}
	// The option takes its value and nothing else.
	a := ParseArgs([]string{"-profile", "test", "-fixture", "--other"})
	if !a.Fixture || a.Profile != "test" || !slices.Equal(a.Ignored, []string{"--other"}) {
		t.Errorf("parsed %+v", a)
	}
}
