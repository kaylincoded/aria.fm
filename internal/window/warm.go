package window

import (
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// warmAlbum is lib/entityCache's warmAlbum: the album under the pointer is
// fetched before it is asked for, and once it is in hand its cover too
// (prefetchAlbumCovers), so the page lands with both. Called while the link
// is hovered, again on each revision until it lands (the cover is warmed by
// the call that finds the album in hand); load and art.get fetch once each. The hover is an asker of its own:
// a warm that fails is asked again by the next hover and by the page the
// link opens, never served to it (entityCache evicts a rejected warm).
func (s *Shell) warmAlbum(id string) {
	if id == "" {
		return
	}
	defer s.asking("warm")()
	a, _, _ := load(s, "album:"+id, func(b Backend) (*types.Album, error) { return b.GetAlbum(id) })
	if a != nil {
		s.warmHero(artURL(a.Images, "large"))
	}
}

// warmArtist is warmArtist with prefetchArtistImages.
func (s *Shell) warmArtist(id string) {
	if id == "" {
		return
	}
	defer s.asking("warm")()
	a, _, _ := load(s, "artist:"+id, func(b Backend) (*types.Artist, error) { return b.GetArtist(id) })
	if a != nil {
		s.warmHero(artURL(a.Images, "large"))
	}
}

// warmAccount is App.tsx's ensureAccountProfile, run once signed in: the
// profile is fetched, then its avatar (warmImage). A failure is dropped so
// the Account tab, opened later, asks again, as a later ensure retries.
// housekeep runs it after every write (reactive.go), so it writes fields
// directly and never calls touch or act (aria.fm-gt8g).
func (s *Shell) warmAccount() {
	if !s.acct.signedIn {
		s.profileAsked, s.avatarWarmed = false, false
		return
	}
	if !s.profileAsked {
		s.profileAsked = true
		_, _, _ = load(s, "account-profile", func(b Backend) (*webapi.CurrentUser, error) { return b.GetAccountProfile() })
		return
	}
	e, ok := s.cache["account-profile"]
	if s.avatarWarmed || !ok || !e.done {
		return
	}
	s.avatarWarmed = true
	if e.err != nil {
		s.forget("account-profile")
	} else if p, _ := e.v.(*webapi.CurrentUser); p != nil {
		s.art.get(firstImage(p.Images))
	}
}

// warmHero is imageCache's: the photo and its palette together, so the
// backdrop color doesn't land a beat after the photo.
func (s *Shell) warmHero(url string) {
	s.art.get(url)
	s.art.palette(url)
}
