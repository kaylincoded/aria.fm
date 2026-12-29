package app

import (
	"encoding/json"
	"sync"
	"time"

	"aria.fm/pkg/types"
)

// How far the listener got in each episode played here (aria.fm-4ppe). The
// service keeps a resume point too, but gives it only to a sign-in that
// asked to read it, and hears of a play here late or never. So a place is
// kept on this computer, and gives way when the service's own point moves,
// which is the episode having been played somewhere else since.

// episodeEnd is how near its end an episode counts as played: what is left
// is the credits.
const episodeEnd = 30 * time.Second

// episodeSaveEvery is how often a playing episode's place is written down.
const episodeSaveEvery = 10 * time.Second

// episodePlace is a place in an episode, and the service's own resume point
// when it was taken, nil when that was not known.
type episodePlace struct {
	Point   types.ResumePoint  `json:"point"`
	Service *types.ResumePoint `json:"service,omitempty"`
	// Track is the episode as the player had it, which lists the ones under
	// way without asking the service for each.
	Track *types.Track `json:"track,omitempty"`
	// ClearedAt is where the listener was when they cleared their progress,
	// 0 when they have not since they last played it. A player paused there
	// still says so, and the service can hear of it late: neither is the
	// episode being played again.
	ClearedAt int `json:"clearedAt,omitempty"`
}

// clearedSlack is how far from ClearedAt still counts as there: a poll can
// run a moment behind the pause.
const clearedSlack = 3000

// episodeProgress is guarded by its own lock, since a place is written to
// disk under it.
type episodeProgress struct {
	mu sync.Mutex
	// places are the ones taken or read this run, by episode id, and service
	// the service's points as it last gave them.
	places  map[string]*episodePlace
	service map[string]types.ResumePoint
	saved   map[string]time.Time
}

// noteEpisode takes the place of the episode ps has, if it has one.
func (a *App) noteEpisode(ps *types.PlaybackState) {
	if ps == nil || ps.Item == nil || !ps.Item.IsEpisode() || ps.ProgressMs <= 0 {
		return
	}
	it := ps.Item
	p := &a.episodes
	p.mu.Lock()
	defer p.mu.Unlock()
	place := a.placeLocked(it.ID)
	if place == nil {
		place = &episodePlace{}
		if at, ok := p.service[it.ID]; ok {
			place.Service = &at
		}
		p.places[it.ID] = place
	}
	if place.Track == nil {
		t := *it
		place.Track = &t
	}
	if at := place.ClearedAt; at > 0 {
		if d := ps.ProgressMs - at; d > -clearedSlack && d < clearedSlack {
			return
		}
		place.ClearedAt = 0
	}
	was := place.Point
	place.Point = types.ResumePoint{PositionMs: ps.ProgressMs}
	if it.DurationMs > 0 && it.DurationMs-ps.ProgressMs <= int(episodeEnd/time.Millisecond) {
		place.Point = types.ResumePoint{FullyPlayed: true}
	}
	if place.Point == was {
		return
	}
	now := a.now()
	if ps.IsPlaying && place.Point.FullyPlayed == was.FullyPlayed && now.Sub(p.saved[it.ID]) < episodeSaveEvery {
		return
	}
	p.saved[it.ID] = now
	a.cacheEntity("episode_progress", it.ID, it.Name, place)
}

// placeLocked is the place kept for an episode, nil for none. Caller holds
// episodes.mu.
func (a *App) placeLocked(id string) *episodePlace {
	p := &a.episodes
	if p.places == nil {
		p.places, p.service, p.saved = map[string]*episodePlace{}, map[string]types.ResumePoint{}, map[string]time.Time{}
	}
	if place, ok := p.places[id]; ok {
		return place
	}
	if a.metaStore == nil || id == "" {
		return nil
	}
	data, ok, _ := a.metaStore.GetEntity("episode_progress", id)
	place := &episodePlace{}
	if !ok || json.Unmarshal([]byte(data), place) != nil {
		return nil
	}
	p.places[id] = place
	return place
}

// placeEpisode puts the listener's place, and whether it is closed to them, into an episode the service gave.
func (a *App) placeEpisode(e *types.Episode) {
	if e == nil {
		return
	}
	a.markLocked(e)
	p := &a.episodes
	p.mu.Lock()
	defer p.mu.Unlock()
	place := a.placeLocked(e.ID)
	if at := e.ResumePoint; at != nil {
		p.service[e.ID] = *at
		switch {
		case place == nil:
			return
		case place.Service == nil:
			// Not known when the place was taken: from here on it is.
			place.Service = &types.ResumePoint{FullyPlayed: at.FullyPlayed, PositionMs: at.PositionMs}
			a.cacheEntity("episode_progress", e.ID, e.Name, place)
		case place.ClearedAt > 0 && !at.FullyPlayed && at.PositionMs < place.ClearedAt+clearedSlack:
			// What was cleared, reaching the service late.
			if *place.Service != *at {
				place.Service = &types.ResumePoint{PositionMs: at.PositionMs}
				a.cacheEntity("episode_progress", e.ID, e.Name, place)
			}
		case *place.Service != *at:
			place.ClearedAt = 0
			// Played somewhere else since.
			place.Point, place.Service = *at, &types.ResumePoint{FullyPlayed: at.FullyPlayed, PositionMs: at.PositionMs}
			a.cacheEntity("episode_progress", e.ID, e.Name, place)
			return
		}
	}
	if place != nil {
		at := place.Point
		e.ResumePoint = &at
	}
}

// ClearEpisodeProgress forgets how far the listener got in an episode, at
// being where that was. It is forgotten on this computer: the service's Web
// API has no way to set its own resume point.
func (a *App) ClearEpisodeProgress(id string, at int) error {
	return a.setEpisodeProgress(id, func(place *episodePlace) {
		place.Point, place.ClearedAt = types.ResumePoint{}, max(at, 1)
	})
}

// RestoreEpisodeProgress puts back what ClearEpisodeProgress forgot.
func (a *App) RestoreEpisodeProgress(id string) error {
	return a.setEpisodeProgress(id, func(place *episodePlace) {
		if place.ClearedAt > 0 {
			place.Point, place.ClearedAt = types.ResumePoint{PositionMs: place.ClearedAt}, 0
		}
	})
}

func (a *App) setEpisodeProgress(id string, set func(*episodePlace)) error {
	p := &a.episodes
	p.mu.Lock()
	defer p.mu.Unlock()
	next := episodePlace{}
	if place := a.placeLocked(id); place != nil {
		next = *place
	}
	if at, ok := p.service[id]; ok {
		next.Service = &at
	}
	set(&next)
	if a.metaStore != nil {
		data, err := json.Marshal(&next)
		if err != nil {
			return err
		}
		name := ""
		if next.Track != nil {
			name = next.Track.Name
		}
		if err := a.metaStore.PutEntity("episode_progress", id, name, string(data)); err != nil {
			return err
		}
	}
	p.places[id] = &next
	return nil
}

// episodesUnderWay is the most episodes EpisodesInProgress gives.
const episodesUnderWay = 12

// EpisodesInProgress returns the episodes the listener started here and has
// not finished, the last heard first.
func (a *App) EpisodesInProgress() ([]types.Episode, error) {
	if a.metaStore == nil {
		return nil, nil
	}
	rows, err := a.metaStore.RecentEntities("episode_progress", 100)
	if err != nil {
		return nil, err
	}
	var out []types.Episode
	for _, data := range rows {
		var place episodePlace
		if json.Unmarshal([]byte(data), &place) != nil || place.Track == nil || place.Point.FullyPlayed || place.Point.PositionMs <= 0 {
			continue
		}
		e := types.EpisodeOf(place.Track)
		e.ResumePoint = &place.Point
		a.markLocked(&e)
		if e.Unplayable() {
			continue
		}
		if out = append(out, e); len(out) == episodesUnderWay {
			break
		}
	}
	return out, nil
}

func (a *App) placeEpisodes(es []types.Episode) {
	for i := range es {
		a.placeEpisode(&es[i])
	}
}
