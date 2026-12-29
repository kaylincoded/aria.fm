package app

import (
	"encoding/json"
	"errors"
	"strings"

	"aria.fm/pkg/types"
)

// Which episodes a podcast's memberships open (aria.fm-4ppe). The Web API
// doesn't reliably say which are for its paying subscribers, so the query the
// web player's own page asks is asked. The rule for reading it is the web
// player's; keeping such an episode from starting or being queued follows
// Spotifast's src/app.rs (is_subscriber_only and where it is asked; MIT,
// © 2026 Carmine Paolino), which learns which they are another way, in its
// src/session_reads.rs. It is a read: nothing here can join, buy or ask for
// anything.
const showEpisodesHash = "3539d746cf882f3909660de40b4ef472b3f5893a0761d617c282541de5d412c5"

// GetLockedEpisodes returns the ids of the episodes on one page of a podcast
// that only its paying subscribers can play, the listener not being one.
func (a *App) GetLockedEpisodes(showID string, limit, offset int) ([]string, error) {
	raw, err := a.askPathfinder("queryPodcastEpisodes", showEpisodesHash, map[string]any{
		"uri": types.ShowURI + showID, "offset": offset, "limit": limit, "includeEpisodeContentRatingsV2": false,
	})
	if err != nil {
		return nil, err
	}
	open, locked, err := parseEpisodeAccess(raw)
	if err != nil {
		return nil, err
	}
	for _, id := range open {
		a.lockedEpisodes.Delete(id)
	}
	for _, id := range locked {
		a.lockedEpisodes.Store(id, true)
	}
	return locked, nil
}

// markLocked puts what GetLockedEpisodes learned into an episode.
func (a *App) markLocked(e *types.Episode) {
	if _, ok := a.lockedEpisodes.Load(e.ID); ok {
		no := false
		e.IsPlayable, e.Restrictions = &no, &types.Restrictions{Reason: types.PaymentRequired}
	}
}

func (a *App) askPathfinder(op, hash string, variables map[string]any) ([]byte, error) {
	if a.librespot == nil {
		return nil, errors.New("app: librespot not loaded")
	}
	return a.librespot.AuthedGet(pathfinderURL(op, hash, variables))
}

// parseEpisodeAccess splits the episodes in an answer into those the
// listener can play and those behind the podcast's paywall. An episode is
// found wherever the answer holds one: the page wraps each a few deep.
func parseEpisodeAccess(raw []byte) (open, locked []string, err error) {
	var resp struct {
		Data struct {
			Podcast *struct {
				Episodes any `json:"episodesV2"`
			} `json:"podcastUnionV2"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, nil, err
	}
	if resp.Data.Podcast == nil || resp.Data.Podcast.Episodes == nil {
		return nil, nil, errors.New("app: episode access: no episodes in the answer")
	}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case []any:
			for _, x := range v {
				walk(x)
			}
		case map[string]any:
			uri, _ := v["uri"].(string)
			if id, ok := strings.CutPrefix(uri, types.EpisodeURI); ok {
				playability, _ := v["playability"].(map[string]any)
				restrictions, _ := v["restrictions"].(map[string]any)
				if restrictions["paywallContent"] == true && playability["reason"] == "PAYMENT_REQUIRED" {
					locked = append(locked, id)
				} else {
					open = append(open, id)
				}
				return
			}
			for _, x := range v {
				walk(x)
			}
		}
	}
	walk(resp.Data.Podcast.Episodes)
	return open, locked, nil
}
