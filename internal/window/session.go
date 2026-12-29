package window

import "time"

// The end of a session (aria.fm-i24e.19.5).
//
// Signed out, App.tsx renders the SignInStage alone: the Library and its
// pager, Search, the page stack, the queue, lyrics, the palette and
// Preferences all unmount, and handleSignOut clears the account profile "so
// a re-login can't show a stale face". The native shell keeps one set of
// state for the life of the window, so nothing unmounted: signing out and in
// again, as the same account or another, showed the first sign-in's Liked
// Songs, hearts, profile and user id, with Preferences still open on a
// disabled "Signing out…".
//
// resetSession is that unmount, and more than the 0.8.x app's: its module
// caches (the user id, the saved set, the whole-library lists, the entity
// cache, the nav stack) outlived a sign-out too, and here none of it does.

// sessionKeeps are the feature states that are the app's and not the
// account's: the theme in force, the zoom, the hint mode, and What's New,
// which the 0.8.x app held outside the signed-in tree as well.
var sessionKeeps = map[string]bool{
	featureSlot("theme"):      true,
	featureSlot("zoom"):       true,
	featureSlot("hint-prefs"): true,
	featureSlot("whats-new"):  true,
	// The setup signs out before it signs in (aria.fm-gq6v).
	featureSlot("client-id"): true,
}

// featureSlot is the key featureState keeps name's state under.
func featureSlot(name string) string { return route{kind: "feature:" + name}.slot() }

// watchSession ends the session after the write that finds the account
// signed out, having been signed in before it: whatever signed it out —
// signOut, Preferences' Sign out, session:state, connect:revoked — the
// reset is this one, as the 0.8.x app's was the one unmount. housekeep runs
// it after every write (reactive.go), so it writes fields directly and
// never calls touch or act (aria.fm-gt8g).
func (s *Shell) watchSession() {
	if s.wasSignedIn && !s.acct.signedIn {
		s.resetSession()
	}
	s.wasSignedIn = s.acct.signedIn
}

// resetSession drops everything the shell holds for the account that was
// signed in. What is still in flight for it lands on nobody: a load by its
// entry, the pager by its seq, the rest by epoch.
func (s *Shell) resetSession() {
	// An EQ change still inside its debounce is written before the state
	// that holds it goes: the session that made the change saves it,
	// here, once, and nothing stays armed to write an old pane's copy
	// under the next account's Preferences (aria.fm-i24e.24; a close and a
	// tab change are aria.fm-i24e.19.42's). It is saved before the epoch
	// moves on, so that a failure is this session's and toasts over
	// nobody (aria.fm-i24e.33).
	s.saveEQ(s.prefs())
	// The next account may follow no podcast.
	s.keepPodcasts(false)
	s.epoch++
	// Everything fetched, the profile and the user id among it.
	s.cache = map[string]*loaded{}
	// Liked Songs, the filter and the tabs' places; the saved set.
	s.songs = likedSongs{seq: s.songs.seq + 1}
	s.tab = "songs"
	s.lib = newLibrarySet()
	// Every page's state and every panel's, the queue's snapshot among
	// them. Preferences is cleared in place first, for whoever still holds
	// it: its Sign out leaves signingOut set when it succeeds; its EQ
	// change was saved above.
	*s.prefs() = prefs{tab: "general"}
	for slot := range s.pageStates {
		if !sessionKeeps[slot] {
			delete(s.pageStates, slot)
		}
	}
	// The stack, back at the Library; gen, which counts its moves, goes on.
	s.nav = nav{stack: []route{{kind: "library"}}, gen: s.nav.gen + 1}
	s.navTransitioning = false
	// The bar and what rides on it.
	s.st = nowPlaying{volume: s.st.volume}
	s.pendingPlayURI = ""
	s.wheelMS, s.wheelAt = 0, time.Time{}
	s.queued = 0
	s.radioOn, s.radioSeed = false, ""
	s.autoplayOn, s.autoplayName = false, ""
	// Everything open over the page.
	s.navOpen, s.moreOpen, s.lyricsOpen = false, false, false
	s.showPanel("")
	s.paletteOpen, s.preferencesOpen, s.confirmSignOut = false, false, false
	s.newPlaylistOpen, s.newPlaylistURIs, s.creditsFor = false, nil, nil
	s.menu = menuState{}
	s.profileAsked, s.avatarWarmed = false, false
}
