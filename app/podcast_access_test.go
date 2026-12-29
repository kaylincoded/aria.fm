package app

import (
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"aria.fm/pkg/types"
)

func TestLockedEpisodes(t *testing.T) {
	ep := func(id, reason, paywall string) string {
		return `{"entity":{"_uri":"spotify:episode:` + id + `","data":{"__typename":"Episode","uri":"spotify:episode:` + id +
			`","playability":{"playable":false,"reason":"` + reason + `"},"restrictions":{"paywallContent":` + paywall + `}}}}`
	}
	p := &overviewPlayer{bodies: []string{`{"data":{"podcastUnionV2":{"__typename":"Podcast","episodesV2":{"items":[` +
		strings.Join([]string{ep("free", "PLAYABLE", "false"), ep("paid", "PAYMENT_REQUIRED", "true"), ep("subscribed", "PLAYABLE", "true"), ep("abroad", "COUNTRY_RESTRICTED", "false")}, ",") + `]}}}}`}}
	a := overviewApp(t, p)
	got, err := a.GetLockedEpisodes("pod", 50, 0)
	if err != nil || len(got) != 1 || got[0] != "paid" {
		t.Fatalf("locked = %v, %v, want paid alone", got, err)
	}
	e := episode("paid", nil)
	a.placeEpisode(e)
	if !e.SubscribersOnly() || !e.Unplayable() {
		t.Errorf("the locked episode reads as playable: %+v", e)
	}
	if err := a.AddToQueue(types.EpisodeURI + "paid"); err == nil {
		t.Error("a subscribers' episode was queued")
	}
}

// aria.fm asks nobody for access: the only private call about it is the GET
// of the one query.
func TestAccessIsOnlyRead(t *testing.T) {
	src, err := os.ReadFile("podcast_access.go")
	if err != nil {
		t.Fatal(err)
	}
	if m := regexp.MustCompile(`(?i)MethodPost|MethodPut|SendCommand|spotify\.com/\S*(request|family|addon)`).Find(src); m != nil {
		t.Errorf("podcast_access.go can write: %q", m)
	}
	p := &overviewPlayer{}
	a := overviewApp(t, p)
	_, _ = a.GetLockedEpisodes("s", 50, 0)
	var ops []string
	for _, raw := range p.urls {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		ops = append(ops, u.Host+" "+u.Query().Get("operationName"))
	}
	want := "api-partner.spotify.com queryPodcastEpisodes"
	if strings.Join(ops, "|") != want {
		t.Errorf("asked %v", ops)
	}
}
