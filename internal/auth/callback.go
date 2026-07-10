package auth

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
)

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
		return nil, nil, fmt.Errorf("auth: bind %s: %w", u.Host, err)
	}
	return ln, u, nil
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
	mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		log.Printf("auth: callback hit: %s (error=%q hasCode=%t)", r.URL.Path, q.Get("error"), q.Get("code") != "")

		if errCode := q.Get("error"); errCode != "" {
			fmt.Fprintf(w, htmlError, errCode)
			resultCh <- callbackResult{err: fmt.Errorf("auth: spotify denied: %s", errCode)}
			return
		}

		if got := q.Get("state"); got != expectedState {
			fmt.Fprint(w, htmlStateMismatch)
			resultCh <- callbackResult{err: errors.New("auth: state mismatch (possible CSRF)")}
			return
		}

		code := q.Get("code")
		if code == "" {
			fmt.Fprint(w, htmlMissingCode)
			resultCh <- callbackResult{err: errors.New("auth: callback missing code")}
			return
		}

		fmt.Fprint(w, htmlSuccess)
		resultCh <- callbackResult{code: code}
	})

	srv := &http.Server{Handler: mux}
	serveErrCh := make(chan error, 1)
	go func() { serveErrCh <- srv.Serve(ln) }()

	defer func() {
		shutdownCtx, cancel := context.WithCancel(context.Background())
		cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case err := <-serveErrCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return "", fmt.Errorf("auth: callback server: %w", err)
		}
		return "", errors.New("auth: callback server exited before result")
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
