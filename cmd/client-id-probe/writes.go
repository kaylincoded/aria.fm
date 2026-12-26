package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// Writes are for a test account. One with more than this in its library is
// taken for somebody's own, and nothing is written.
const (
	testAccountSongs     = 20
	testAccountPlaylists = 10
)

// counts is how much of each kind the library holds.
type counts struct{ songs, albums, artists, playlists int }

func library(ctx context.Context, c *webapi.Client) (n counts, err error) {
	songs, err := c.GetSavedTracks(ctx, 1, 0)
	if err != nil {
		return n, fmt.Errorf("liked songs: %w", err)
	}
	albums, err := c.GetSavedAlbums(ctx, 1, 0)
	if err != nil {
		return n, fmt.Errorf("saved albums: %w", err)
	}
	artists, err := c.GetFollowedArtistsAll(ctx)
	if err != nil {
		return n, fmt.Errorf("followed artists: %w", err)
	}
	lists, err := c.GetMyPlaylists(ctx, 1, 0)
	if err != nil {
		return n, fmt.Errorf("playlists: %w", err)
	}
	return counts{songs.Total, albums.Total, len(artists), lists.Total}, nil
}

// provesWrites saves and then removes one of everything through
// internal/webapi, as the app does, and reports whether all of it worked and
// the library ended as it began.
func provesWrites(ctx context.Context, c *webapi.Client) error {
	me, err := c.GetCurrentUser(ctx)
	if err != nil {
		return fmt.Errorf("who is signed in: %w", err)
	}
	before, err := library(ctx, c)
	if err != nil {
		return err
	}
	fmt.Printf("signed in as %q; library %+v\n", me.DisplayName, before)
	if before.songs > testAccountSongs || before.playlists > testAccountPlaylists {
		return errors.New("this looks like somebody's own account, not a test one; nothing was written")
	}

	var failed []error
	step := func(name string, err error) bool {
		if err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", name, err))
			fmt.Printf("FAIL  %s: %v\n", name, err)
			return false
		}
		fmt.Printf("ok    %s\n", name)
		return true
	}

	for _, at := range []int{0, 10, 20, 40} {
		sr, err := c.Search(ctx, "iris", []string{"track", "album"}, 10, at)
		if err != nil {
			fmt.Printf("      search from %d: %v\n", at, err)
			continue
		}
		fmt.Printf("      search from %d: %d songs of %d (next %t), %d albums of %d (next %t)\n", at,
			len(sr.Tracks.Items), sr.Tracks.Total, sr.Tracks.Next != "", len(sr.Albums.Items), sr.Albums.Total, sr.Albums.Next != "")
	}

	found, err := c.Search(ctx, "iris", []string{"track", "album", "artist", "playlist"}, 25, 0)
	if err == nil && len(found.Tracks.Items) != 25 {
		err = fmt.Errorf("%d songs, %d albums, %d artists", len(found.Tracks.Items), len(found.Albums.Items), len(found.Artists.Items))
	}
	if !step("search for 25 of each", err) && (found == nil || len(found.Tracks.Items) < 3 || len(found.Albums.Items) < 3 || len(found.Artists.Items) < 3) {
		for at := 0; at <= 40; at += 10 {
			p, err := c.Search(ctx, "iris", []string{"track", "album"}, 10, at)
			if err != nil {
				fmt.Printf("      from %d: %v\n", at, err)
				continue
			}
			fmt.Printf("      from %d: songs %d of %d, more %t; albums %d of %d, more %t\n", at,
				len(p.Tracks.Items), p.Tracks.Total, p.Tracks.Next != "", len(p.Albums.Items), p.Albums.Total, p.Albums.Next != "")
		}
	}
	if found == nil || len(found.Tracks.Items) < 3 || len(found.Albums.Items) < 3 || len(found.Artists.Items) < 3 {
		return errors.Join(append(failed, errors.New("too little found to go on with"))...)
	}

	for _, k := range []struct {
		name         string
		ids          []string
		has          func(context.Context, []string) ([]bool, error)
		save, remove func(context.Context, []string) error
	}{
		{"songs", ids(found.Tracks.Items, func(t types.Track) string { return t.ID }), c.CheckSavedTracks, c.SaveTracks, c.RemoveSavedTracks},
		{"albums", ids(found.Albums.Items, func(a types.Album) string { return a.ID }), c.CheckSavedAlbums, c.SaveAlbums, c.RemoveSavedAlbums},
		{"artists", ids(found.Artists.Items, func(a types.Artist) string { return a.ID }), c.CheckFollowingArtists, c.FollowArtists, c.UnfollowArtists},
	} {
		had, err := k.has(ctx, k.ids)
		if err == nil && slices.Contains(had, true) {
			err = errors.New("the account already has one of these; left alone")
		}
		if !step("none of these "+k.name+" saved yet", err) {
			continue
		}
		// The middle one alone, so an answer in another order shows.
		one := k.ids[1:2]
		step("save one of the "+k.name, k.save(ctx, one))
		step("only that one of the "+k.name+" reads as saved", settles(ctx, k.has, k.ids, []bool{false, true, false}))
		step("remove it from the "+k.name, k.remove(ctx, one))
		step("no "+k.name+" read as saved", settles(ctx, k.has, k.ids, []bool{false, false, false}))
	}

	hasList := func(ctx context.Context, ids []string) ([]bool, error) {
		ok, err := c.CheckSavedPlaylist(ctx, ids[0])
		return []bool{ok}, err
	}
	if i := slices.IndexFunc(found.Playlists.Items, func(p types.Playlist) bool { return p.ID != "" }); i < 0 {
		step("find somebody's playlist", errors.New("the search gave none"))
	} else if other := found.Playlists.Items[i].ID; step("somebody's playlist is not saved yet", settles(ctx, hasList, []string{other}, []bool{false})) {
		step("save it", c.FollowPlaylist(ctx, other))
		step("it reads as saved", settles(ctx, hasList, []string{other}, []bool{true}))
		step("remove it", c.UnfollowPlaylist(ctx, other))
		step("it no longer reads as saved", settles(ctx, hasList, []string{other}, []bool{false}))
	}

	made, err := c.CreatePlaylist(ctx, "aria.fm test", "made by client-id-probe", false)
	if err == nil && made.ID == "" {
		err = errors.New("the answer has no id")
	}
	if step("create a playlist", err) {
		step("add a song to it", c.AddTracksToPlaylist(ctx, made.ID, []string{found.Tracks.Items[0].URI}))
		step("read the song back", func() error {
			p, err := c.GetPlaylist(ctx, made.ID)
			if err != nil {
				return err
			}
			if p.Tracks == nil || p.Tracks.Total != 1 {
				return fmt.Errorf("the playlist's page reads %+v", p.Tracks)
			}
			page, err := c.GetPlaylistTracks(ctx, made.ID, 100, 0)
			if err != nil {
				return err
			}
			if len(page.Items) != 1 || page.Items[0].Track == nil || page.Items[0].Track.Name == "" {
				return fmt.Errorf("the song reads %+v", page.Items)
			}
			return nil
		}())
		step("rename it", c.ChangePlaylistDetails(ctx, made.ID, "aria.fm test 2", "", false))
		if !step("delete it", c.UnfollowPlaylist(ctx, made.ID)) {
			fmt.Println("LEFT BEHIND: the playlist \"aria.fm test\"")
		}
	}

	step("the library is as it was", func() error {
		var after counts
		for range 5 {
			var err error
			if after, err = library(ctx, c); err != nil {
				return err
			}
			if after == before {
				return nil
			}
			time.Sleep(2 * time.Second)
		}
		return fmt.Errorf("LEFT BEHIND: it was %+v and is %+v", before, after)
	}())
	return errors.Join(failed...)
}

// ids are the first three of what a search found.
func ids[T any](found []T, id func(T) string) []string {
	var out []string
	for _, f := range found[:3] {
		out = append(out, id(f))
	}
	return out
}

// settles waits a few seconds for has to answer want, since a save can take
// a moment to be read back.
func settles(ctx context.Context, has func(context.Context, []string) ([]bool, error), ids []string, want []bool) error {
	var got []bool
	for range 5 {
		var err error
		if got, err = has(ctx, ids); err != nil {
			return err
		}
		if slices.Equal(got, want) {
			return nil
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("reads %v, want %v", got, want)
}
