package platform

import (
	"aria.fm/internal/profile"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"aria.fm/app"
)

// LaunchArgs is what main takes from the command line.
type LaunchArgs struct {
	// Fixture: canned data instead of the real player.
	Fixture bool
	// Profile is the -profile option's value; ProfileSet is whether it was
	// given at all.
	Profile    string
	ProfileSet bool
	// version and help print and exit before anything starts.
	version, help bool
	// Ignored are the options the app doesn't know, for the log.
	Ignored []string
}

// ParseArgs reads the options main knows and passes over the rest. The
// flag package's default set exits with status 2 on an option it doesn't
// know, before a window opens: a launcher carried over from the Electron
// build with Chromium switches (`aria --ozone-platform-hint=auto`) started
// nothing, and from a desktop entry said nothing either
// (aria.fm-i24e.19.51). What isn't an option is left alone: MyGo hands a
// second launch's arguments to the first instance.
func ParseArgs(args []string) LaunchArgs {
	var a LaunchArgs
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		name, ok := strings.CutPrefix(arg, "-")
		if !ok || name == "" {
			continue
		}
		name = strings.TrimPrefix(name, "-")
		name, value, hasValue := strings.Cut(name, "=")
		if name == "profile" {
			// The one option with a value: -profile=test or -profile test.
			if !hasValue && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				value = args[i]
			}
			a.Profile, a.ProfileSet = value, true
			continue
		}
		on := true
		if hasValue {
			v, err := strconv.ParseBool(value)
			if err != nil {
				a.Ignored = append(a.Ignored, arg)
				continue
			}
			on = v
		}
		switch name {
		case "fixture":
			a.Fixture = on
		case "version":
			a.version = on
		case "h", "help":
			a.help = on
		default:
			a.Ignored = append(a.Ignored, arg)
		}
	}
	return a
}

// UseProfile makes the profile the command line asks for this run's, over
// $ARIA_PROFILE, or says why it can't be. It refuses rather than start the
// default profile, which is another account.
func UseProfile(a LaunchArgs) error {
	name := os.Getenv(profile.Env)
	if a.ProfileSet {
		if name = a.Profile; name == "" {
			return errors.New("-profile needs a name, as in -profile test")
		}
	}
	if err := profile.Check(name); err != nil {
		return err
	}
	return os.Setenv(profile.Env, name)
}

// AnswerArgs prints what --version or --help asks for and reports whether
// that was all the launch was for.
func AnswerArgs(a LaunchArgs, out io.Writer) bool {
	switch {
	case a.help:
		_, _ = fmt.Fprintf(out, "aria.fm %s\n\nUsage: aria-fm [options]\n\n"+
			"  --fixture        show canned data instead of the real player\n"+
			"  --profile NAME   run with a separate account, settings and history\n"+
			"  --version        print the version and exit\n"+
			"  --help           print this and exit\n\n"+
			"Options aria.fm doesn't know are ignored.\n", app.Version())
		return true
	case a.version:
		_, _ = fmt.Fprintf(out, "aria.fm %s\n", app.Version())
		return true
	}
	return false
}
