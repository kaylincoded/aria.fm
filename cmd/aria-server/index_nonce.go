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

// newNonce returns 128 bits of randomness, base64'd. Per request, not per
// build: a fixed nonce is readable from any response, so an injected script
// could carry it.
func newNonce() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// Failing closed is right: an empty nonce matches nothing, so the
		// inline script is refused rather than a guessable one being trusted.
		return ""
	}
	return base64.StdEncoding.EncodeToString(b)
}

// serveIndex serves index.html with the request's nonce substituted in; it is
// the one response whose body must agree with the policy header.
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
		// A cached copy would carry a stale nonce that no longer matches the
		// policy, and the inline script would be refused.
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
