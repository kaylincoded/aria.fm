package auth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
)

// callbackResult is what the loopback server delivers back to SignIn.
type callbackResult struct {
	code string
	err  error
}

// runCallbackServer starts an HTTP server bound to redirectURI and blocks
// until Spotify redirects the user-agent back with ?code=... (success) or
// ?error=... (denial). The supplied state must echo back exactly.
//
// Returns the authorization code on success.
func runCallbackServer(ctx context.Context, redirectURI, expectedState string) (string, error) {
	u, err := url.Parse(redirectURI)
	if err != nil {
		return "", fmt.Errorf("auth: parse redirect URI: %w", err)
	}

	ln, err := net.Listen("tcp", u.Host)
	if err != nil {
		return "", fmt.Errorf("auth: bind %s: %w", u.Host, err)
	}

	resultCh := make(chan callbackResult, 1)
	mux := http.NewServeMux()
	mux.HandleFunc(u.Path, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()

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

const htmlSuccess = `<!doctype html><html><head><meta charset="utf-8"><title>Aria — signed in</title>
<style>body{font-family:system-ui;background:#0a0a0a;color:#eee;display:flex;align-items:center;justify-content:center;height:100vh;margin:0}
.card{padding:2rem 3rem;border:1px solid #222;border-radius:12px;text-align:center}
h1{margin:0 0 .5rem;font-weight:500}p{margin:0;color:#888}</style></head>
<body><div class="card"><h1>Signed in to Spotify</h1><p>You can close this tab and return to Aria.</p></div></body></html>`

const htmlError = `<!doctype html><html><head><meta charset="utf-8"><title>Aria — error</title>
<style>body{font-family:system-ui;background:#0a0a0a;color:#eee;display:flex;align-items:center;justify-content:center;height:100vh;margin:0}
.card{padding:2rem 3rem;border:1px solid #422;border-radius:12px;text-align:center}
h1{margin:0 0 .5rem;font-weight:500;color:#f88}p{margin:0;color:#888}</style></head>
<body><div class="card"><h1>Sign-in failed</h1><p>Spotify returned: %s</p></div></body></html>`

const htmlStateMismatch = `<!doctype html><html><body><h1>State mismatch</h1><p>Possible CSRF — close this tab and try again.</p></body></html>`

const htmlMissingCode = `<!doctype html><html><body><h1>Missing authorization code</h1></body></html>`
