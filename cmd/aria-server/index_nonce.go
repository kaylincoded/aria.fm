package main

import (
	"crypto/rand"
	"encoding/base64"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/kataras/iris/v12"
)

// noncePlaceholder is the token frontend/index.html carries and the server
// replaces per request. It appears twice: once as the inline script's nonce
// attribute, once as the value assigned to __webpack_nonce__.
const noncePlaceholder = "__ARIA_CSP_NONCE__"

// nonceContextKey carries the per-request nonce from the header middleware to
// the index handler, so the document and the policy cannot disagree.
const nonceContextKey = "aria.csp.nonce"

// newNonce returns 128 bits of randomness, base64'd.
//
// Per request, not per build. A fixed nonce is worth nothing: it ships in a
// response header anyone who can read the page can read, so an injected
// script could simply carry it. Unpredictability is the entire mechanism.
func newNonce() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// Failing closed is right: an empty nonce matches nothing, so the
		// inline script is refused rather than a guessable one being trusted.
		return ""
	}
	return base64.StdEncoding.EncodeToString(b)
}

// serveIndex serves index.html with the request's nonce substituted in.
//
// It exists because the document is the one response whose BODY has to agree
// with the policy header. Every other asset is served straight from
// HandleDir.
func serveIndex(assets fs.FS) iris.Handler {
	return func(ctx iris.Context) {
		raw, err := readIndex(assets)
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			_, _ = ctx.WriteString("index.html unavailable")
			return
		}
		nonce := ctx.Values().GetString(nonceContextKey)
		body := strings.ReplaceAll(string(raw), noncePlaceholder, nonce)

		ctx.ContentType("text/html; charset=utf-8")
		// The document must never be cached: a cached copy would carry a
		// stale nonce that no longer matches the policy served with it, and
		// the app would come up with its inline script refused.
		ctx.Header("Cache-Control", "no-store")
		_, _ = ctx.WriteString(body)
	}
}

// readIndex reads index.html from wherever the build put it — embedded in the
// binary for a production build, from frontend/dist for a dev one.
func readIndex(assets fs.FS) ([]byte, error) {
	if assets != nil {
		f, err := assets.Open("index.html")
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return io.ReadAll(f)
	}
	return os.ReadFile("frontend/dist/index.html")
}
