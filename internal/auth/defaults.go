package auth

// DefaultClientID is the OAuth client_id registered for Aria.fm on the
// Spotify developer dashboard. It is not a secret (PKCE doesn't use a
// client secret; the redirect URI plus PKCE verifier provide proof of
// possession), so committing it to source is fine.
const DefaultClientID = "1c4416e8bb8a4a09979dd5d7638c83a6"

// DefaultRedirectURI matches the loopback URL registered in the Spotify
// dashboard for DefaultClientID. listenCallback binds to the host:port
// portion.
const DefaultRedirectURI = "http://127.0.0.1:8888/callback"

// PhoneRedirectURI is where Spotify sends the phone after consent in the
// phone-link flow (aria.fm-xzbk.2). The page there bounces to the desktop's
// LAN listener; it must be registered on DefaultClientID in the Spotify
// dashboard alongside DefaultRedirectURI. Only the Web API grant can take
// this path: SessionClientID's redirect URIs are librespot's to configure,
// not ours (see SessionRedirectURI).
const PhoneRedirectURI = "https://aria.fm/auth/callback"

// The librespot session needs its own grant, minted by the client-id
// librespot itself uses. Aria's registered client-id cannot serve it:
// Spotify binds the access point's reusable credential to whichever
// client-id produced the OAuth token, login5's /v3/login only honours
// first-party ids, and spclient's connect-state PUT — the call that
// registers Aria as a Connect device — 403s for a third-party bearer
// regardless of scopes (verified 2026-08-10 with app-remote-control
// granted). Conversely this id is heavily rate-limited on the Web API
// (429 on every call, while the Aria-id token succeeds), so it is used
// ONLY for lrs_start_with_token. Two grants, each where it is accepted.
const (
	// SessionClientID is librespot's KEYMASTER_CLIENT_ID — the id its own
	// OAuth flow uses, and the one whose tokens spclient accepts.
	SessionClientID = "65b708073fc0480ea92a077233ca87bd"
	// SessionRedirectURI is the loopback URI registered for
	// SessionClientID. librespot uses this exact host, port and path; it
	// is not ours to choose.
	SessionRedirectURI = "http://127.0.0.1:5588/login"
	// SessionKeyringUser keeps this grant in its own keyring entry so it
	// and the Web API grant refresh independently.
	SessionKeyringUser = "spotify-librespot"
)

// SessionScopes is what the librespot session needs and nothing more —
// the account reads and library writes stay on the Web API grant.
var SessionScopes = []string{
	"streaming",
	"app-remote-control",
	"user-read-playback-state",
	"user-modify-playback-state",
	"user-read-currently-playing",
	"user-read-private",
	"user-read-email",
}

// DefaultScopes covers everything Aria touches through M2: playback
// control, currently-playing readout, library + follow reads and writes
// (the right-click Save / Follow context-menu actions), playlist reads
// and modifies, and the "streaming" scope required for Spotify Connect
// device emission.
var DefaultScopes = []string{
	"user-read-playback-state",
	"user-modify-playback-state",
	"user-read-currently-playing",
	"streaming",
	"user-library-read",
	"user-library-modify",
	"user-follow-read",
	"user-follow-modify",
	"playlist-read-private",
	"playlist-read-collaborative",
	"playlist-modify-private",
	"playlist-modify-public",
	"user-read-private",
	"user-read-email",
}
