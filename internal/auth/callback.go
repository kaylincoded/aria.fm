package auth

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log"
	"net"
	"net/http"
	"net/url"
	"time"
)

// callbackHeaderTimeout bounds how long the loopback server waits for a
// client to finish sending request headers (gosec G112). The only legitimate
// client is the user's browser on the same machine; anything slower is a
// stuck socket, not a user.
const callbackHeaderTimeout = 5 * time.Second

// callbackResult is what the loopback server delivers back to SignIn.
type callbackResult struct {
	code string
	err  error
}

// listenCallback binds the loopback listener for the OAuth redirect and
// returns it alongside the parsed redirect URL (the caller needs its
// path to register the handler).
//
// Bind BEFORE opening the browser. Spotify can redirect the user-agent
// back to the loopback faster than a later net.Listen call runs —
// especially when consent is already cached and a browser is already
// open — and the redirect then lands on a port nothing is listening on
// yet, surfacing as ERR_CONNECTION_REFUSED.
func listenCallback(redirectURI string) (net.Listener, *url.URL, error) {
	u, err := url.Parse(redirectURI)
	if err != nil {
		return nil, nil, fmt.Errorf("auth: parse redirect URI: %w", err)
	}
	ln, err := net.Listen("tcp", u.Host)
	if err != nil {
		return nil, nil, fmt.Errorf("%w %s: %w", ErrBind, u.Host, err)
	}
	return ln, u, nil
}

// callbackHandler serves the single redirect route. It writes a page for the
// browser and delivers the outcome on resultCh.
//
// The send is non-blocking: resultCh has room for exactly one result and the
// first hit is the one that counts. A browser retry, a prefetch or a second
// tab that reaches the route after that would otherwise park its handler
// goroutine on the full channel until the process exits (aria.fm-xzbk).
func callbackHandler(expectedState string, resultCh chan<- callbackResult) http.HandlerFunc {
	deliver := func(res callbackResult) {
		select {
		case resultCh <- res:
		default:
		}
	}
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		log.Printf("auth: callback hit: %s (error=%q hasCode=%t)", r.URL.Path, q.Get("error"), q.Get("code") != "")

		if errCode := q.Get("error"); errCode != "" {
			// Escaped: the error code is attacker-controlled query text
			// rendered into a page on the user's loopback origin.
			fmt.Fprintf(w, htmlError, html.EscapeString(errCode))
			deliver(callbackResult{err: fmt.Errorf("%w: %s", ErrConsentDenied, errCode)})
			return
		}

		if got := q.Get("state"); got != expectedState {
			fmt.Fprint(w, htmlStateMismatch)
			deliver(callbackResult{err: ErrStateMismatch})
			return
		}

		code := q.Get("code")
		if code == "" {
			fmt.Fprint(w, htmlMissingCode)
			deliver(callbackResult{err: ErrMissingCode})
			return
		}

		fmt.Fprint(w, htmlSuccess)
		deliver(callbackResult{code: code})
	}
}

// serveCallback serves on a pre-bound listener and blocks until Spotify
// redirects the user-agent back with ?code=... (success) or ?error=...
// (denial). The supplied state must echo back exactly. Takes ownership
// of ln and closes it on return.
//
// Returns the authorization code on success.
func serveCallback(ctx context.Context, ln net.Listener, path, expectedState string) (string, error) {
	resultCh := make(chan callbackResult, 1)
	mux := http.NewServeMux()
	mux.HandleFunc(path, callbackHandler(expectedState, resultCh))

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: callbackHeaderTimeout}
	serveErrCh := make(chan error, 1)
	go func() { serveErrCh <- srv.Serve(ln) }()

	serveDone := false
	defer func() {
		shutdownCtx, cancel := context.WithCancel(context.Background())
		cancel()
		_ = srv.Shutdown(shutdownCtx)
		// Shutdown closes only the listeners Serve has registered. A cancel
		// that lands before the Serve goroutine reaches that point (a
		// CancelSignIn racing the click that started it) would leave the
		// port bound until the goroutine is scheduled, and the next attempt
		// would fail with ErrBind against ourselves. Close ln directly and
		// join Serve so the listener is provably closed when Wait returns
		// (aria.fm-xzbk).
		_ = ln.Close()
		if !serveDone {
			<-serveErrCh
		}
	}()

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case err := <-serveErrCh:
		serveDone = true
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return "", fmt.Errorf("%w: %w", ErrCallbackExited, err)
		}
		return "", ErrCallbackExited
	case res := <-resultCh:
		return res.code, res.err
	}
}

const htmlSuccess = `<!doctype html><html><head><meta charset="utf-8"><title>aria.fm — signed in</title>
<style>body{font-family:system-ui;background:#0a0a0a;color:#eee;display:flex;align-items:center;justify-content:center;height:100vh;margin:0}
.card{padding:2rem 3rem;border:1px solid #222;border-radius:12px;text-align:center}
h1{margin:0 0 .5rem;font-weight:500}p{margin:0;color:#888}</style></head>
<body><div class="card"><h1>Signed in to Spotify</h1><p>You can close this tab and return to aria.fm.</p></div></body></html>`

const htmlError = `<!doctype html><html><head><meta charset="utf-8"><title>aria.fm — error</title>
<style>body{font-family:system-ui;background:#0a0a0a;color:#eee;display:flex;align-items:center;justify-content:center;height:100vh;margin:0}
.card{padding:2rem 3rem;border:1px solid #422;border-radius:12px;text-align:center}
h1{margin:0 0 .5rem;font-weight:500;color:#f88}p{margin:0;color:#888}</style></head>
<body><div class="card"><h1>Sign-in failed</h1><p>Spotify returned: %s</p></div></body></html>`

const htmlStateMismatch = `<!doctype html><html><body><h1>State mismatch</h1><p>Possible CSRF — close this tab and try again.</p></body></html>`

const htmlMissingCode = `<!doctype html><html><body><h1>Missing authorization code</h1></body></html>`
