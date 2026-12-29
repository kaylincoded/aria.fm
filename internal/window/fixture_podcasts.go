package window

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

// The fixture's podcasts (aria.fm-4ppe): two followed shows,
// one with more episodes than a page and one episode for its subscribers
// alone.

const (
	fixtureShowTotal = 124
	fixtureLockedID  = "ep-lamp-120"
)

var fixtureShows = []types.Show{
	{ID: "sh-lamp", Name: "Lamplight Radio", URI: "spotify:show:sh-lamp", Publisher: "Harbor & Pine", Explicit: true, TotalEpisodes: fixtureShowTotal,
		Description: "Two friends keep a lighthouse and talk about everything else. New episodes every Monday.\n\nA Harbor & Pine series. https://harborandpine.example.com\n\n" +
			"https://www.instagram.com/lamplight\nhttps://www.patreon.com/lamplight\n\nMara Quill:\nhttps://www.instagram.com/maraquill\nhttps://x.com/maraquill\n\nTobias Wren:\nhttps://youtu.be/tobiaswren",
		Images: []types.Image{{URL: "fixture:cover:5"}}},
	{ID: "sh-field", Name: "Field Notes on Sound", URI: "spotify:show:sh-field", Publisher: "Ninth Street Audio", TotalEpisodes: 12, Images: []types.Image{{URL: "fixture:cover:6"}}},
	// Not followed: what a search finds.
	{ID: "sh-night", Name: "Night Shift Stories", URI: "spotify:show:sh-night", Publisher: "Late Desk", TotalEpisodes: 40, Images: []types.Image{{URL: "fixture:cover:4"}}},
	// Says nothing of itself.
	{ID: "sh-bare", Name: "Bare Feed", URI: "spotify:show:sh-bare", TotalEpisodes: 1},
}

// errFixtureMissing is the service's answer for an id it does not know.
var errFixtureMissing = &webapi.APIError{Status: 404, Message: "Resource not found"}

func fixtureShow(id string) *types.Show {
	for i := range fixtureShows {
		if fixtureShows[i].ID == id {
			p := fixtureShows[i]
			return &p
		}
	}
	return nil
}

var fixtureEpisodeNames = []string{"The Fog Horn Episode", "Salt in the Wiring", "A Letter From the Mainland", "Who Moved the Moon", "Gulls, Mostly", "The Spare Bulb", "Low Tide Confessions", "Static on Channel 9"}

// fixtureEpisode is the i-th newest episode of show, of its total.
func fixtureEpisode(p *types.Show, i int) types.Episode {
	n := p.TotalEpisodes - i
	id := fmt.Sprintf("%s-%d", strings.Replace(p.ID, "sh-", "ep-", 1), n)
	e := types.Episode{
		ID: id, URI: types.EpisodeURI + id, Name: fmt.Sprintf("%s (Ep. %d)", fixtureEpisodeNames[n%len(fixtureEpisodeNames)], n),
		DurationMs: 1_500_000 + n%7*600_000, Explicit: p.Explicit && n%3 == 0,
		ReleaseDate: time.Now().AddDate(0, 0, -7*i-3).Format("2006-01-02"), ReleaseDatePrecision: "day",
		Images:      p.Images,
		Description: fmt.Sprintf("Listen early on Patreon!\nEpisode %d, in which the lamp goes out and nobody agrees whose turn it was.\n\n00:00 Hello\n12:40 The fog horn\n24:05 Letters\n\nhttps://www.patreon.com/lamplight", n),
	}
	if i%2 == 1 {
		e.Images = []types.Image{{URL: fmt.Sprintf("fixture:cover:%d", n%len(fixtureHues))}}
	}
	switch i {
	case 1:
		e.ResumePoint = &types.ResumePoint{PositionMs: 900_000}
	case 2, 3:
		e.ResumePoint = &types.ResumePoint{FullyPlayed: true}
	}
	return e
}

func (f *fixture) GetShow(id string) (*types.Show, error) {
	f.record("show:" + id)
	if p := fixtureShow(id); p != nil {
		return p, nil
	}
	return nil, errFixtureMissing
}

func (f *fixture) GetShowEpisodes(id string, limit, offset int) (*types.EpisodesPage, error) {
	f.record("show-episodes:" + itoa(offset))
	if f.holdPages != nil && offset > 0 {
		fixtureHold(f.holdPages)
	}
	p := fixtureShow(id)
	if p == nil {
		return nil, errFixtureMissing
	}
	out := &types.EpisodesPage{Limit: limit, Offset: offset, Total: p.TotalEpisodes}
	for i := offset; i < min(offset+limit, p.TotalEpisodes); i++ {
		out.Items = append(out.Items, fixtureEpisode(p, i))
	}
	return out, nil
}

func (f *fixture) GetLockedEpisodes(id string, limit, offset int) ([]string, error) {
	if i := fixtureShowTotal - 120; id == "sh-lamp" && offset <= i && i < offset+limit {
		return []string{fixtureLockedID}, nil
	}
	return nil, nil
}

func (f *fixture) GetEpisode(id string) (*types.Episode, error) {
	for s := range fixtureShows {
		p := &fixtureShows[s]
		for i := range p.TotalEpisodes {
			if e := fixtureEpisode(p, i); e.ID == id {
				e.Show = p
				if id == fixtureLockedID {
					no := false
					e.IsPlayable, e.Restrictions = &no, &types.Restrictions{Reason: types.PaymentRequired}
				}
				return &e, nil
			}
		}
	}
	return nil, errFixtureMissing
}

func (f *fixture) EpisodesInProgress() ([]types.Episode, error) {
	if f.holdUnderWay != nil {
		fixtureHold(f.holdUnderWay)
	}
	if f.noPodcasts {
		return nil, nil
	}
	e := fixtureEpisode(&fixtureShows[0], 1)
	e.Show = &fixtureShows[0]
	return []types.Episode{e}, nil
}

func (f *fixture) ClearEpisodeProgress(id string, at int) error {
	f.record(fmt.Sprintf("clear-progress:%s:%d", id, at))
	if f.failSet {
		return errFixtureSet
	}
	return nil
}

func (f *fixture) RestoreEpisodeProgress(id string) error {
	f.record("restore-progress:" + id)
	return nil
}

func (f *fixture) GetSavedShowsAll() ([]types.Show, error) {
	if f.holdShows != nil {
		fixtureHold(f.holdShows)
	}
	if f.showsErr != nil {
		return nil, f.showsErr
	}
	if f.noPodcasts {
		return nil, nil
	}
	return slices.Clone(fixtureShows[:2]), nil
}

func (f *fixture) GetSavedEpisodesAll() ([]types.Episode, error) {
	if f.noPodcasts {
		return nil, nil
	}
	var out []types.Episode
	for _, i := range []int{4, 7} {
		e := fixtureEpisode(&fixtureShows[0], i)
		e.Show = &fixtureShows[0]
		out = append(out, e)
	}
	return out, nil
}

func (f *fixture) CheckPodcasts(kind string, ids []string) ([]bool, error) {
	out := make([]bool, len(ids))
	for i, id := range ids {
		switch kind {
		case "show":
			out[i] = !f.noPodcasts && (id == "sh-lamp" || id == "sh-field")
		}
	}
	return out, nil
}

func (f *fixture) SavePodcasts(kind string, _ []string) error { f.record("save-" + kind); return nil }

func (f *fixture) RemovePodcasts(kind string, _ []string) error {
	f.record("unsave-" + kind)
	return nil
}

func (f *fixture) SetLibraryTabHidden(tab string, hidden bool) error {
	f.record(fmt.Sprintf("library-tab:%s:%v", tab, hidden))
	if f.failSet {
		return errFixtureSet
	}
	f.GetSettings()
	tabs := slices.DeleteFunc(slices.Clone(f.settings.UI.HiddenLibraryTabs), func(t string) bool { return t == tab })
	if hidden {
		tabs = append(tabs, tab)
	}
	f.settings.UI.HiddenLibraryTabs = tabs
	return nil
}

func (f *fixture) GetTrack(id string) (*types.Track, error) {
	for _, t := range fixtureSongs {
		if t.ID == id || id == "lnk1" {
			return &t, nil
		}
	}
	return nil, errFixtureMissing
}

// The catalog's podcasts and episodes, as the provider gives them.
func catalogShow(p *types.Show) *sdk.Show {
	return &sdk.Show{Refs: sdkRef(sdk.EntityKind_ENTITY_KIND_SHOW, p.URI), Title: p.Name, Publisher: p.Publisher, Description: p.Description, Explicit: p.Explicit, Artwork: sdkArt(firstImage(p.Images))}
}

func catalogEpisode(e *types.Episode) *sdk.Episode {
	return &sdk.Episode{Refs: sdkRef(sdk.EntityKind_ENTITY_KIND_EPISODE, e.URI), Title: e.Name, Description: e.Description, DurationMs: uint32(e.DurationMs), Explicit: e.Explicit, Artwork: sdkArt(firstImage(e.Images))}
}
