package window

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// Sidebar.tsx:205-216 (aria.fm-i24e.19.31): the readout is the AUDIO part
// against the audio cap, `cachePart(cacheStats, "audio")?.used_bytes ??
// cacheStats.used_bytes`: "showing a total over the audio limit would read
// as being over budget whenever cover art grew" (aria.fm-5eld). It shows
// whenever `signedIn && cacheStats?.enabled`.

// pbCacheBackend answers GetCacheStats with stats of the test's own.
type pbCacheBackend struct {
	Backend
	cs types.CacheStats
}

func (b *pbCacheBackend) GetCacheStats() types.CacheStats { return b.cs }

// cacheLines are the sidebar's texts that are the cache readout.
func cacheLines(tt *ui.Tester) []string {
	var out []string
	for _, s := range tt.Texts() {
		if strings.HasPrefix(s, "CACHE ") {
			out = append(out, s)
		}
	}
	return out
}

func TestSidebarCacheReadoutIsTheAudioPart(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	cs := s.b.GetCacheStats()
	audio := cs.Parts[0]
	if audio.Name != "audio" || audio.UsedBytes == cs.UsedBytes {
		t.Fatalf("setup: the fixture's audio part %+v can't be told from its total %d", audio, cs.UsedBytes)
	}
	want := strings.ToUpper("cache " + fmtBytes(audio.UsedBytes) + " / " + fmtBytes(cs.LimitBytes))
	// As the window opens, and again after a refresh.
	if got := cacheLines(tt); len(got) != 1 || got[0] != want {
		t.Errorf("at start the sidebar shows %q; Sidebar.tsx shows the audio part: %q (the total is %s)", got, want, fmtBytes(cs.UsedBytes))
	}
	s.refreshCache()
	settle(tt)
	shot(t, tt, "cache-readout")
	if got := cacheLines(tt); len(got) != 1 || got[0] != want {
		t.Errorf("after a refresh the sidebar shows %q, want %q", got, want)
	}
}

func TestSidebarCacheReadoutStates(t *testing.T) {
	for _, tc := range []struct {
		name string
		cs   types.CacheStats
		want []string
	}{
		{
			// The line shows with the cap at 0, which is unlimited.
			name: "unlimited",
			cs:   types.CacheStats{Enabled: true, UsedBytes: 5 << 20, Parts: []types.CachePart{{Name: "images", UsedBytes: 1 << 20}, {Name: "audio", UsedBytes: 4 << 20}}},
			want: []string{"CACHE 4.0 MIB / 0 B"},
		},
		{
			// No audio part reported: the total, as the `??` falls back.
			name: "no parts",
			cs:   types.CacheStats{Enabled: true, UsedBytes: 5 << 20, LimitBytes: 1 << 30},
			want: []string{"CACHE 5.0 MIB / 1.0 GIB"},
		},
		{
			// An audio part holding nothing is still the audio part.
			name: "empty audio",
			cs:   types.CacheStats{Enabled: true, UsedBytes: 3 << 20, LimitBytes: 1 << 30, Parts: []types.CachePart{{Name: "audio"}, {Name: "images", UsedBytes: 3 << 20}}},
			want: []string{"CACHE 0 B / 1.0 GIB"},
		},
		{
			// A cache that was on and no longer is takes its line with it.
			name: "disabled",
			cs:   types.CacheStats{Enabled: false, UsedBytes: 5 << 20, LimitBytes: 1 << 30},
			want: nil,
		},
	} {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		s.b = &pbCacheBackend{Backend: s.b, cs: tc.cs}
		s.refreshCache()
		settle(tt)
		got := cacheLines(tt)
		if len(got) != len(tc.want) || (len(got) == 1 && got[0] != tc.want[0]) {
			t.Errorf("%s: the sidebar shows %q, want %q", tc.name, got, tc.want)
		}
	}
}
