package updater

import (
	"os"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// The release job in .gitlab-ci.yml decides what a release is named. pickAsset
// decides what this install will accept. Nothing related the two, so when CI
// grew mac dmgs the matcher went on failing silently and nothing noticed —
// twice, counting the AppImage case (aria.fm-bwq, then aria.fm-dsvh).
//
// TestPickAssetDarwinFindsNothing promised to be that tripwire: "the day a
// release grows a darwin-named asset this test fails". It never did, because
// it hardcoded three asset names from v0.6.0 instead of reading what CI
// publishes. A gate whose input is frozen cannot detect a change in that input.
//
// This file derives the names from .gitlab-ci.yml. If CI renames an asset, the
// derivation changes and the expectations below have to be revisited
// (aria.fm-djul).

const ciFile = "../../.gitlab-ci.yml"

// tagFixture is the release tag the derived names are rendered with.
const tagFixture = "v9.9.9"

var (
	assetVar   = regexp.MustCompile(`(?m)^\s*-\s*([A-Z_]+)="([^"]*\$\{CI_COMMIT_TAG[^"]*)"`)
	aliasLink  = regexp.MustCompile(`\\"name\\":\\"([^"\\]*\(latest alias\))\\"`)
	assetOrder = []string{"TARBALL", "APPIMAGE", "WIN", "ARM_TARBALL", "ARM_APPIMAGE", "ARM_DMG", "UNI_DMG"}
)

// releaseAssetNames renders the asset filenames the release job publishes,
// plus the alias link names, for a given tag.
func releaseAssetNames(t *testing.T) (files map[string]string, aliases []string) {
	t.Helper()
	src, err := os.ReadFile(ciFile)
	if err != nil {
		t.Fatalf("read %s: %v", ciFile, err)
	}
	text := string(src)

	wanted := map[string]bool{}
	for _, k := range assetOrder {
		wanted[k] = true
	}

	files = map[string]string{}
	for _, m := range assetVar.FindAllStringSubmatch(text, -1) {
		name, tmpl := m[1], m[2]
		// The release job also builds registry URLs from the tag; only the
		// artifact filenames are asset names.
		if !wanted[name] {
			continue
		}
		// ${CI_COMMIT_TAG} is the tag; ${CI_COMMIT_TAG#v} is it without the
		// leading v. Those are the only two forms the job uses.
		rendered := strings.ReplaceAll(tmpl, "${CI_COMMIT_TAG#v}", strings.TrimPrefix(tagFixture, "v"))
		rendered = strings.ReplaceAll(rendered, "${CI_COMMIT_TAG}", tagFixture)
		if strings.Contains(rendered, "$") {
			t.Fatalf("%s=%q still holds an unexpanded variable; the derivation needs updating", name, rendered)
		}
		if _, dup := files[name]; !dup {
			files[name] = rendered
		}
	}
	for _, m := range aliasLink.FindAllStringSubmatch(text, -1) {
		aliases = append(aliases, m[1])
	}
	sort.Strings(aliases)
	return files, aliases
}

// The derivation itself has to be checked, or a regex that silently matches
// nothing would make every test below pass vacuously.
func TestReleaseAssetNamesDerivationWorks(t *testing.T) {
	files, aliases := releaseAssetNames(t)
	for _, want := range assetOrder {
		if files[want] == "" {
			t.Errorf("no asset name derived for %s — .gitlab-ci.yml changed shape", want)
		}
	}
	if len(aliases) < 5 {
		t.Errorf("derived %d alias link names, expected at least 5: %v", len(aliases), aliases)
	}
}

// fixtureRelease builds a release carrying exactly what CI publishes, in the
// order the GitLab API returns it: aliases come back before the versioned
// links, which is load-bearing — pickAsset returns the first match, so any
// future name-based widening would select an alias whose .minisig does not
// exist (w3-release-integrity's "alias links are a trap").
func fixtureRelease(t *testing.T) gitlabRelease {
	t.Helper()
	files, aliases := releaseAssetNames(t)
	var r gitlabRelease
	add := func(name string) {
		r.Assets.Links = append(r.Assets.Links, struct {
			Name           string `json:"name"`
			URL            string `json:"url"`
			DirectAssetURL string `json:"direct_asset_url"`
		}{
			Name: name,
			URL:  "https://gitlab.com/cmdly/aria.fm/-/releases/" + tagFixture + "/downloads/" + name,
		})
	}
	for _, a := range aliases {
		add(a)
	}
	for _, k := range assetOrder {
		if files[k] != "" {
			add(files[k])
		}
	}
	return r
}

// installShape is one way aria.fm is installed, and what pickAsset currently
// resolves for it against a real release.
type installShape struct {
	name     string
	goos     string
	goarch   string
	appImage string // value of $APPIMAGE, empty for a non-AppImage install
	// wantSubstr is what the resolved URL must contain. Empty means nothing
	// resolves — and every empty entry must carry a gap explaining why, so a
	// silent failure cannot be mistaken for an intentional one.
	wantSubstr string
	gap        string
}

// TestAssetResolution is the tripwire the old darwin test claimed to be. It
// asserts what every shipped install shape resolves to, against the names CI
// actually publishes.
//
// Three shapes resolve to nothing today. That is a live defect, not a design:
// both are recorded against aria.fm-dsvh and fixed by w3-release-integrity-07,
// which replaces substring matching with a signed manifest. Until then this
// test pins the broken state *explicitly and by name*, so the failure is
// written down instead of being indistinguishable from being up to date.
func TestAssetResolution(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("pickAsset branches on runtime.GOOS for windows, bypassing assetMatch")
	}
	r := fixtureRelease(t)

	shapes := []installShape{
		{
			name: "linux AppImage x86_64", goos: "linux", goarch: "amd64",
			appImage:   "/opt/aria.fm.AppImage",
			wantSubstr: "aria.fm-9.9.9.AppImage",
		},
		{
			name: "linux AppImage arm64", goos: "linux", goarch: "arm64",
			appImage:   "/opt/aria.fm-arm64.AppImage",
			wantSubstr: "aria.fm-9.9.9-arm64.AppImage",
		},
		{
			name: "linux tarball x86_64", goos: "linux", goarch: "amd64",
			gap: "aria.fm-dsvh: the tarball is excluded as an archive and no other " +
				"linux-named asset is applyable, so a tarball install silently finds nothing",
		},
		{
			name: "macOS arm64", goos: "darwin", goarch: "arm64",
			gap: "aria.fm-dsvh: release links are named 'mac', the matcher looks for " +
				"'darwin', so no link ever matches",
		},
		{
			name: "macOS universal", goos: "darwin", goarch: "amd64",
			gap: "aria.fm-dsvh: as above — and a dmg cannot be rename-swapped over " +
				"a .app bundle even once it resolves (w3-release-integrity-11)",
		},
	}

	for _, s := range shapes {
		t.Run(s.name, func(t *testing.T) {
			// isAppImageInstall() is gated on runtime.GOOS == "linux", so an
			// AppImage case cannot be simulated anywhere else: APPIMAGE is set,
			// the guard still says no, and pickAsset takes the generic branch.
			// Same reason the whole test skips on windows. Found by running the
			// darwin P0 gate, where these were the only two red rows in the
			// suite (aria.fm-c0s3).
			if s.appImage != "" && runtime.GOOS != "linux" {
				t.Skipf("AppImage installs exist only on linux; runtime.GOOS is %s", runtime.GOOS)
			}
			defer env(t, "APPIMAGE", s.appImage)()
			oldAsset, oldArch := assetMatch, archMatch
			assetMatch, archMatch = s.goos, s.goarch
			defer func() { assetMatch, archMatch = oldAsset, oldArch }()

			got := pickAsset(r)

			if s.wantSubstr == "" {
				if s.gap == "" {
					t.Fatal("a shape that resolves nothing must carry a gap explaining why")
				}
				if got != "" {
					t.Fatalf("resolves %q now — the gap is closed, so remove it from this "+
						"table and assert the real expectation instead.\ngap was: %s", got, s.gap)
				}
				t.Logf("KNOWN GAP — %s", s.gap)
				return
			}
			if got == "" {
				t.Fatalf("resolved nothing; expected a URL containing %q.\n"+
					"If CI renamed an asset, this is the rename breaking self-update.", s.wantSubstr)
			}
			if !strings.Contains(got, s.wantSubstr) {
				t.Fatalf("resolved %q, want a URL containing %q", got, s.wantSubstr)
			}
		})
	}
}

// Alias links are returned by the API before the versioned ones, and their
// URLs are version-less. A future name-based widening that returns the first
// match would pick an alias, and derive a .minisig URL that does not exist.
// Pinning the ordering keeps that trap visible to whoever writes the fix.
func TestAliasLinksPrecedeVersionedLinks(t *testing.T) {
	r := fixtureRelease(t)
	lastAlias, firstVersioned := -1, -1
	for i, l := range r.Assets.Links {
		if strings.Contains(l.Name, "(latest alias)") {
			lastAlias = i
		} else if firstVersioned < 0 {
			firstVersioned = i
		}
	}
	if lastAlias < 0 || firstVersioned < 0 {
		t.Fatal("fixture has no alias or no versioned links")
	}
	if firstVersioned < lastAlias {
		t.Fatal("fixture ordering no longer matches the API's (aliases first)")
	}
}
