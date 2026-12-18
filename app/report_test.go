package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aria.fm/internal/report"
	"aria.fm/pkg/types"
)

func reportPlaying(a *App) {
	a.setLastStateLocked(&types.PlaybackState{
		Device:     types.Device{ID: "dev1", Name: connectDeviceName(), Type: "Computer"},
		IsPlaying:  true,
		ProgressMs: 83_000,
		Item: &types.Track{
			Name: "Last Night's Mascara", URI: "spotify:track:1abc", DurationMs: 225_000,
			Artists: []types.Artist{{Name: "Hey Monday"}}, Album: types.Album{Name: "Hold On Tight"},
		},
		Context: &types.PlaybackContext{Type: "playlist", URI: "spotify:playlist:mine123"},
	}, nil)
	a.ariaDeviceID = "dev1"
}

func TestReportSaysWhatWasPlayingButNotWhose(t *testing.T) {
	a := &App{}
	reportPlaying(a)
	got := a.reportPlaying()
	for _, want := range []string{"Last Night's Mascara", "Hey Monday", "Hold On Tight", "spotify:track:1abc", "1:23 of 3:45", "playing", "from a playlist", "on this device"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	// A playlist's id leads to its owner; the device name carries the
	// machine's hostname.
	for _, never := range []string{"mine123", connectDeviceName()} {
		if strings.Contains(got, never) {
			t.Errorf("%q in:\n%s", never, got)
		}
	}
}

func TestReportWithNothingPlayingSaysSo(t *testing.T) {
	if got := (&App{}).reportPlaying(); got != "" {
		t.Errorf("got %q, want nothing", got)
	}
}

func TestGatheringAReportScrubsTheLog(t *testing.T) {
	home, _ := os.UserHomeDir()
	p := filepath.Join(t.TempDir(), "aria.log")
	_ = os.WriteFile(p, []byte(strings.Join([]string{
		"player: Authenticated as 'listener123' !",
		"cache: opened " + filepath.Join(home, ".cache", "aria.fm"),
		"connect: registered " + connectDeviceName(),
		"webapi: GET /v1/me/player → 200 (88ms)",
	}, "\n")+"\n"), 0o600)
	a := &App{}
	a.spotifyUserID = "listener123"
	got := a.GatherReport(p)
	if got.LogErr != nil {
		t.Fatal(got.LogErr)
	}
	for _, never := range []string{"listener123", home, connectDeviceName()} {
		if strings.Contains(got.Log, never) {
			t.Errorf("%q survived in:\n%s", never, got.Log)
		}
	}
	if !strings.Contains(got.Log, "GET /v1/me/player → 200") {
		t.Errorf("the useful line went too:\n%s", got.Log)
	}
	if got.System.OS == "" || got.System.Arch == "" || got.System.Version == "" {
		t.Errorf("system %+v", got.System)
	}
}

func TestGatheringAReportSaysWhenTheLogIsMissing(t *testing.T) {
	got := (&App{}).GatherReport(filepath.Join(t.TempDir(), "none.log"))
	if got.LogErr == nil || got.Log != "" {
		t.Errorf("log %q, err %v; want an error the form can show", got.Log, got.LogErr)
	}
}

func TestSendReportGoesToTheReportService(t *testing.T) {
	var category string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/challenge", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"challenge":"a.b","difficulty":1}`))
	})
	mux.HandleFunc("POST /v1/reports", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Report struct{ Category string } `json:"report"`
		}
		_ = json.NewDecoder(r.Body).Decode(&b)
		category = b.Report.Category
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"reference":"R-ABCDE"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	old := reportBase
	reportBase = srv.URL
	defer func() { reportBase = old }()

	rec, err := (&App{}).SendReport(context.Background(), report.Report{Category: "looks", What: "The lyrics card is half empty.", System: report.ThisSystem("v0.0.0")})
	if err != nil || rec.Reference != "R-ABCDE" || category != "looks" {
		t.Fatalf("receipt %+v, err %v, category %q", rec, err, category)
	}
}
