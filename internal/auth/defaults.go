package auth

// DefaultClientID is the OAuth client_id registered for Aria.fm on the
// Spotify developer dashboard. It is not a secret (PKCE doesn't use a
// client secret; the redirect URI plus PKCE verifier provide proof of
// possession), so committing it to source is fine.
const DefaultClientID = "1c4416e8bb8a4a09979dd5d7638c83a6"

// DefaultRedirectURI matches the loopback URL registered in the Spotify
// dashboard for DefaultClientID. The loopback HTTP server in
// runCallbackServer binds to the host:port portion.
const DefaultRedirectURI = "http://127.0.0.1:8888/callback"

// DefaultScopes covers everything Aria's M0 + M1 slices touch:
// playback control, currently-playing readout, library reads, and the
// "streaming" scope required for Spotify Connect device emission.
var DefaultScopes = []string{
	"user-read-playback-state",
	"user-modify-playback-state",
	"user-read-currently-playing",
	"streaming",
	"user-library-read",
	"playlist-read-private",
	"playlist-read-collaborative",
	"user-read-private",
	"user-read-email",
}
