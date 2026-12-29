package webapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"aria.fm/pkg/types"
)

func TestShowEpisodesDropsEmptyEntriesAndKeepsNext(t *testing.T) {
	var asked string
	c := newStubClient(rtFunc(func(r *http.Request) (*http.Response, error) {
		asked = r.URL.String()
		return jsonResp(`{"total":3,"next":"more","items":[{"id":"a","uri":"spotify:episode:a"},null,{"id":"c","uri":"spotify:episode:c"}]}`), nil
	}))
	p, err := c.GetShowEpisodes(context.Background(), "s", 50, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 2 || p.Items[1].ID != "c" || p.Total != 3 || p.Next == "" {
		t.Errorf("page = %+v, want a and c of 3 with more to follow", p)
	}
	if !strings.Contains(asked, "/v1/shows/s/episodes?limit=50&offset=100") {
		t.Errorf("asked %s", asked)
	}
}

func TestSavedListsReadEveryPageInOrder(t *testing.T) {
	const total = 120
	wrap := map[string]string{"shows": `{"show":%s}`, "episodes": `{"episode":%s}`, "audiobooks": `%s`}
	c := newStubClient(rtFunc(func(r *http.Request) (*http.Response, error) {
		kind := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		off, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		lim, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		var items []string
		for i := off; i < min(off+lim, total); i++ {
			items = append(items, fmt.Sprintf(wrap[kind], fmt.Sprintf(`{"id":"x%d"}`, i)))
		}
		return jsonResp(fmt.Sprintf(`{"total":%d,"items":[%s]}`, total, strings.Join(items, ","))), nil
	}))
	ids := map[string][]string{}
	shows, err := c.GetSavedShowsAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range shows {
		ids["shows"] = append(ids["shows"], s.ID)
	}
	eps, err := c.GetSavedEpisodesAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range eps {
		ids["episodes"] = append(ids["episodes"], e.ID)
	}
	books, err := c.GetSavedAudiobookIDs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ids["audiobooks"] = books
	for kind := range wrap {
		if len(ids[kind]) != total {
			t.Errorf("%s: %d entries, want %d", kind, len(ids[kind]), total)
			continue
		}
		for i, id := range ids[kind] {
			if id != fmt.Sprintf("x%d", i) {
				t.Errorf("%s[%d] = %s, out of order", kind, i, id)
				break
			}
		}
	}
}

func TestPodcastLibraryWritesNameTheirKind(t *testing.T) {
	var got []string
	c := newStubClient(rtFunc(func(r *http.Request) (*http.Response, error) {
		got = append(got, r.Method+" "+r.URL.Query().Get("uris"))
		return jsonResp(`[true]`), nil
	}))
	ctx := context.Background()
	if err := c.SavePodcasts(ctx, "show", []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if err := c.RemovePodcasts(ctx, "episode", []string{"b"}); err != nil {
		t.Fatal(err)
	}
	if in, err := c.CheckPodcasts(ctx, "show", []string{"c"}); err != nil || len(in) != 1 || !in[0] {
		t.Fatalf("CheckPodcasts = %v, %v", in, err)
	}
	want := []string{"PUT spotify:show:a", "DELETE spotify:episode:b", "GET spotify:show:c"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("asked %v, want %v", got, want)
	}
	if err := c.SavePodcasts(ctx, "track", []string{"a"}); err == nil {
		t.Error("a track was taken for a podcast kind")
	}
	if len(got) != 3 {
		t.Error("the refused kind reached the service")
	}
}

func TestSearchPagesPodcasts(t *testing.T) {
	c := newStubClient(rtFunc(func(r *http.Request) (*http.Response, error) {
		off, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		var shows []string
		for i := off; i < off+10; i++ {
			shows = append(shows, fmt.Sprintf(`{"id":"s%d"}`, i))
		}
		return jsonResp(fmt.Sprintf(`{"shows":{"total":200,"next":"n","items":[%s]}}`, strings.Join(shows, ","))), nil
	}))
	r, err := c.Search(context.Background(), "q", []string{"show"}, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if r.Shows == nil || len(r.Shows.Items) != 20 || r.Shows.Items[19].ID != "s19" {
		t.Fatalf("shows = %+v, want 20 in order", r.Shows)
	}
}

// The player's state and the queue list an episode where a track goes.
func TestTrackReadsAnEpisode(t *testing.T) {
	var tr types.Track
	if err := json.Unmarshal([]byte(`{"id":"e","uri":"spotify:episode:e","name":"Ep","duration_ms":9,
		"release_date":"2026-12-01","images":[{"url":"own"}],
		"show":{"id":"s","uri":"spotify:show:s","name":"Pod","images":[{"url":"pod"}]}}`), &tr); err != nil {
		t.Fatal(err)
	}
	if !tr.IsEpisode() || tr.Name != "Ep" || tr.DurationMs != 9 || tr.Album.URI != "spotify:show:s" || tr.Album.Images[0].URL != "own" {
		t.Errorf("track = %+v", tr)
	}
	if len(tr.Artists) != 1 || tr.Artists[0].Name != "Pod" || tr.Artists[0].ID != "" {
		t.Errorf("artists = %+v, want the podcast and no id", tr.Artists)
	}
	if err := json.Unmarshal([]byte(`{"id":"t","uri":"spotify:track:t","name":"Song","album":{"name":"Al"}}`), &tr); err != nil || tr.IsEpisode() || tr.Name != "Song" || tr.Album.Name != "Al" {
		t.Errorf("a song reads as %+v, %v", tr, err)
	}
}

// After a podcast's newest episode the queue ends in an entry that is
// nothing, null or without a name: no row is made of it.
func TestTheQueueHasNoEmptyEntries(t *testing.T) {
	c := newStubClient(rtFunc(func(*http.Request) (*http.Response, error) {
		return jsonResp(`{"currently_playing":null,"queue":[{"id":"a","uri":"spotify:episode:a","name":"A"},null,{"uri":"","name":""}]}`), nil
	}))
	q, err := c.GetQueue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Queue) != 1 || q.Queue[0].Name != "A" {
		t.Errorf("queue = %+v, want A alone", q.Queue)
	}
}
