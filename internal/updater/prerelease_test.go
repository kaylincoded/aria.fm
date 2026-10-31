package updater

import "testing"

// A release candidate must not be offered to people who did not ask for one
// (aria.fm-8l18), so parseSemver must keep the suffix.

func TestParseSemverKeepsThePreReleaseSuffix(t *testing.T) {
	cases := []struct {
		in                  string
		major, minor, patch int
		pre                 string
	}{
		{"v0.7.5", 0, 7, 5, ""},
		{"0.7.5", 0, 7, 5, ""},
		{"v0.7.5-rc1", 0, 7, 5, "rc1"},
		{"v0.7.5-rc.2", 0, 7, 5, "rc.2"},
		{"0.0.0-dev", 0, 0, 0, "dev"},
		{"v1.2.3+build.7", 1, 2, 3, "build.7"},
		{"v0.7.4-83-g51836e1", 0, 7, 4, "83-g51836e1"}, // git describe
		{"garbage", 0, 0, 0, ""},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			got := parseSemver(c.in)
			if got.major != c.major || got.minor != c.minor || got.patch != c.patch {
				t.Fatalf("got %d.%d.%d, want %d.%d.%d",
					got.major, got.minor, got.patch, c.major, c.minor, c.patch)
			}
			if got.pre != c.pre {
				t.Fatalf("pre = %q, want %q", got.pre, c.pre)
			}
		})
	}
}

// offered is the release policy for an install on its default channel:
// would a check that finds only candidate offer it?
func offered(candidate, installed string) bool {
	_, newer := pickRelease([]gitlabRelease{{TagName: candidate}}, parseSemver(installed), EffectiveChannel("", installed))
	return newer
}

func TestTheDefaultChannelIsAReleasePolicy(t *testing.T) {
	cases := []struct {
		name, candidate, installed string
		want                       bool
	}{
		// The case this exists for.
		{"an rc is not offered to a stable install", "v0.7.5-rc1", "0.7.4", false},
		{"nor is an rc of a much later version", "v9.9.9-rc1", "0.7.4", false},

		// Ordinary stable updates still work.
		{"patch bump", "v0.7.5", "0.7.4", true},
		{"minor bump", "v0.8.0", "0.7.4", true},
		{"major bump", "v1.0.0", "0.9.9", true},
		{"same version is not an update", "v0.7.4", "0.7.4", false},
		{"older is not an update", "v0.7.3", "0.7.4", false},

		// Someone who opted into a pre-release gets everything newer,
		// which is what makes an rc testable by its testers.
		{"an rc install is offered the next rc", "v0.7.5-rc2", "0.7.5-rc1", true},
		{"an rc install is not offered an older rc", "v0.7.5-rc1", "0.7.5-rc2", false},
		{"an rc install is offered the final release", "v0.7.5", "0.7.5-rc1", true},
		{"a dev build is offered a stable release", "v0.7.4", "0.0.0-dev", true},
		{"a dev build is offered an rc", "v0.7.5-rc1", "0.0.0-dev", true},

		// A git-describe version counts as a pre-release: it is a build
		// between tags, so it should see what is newer.
		{"a between-tags build is offered the release", "v0.7.5", "0.7.4-83-g51836e1", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := offered(c.candidate, c.installed)
			if got != c.want {
				t.Fatalf("offered(%s, %s) = %v, want %v",
					c.candidate, c.installed, got, c.want)
			}
		})
	}
}

// An rc is not an update to its own release, but the release IS an update to
// the rc, or testers are stranded on the candidate.
func TestFinalReleaseSupersedesItsOwnCandidate(t *testing.T) {
	if !offered("v0.7.5", "0.7.5-rc1") {
		t.Error("the final release is not offered to someone running its rc")
	}
	if offered("v0.7.5-rc1", "0.7.5") {
		t.Error("the rc is offered to someone already on the final release")
	}
}
