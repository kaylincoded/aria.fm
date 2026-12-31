// Package profile names one of several aria.fm installs run side by side by
// one user: each has its own account, settings, caches, history, keyring
// entries, log, single-instance lock and Connect device (aria.fm-lvd1).
//
// The profile is $ARIA_PROFILE, which the app's -profile option sets. With
// none, every name is what it was before profiles existed. Whatever names
// something the user has one of takes the name from here.
package profile

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// Env is the variable that picks the profile.
const Env = "ARIA_PROFILE"

const app = "aria.fm"

// The name goes into file paths, a keyring service and a D-Bus name.
var valid = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$`)

// Check reports why name can't be a profile. "" is the default profile.
func Check(name string) error {
	if name == "" || valid.MatchString(name) {
		return nil
	}
	return fmt.Errorf("profile name %q: use up to 32 lowercase letters, digits and dashes, not starting or ending with a dash", name)
}

// Name is the profile of this run, "" for the default one. A name Check
// refuses panics: the app and boot.Open refuse it first with a message, and
// a tool that skipped that must not fall back to the default account.
func Name() string {
	name := os.Getenv(Env)
	if err := Check(name); err != nil {
		panic(fmt.Sprintf("$%s: %v", Env, err))
	}
	return name
}

// ID names the install to the system: its directories, keyring service and
// single-instance lock. "aria.fm", or "aria.fm-<name>".
func ID() string {
	if n := Name(); n != "" {
		return app + "-" + n
	}
	return app
}

// Title names the install to people: "aria.fm", or "aria.fm (<name>)".
func Title() string {
	if n := Name(); n != "" {
		return app + " (" + n + ")"
	}
	return app
}

// BusSuffix is the install's part of its MPRIS bus name: "aria", or
// "aria_<name>", as D-Bus discourages dashes there.
func BusSuffix() string {
	if n := Name(); n != "" {
		return "aria_" + strings.ReplaceAll(n, "-", "_")
	}
	return "aria"
}
