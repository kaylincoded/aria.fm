package updater

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// releasesServer serves the GitLab releases list in the order given, newest
// first as the API does, with no assets and no manifests: what a check
// decides is visible in UpdateInfo.Version and Status alone.
func releasesServer(t *testing.T, tags ...string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/releases" {
			http.NotFound(w, r)
			return
		}
		if got := r.URL.Query().Get("per_page"); got != "20" {
			t.Errorf("per_page=%q: a check must read past the newest release", got)
		}
		rels := make([]map[string]any, 0, len(tags))
		for _, tag := range tags {
			rels = append(rels, map[string]any{"tag_name": tag, "assets": map[string]any{"links": []any{}}})
		}
		_ = json.NewEncoder(w).Encode(rels)
	}))
	t.Cleanup(srv.Close)
	old := projectAPI
	projectAPI = srv.URL
	t.Cleanup(func() { projectAPI = old })
}

// The bug (aria.fm-pekr.1): a candidate published after a stable fix hid
// the fix from a stable install that had not checked in between, which
// then reported "up to date".
func TestACandidateDoesNotHideAStableUpdate(t *testing.T) {
	releasesServer(t, "v0.9.0-rc1", "v0.8.2", "v0.8.1")
	info, err := CheckForUpdate(context.Background(), "0.8.1")
	if err != nil {
		t.Fatal(err)
	}
	if info.Status == StatusUpToDate || info.Version != "v0.8.2" {
		t.Fatalf("0.8.1 with v0.8.2 out: status %q, version %q", info.Status, info.Version)
	}
}

// Up to date reports the newest release this install may run, not a
// candidate it will never be offered.
func TestUpToDateNamesTheNewestStableRelease(t *testing.T) {
	releasesServer(t, "v0.9.0-rc1", "v0.8.2")
	info, err := CheckForUpdate(context.Background(), "0.8.2")
	if err != nil {
		t.Fatal(err)
	}
	if info.Status != StatusUpToDate || info.Version != "v0.8.2" {
		t.Fatalf("status %q, version %q", info.Status, info.Version)
	}
}

func TestPickReleaseOrdersByVersionNotPublishDate(t *testing.T) {
	rels := func(tags ...string) []gitlabRelease {
		out := make([]gitlabRelease, len(tags))
		for i, tag := range tags {
			out[i].TagName = tag
		}
		return out
	}
	cases := []struct {
		name      string
		tags      []string
		installed string
		want      string
		newer     bool
	}{
		{"a fix published after a later minor is not chosen over it",
			[]string{"v0.8.3", "v0.9.0", "v0.8.2"}, "0.8.2", "v0.9.0", true},
		{"stable install skips candidates", []string{"v0.9.0-rc2", "v0.9.0-rc1", "v0.8.2"}, "0.8.1", "v0.8.2", true},
		{"stable install, nothing newer", []string{"v0.9.0-rc1", "v0.8.2"}, "0.8.2", "v0.8.2", false},
		{"rc install gets its final", []string{"v0.9.0", "v0.9.0-rc2"}, "0.9.0-rc2", "v0.9.0", true},
		{"rc install is not moved to an older stable", []string{"v0.8.3", "v0.9.0-rc1"}, "0.9.0-rc1", "v0.9.0-rc1", false},
		{"only candidates out: report the newest", []string{"v0.9.0-rc1"}, "0.8.2", "v0.9.0-rc1", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, newer := pickRelease(rels(c.tags...), parseSemver(c.installed))
			if got.TagName != c.want || newer != c.newer {
				t.Fatalf("got %s (newer %v), want %s (newer %v)", got.TagName, newer, c.want, c.newer)
			}
		})
	}
}

func TestCompareSemverOrdersCandidates(t *testing.T) {
	ordered := []string{"0.8.2", "0.9.0-beta.2", "0.9.0-rc1", "0.9.0-rc2", "0.9.0-rc10", "0.9.0", "0.9.1-rc1", "1.0.0"}
	for i := 1; i < len(ordered); i++ {
		a, b := parseSemver(ordered[i-1]), parseSemver(ordered[i])
		if compareSemver(a, b) >= 0 || compareSemver(b, a) <= 0 {
			t.Errorf("%s should sort below %s", ordered[i-1], ordered[i])
		}
	}
	if compareSemver(parseSemver("v0.9.0-rc1"), parseSemver("0.9.0-rc1")) != 0 {
		t.Error("the same version compares unequal")
	}
}
