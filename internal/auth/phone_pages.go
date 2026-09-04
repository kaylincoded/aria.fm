package auth

import (
	"fmt"
	"html"
	"net/http"
)

// The pages the phone-link listener serves to the phone's browser
// (aria.fm-xzbk.2). Same inline dark card as the loopback callback pages, so
// the two ends of a sign-in look like one product. The copy is in the
// listener's register: it says what the person should do next and nothing
// about how the exchange works — no protocol vocabulary that a reader would
// have to know to be reassured by.
//
// Each page is (status, title, body); phonePage renders one and escapes both
// strings, so a future page that interpolates request text cannot echo
// markup into a page served on the LAN.
type phonePageSpec struct {
	status int
	title  string
	body   string
}

var (
	phonePageDone = phonePageSpec{http.StatusOK,
		"Done.",
		"Back to your computer — aria.fm is finishing up there."}
	phonePageDenied = phonePageSpec{http.StatusOK,
		"Spotify didn't grant access.",
		"Back on your computer, try again."}
	phonePageExpired = phonePageSpec{http.StatusGone,
		"This code expired.",
		"Scan the new one on your computer."}
	phonePageUsed = phonePageSpec{http.StatusConflict,
		"This code was already used.",
		"Check your computer."}
	phonePageBadRequest = phonePageSpec{http.StatusBadRequest,
		"This link isn't valid.",
		"Scan the code on your computer again."}
	phonePageExchangeFailed = phonePageSpec{http.StatusBadGateway,
		"Something went wrong finishing sign-in.",
		"Tap New code on your computer and scan again."}
)

const phonePageTemplate = `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>aria.fm</title>
<style>body{font-family:system-ui;background:#0a0a0a;color:#eee;display:flex;align-items:center;justify-content:center;min-height:100vh;margin:0;padding:1rem;box-sizing:border-box}
.card{padding:2rem 1.75rem;border:1px solid #222;border-radius:12px;text-align:center;max-width:22rem}
.wordmark{font-size:1.125rem;letter-spacing:-.02em;color:#eee;margin:0 0 1.25rem}
h1{margin:0 0 .5rem;font-weight:500;font-size:1.25rem}p{margin:0;color:#888;line-height:1.45}</style></head>
<body><div class="card"><div class="wordmark">aria<span style="color:hsl(350 80%% 60%%)">.fm</span></div><h1>%s</h1><p>%s</p></div></body></html>`

// phonePage renders one phone-facing page. Both arguments are escaped.
func phonePage(title, body string) string {
	return fmt.Sprintf(phonePageTemplate, html.EscapeString(title), html.EscapeString(body))
}

// writePhonePage sends a phone page with the headers every response from the
// listener carries: no caching (the page reports a one-time outcome), no
// referrer (the phone must not leak the LAN URL onward).
func writePhonePage(w http.ResponseWriter, spec phonePageSpec) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(spec.status)
	_, _ = fmt.Fprint(w, phonePage(spec.title, spec.body))
}
