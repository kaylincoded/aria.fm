// Command client-id-probe compares what the Web API gives two
// registered client ids for the calls internal/webapi makes: aria.fm's own,
// and one a listener registered themselves (aria.fm-gq6v).
//
// It asks for consent once per client id, keeps both grants in memory (the
// keyring is never touched), and changes nothing on the account: reads are
// reads, and each write is sent without the ids it needs, so a call that
// exists answers 400 and one that is withheld answers 403, 404 or 410.
//
//	go run ./cmd/client-id-probe -client-id <id> [-redirect http://127.0.0.1:8888/callback]
//
// With -writes it signs in with the one client id and saves, then removes,
// one of everything (writes.go). That is for a test account: the consent
// page is printed, not opened, so it can go to the browser that account is
// signed in to.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"aria.fm/internal/webapi"
	"aria.fm/provider/spotify/auth"
)

// memory is a provider's secrets, kept for this run only.
type memory map[string][]byte

func (m memory) Get(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := m[key]
	return v, ok, nil
}

func (m memory) Set(_ context.Context, key string, value []byte) error {
	m[key] = value
	return nil
}

func (m memory) Delete(_ context.Context, key string) error {
	delete(m, key)
	return nil
}

type answer struct {
	status int
	body   any
	note   string
}

func main() {
	id := flag.String("client-id", "", "the client id to compare with aria.fm's own")
	redirect := flag.String("redirect", auth.DefaultRedirectURI, "a redirect URI registered for -client-id")
	writes := flag.Bool("writes", false, "save and remove one of everything on a test account, with -client-id alone")
	flag.Parse()
	if *id == "" {
		log.Fatal("-client-id is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Minute)
	defer cancel()
	if *writes {
		m := newManager(*id, *redirect)
		page, wait, err := m.StartSignIn()
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("open this in the test account's browser:\n%s\n", page)
		if err := wait(ctx); err != nil {
			log.Fatal(err)
		}
		if err := provesWrites(ctx, webapi.New(m)); err != nil {
			log.Fatalf("\n%v", err)
		}
		return
	}
	theirs := signIn(ctx, "the client id given", *id, *redirect)
	ours := signIn(ctx, "aria.fm's own client id", auth.DefaultClientID, auth.DefaultRedirectURI)

	me := call(ctx, ours, "GET", "/v1/me")
	user := text(me.body, "id")
	owned, followed := playlists(call(ctx, ours, "GET", "/v1/me/playlists?limit=50").body, user)

	const (
		track  = "56Tl3UgyZTqfZtvFNS31wm"
		artist = "6FBDaR13swtiWwGhX1WQsP"
	)
	album := text(call(ctx, ours, "GET", "/v1/tracks/"+track).body, "album", "id")
	calls := [][2]string{
		{"GET", "/v1/me"},
		{"GET", "/v1/tracks/" + track},
		{"GET", "/v1/tracks?ids=" + track},
		{"GET", "/v1/albums/" + album},
		{"GET", "/v1/albums?ids=" + album},
		{"GET", "/v1/albums/" + album + "/tracks?limit=50"},
		{"GET", "/v1/artists/" + artist},
		{"GET", "/v1/artists?ids=" + artist},
		{"GET", "/v1/artists/" + artist + "/top-tracks?market=US"},
		{"GET", "/v1/artists/" + artist + "/albums?limit=50"},
		{"GET", "/v1/artists/" + artist + "/albums?limit=10"},
		{"GET", "/v1/search?q=iris&type=track,artist,album,playlist&limit=50"},
		{"GET", "/v1/search?q=iris&type=track,artist,album,playlist&limit=10"},
		{"GET", "/v1/me/tracks?limit=50"},
		{"GET", "/v1/me/albums?limit=50"},
		{"GET", "/v1/me/following?type=artist&limit=50"},
		{"GET", "/v1/me/playlists?limit=50"},
		{"GET", "/v1/me/player"},
		{"GET", "/v1/me/player/devices"},
		{"GET", "/v1/me/player/currently-playing"},
		{"GET", "/v1/me/player/queue"},
		{"GET", "/v1/me/tracks/contains?ids=" + track},
		{"GET", "/v1/me/albums/contains?ids=" + album},
		{"GET", "/v1/me/following/contains?type=artist&ids=" + artist},
		{"GET", "/v1/me/library/contains?uris=spotify:track:" + track},
		{"PUT", "/v1/me/tracks"},
		{"DELETE", "/v1/me/tracks"},
		{"PUT", "/v1/me/albums"},
		{"PUT", "/v1/me/following?type=artist"},
		{"PUT", "/v1/me/library"},
		{"DELETE", "/v1/me/library"},
		{"POST", "/v1/me/player/queue"},
		{"POST", "/v1/users/" + user + "/playlists"},
		{"POST", "/v1/me/playlists"},
	}
	for _, p := range [][2]string{{"owned", owned}, {"followed", followed}} {
		if p[1] == "" {
			fmt.Printf("no %s playlist to read\n", p[0])
			continue
		}
		base := "/v1/playlists/" + p[1]
		calls = append(calls, [2]string{"GET", base}, [2]string{"GET", base + "/tracks?limit=100"}, [2]string{"GET", base + "/items?limit=50"})
		if p[0] == "owned" {
			calls = append(calls, [2]string{"POST", base + "/tracks"}, [2]string{"POST", base + "/items"})
		}
	}

	hide := strings.NewReplacer(user, "{me}", owned, "{owned}", followed, "{followed}", track, "{track}", artist, "{artist}", album, "{album}")
	if owned == "" || followed == "" || album == "" || user == "" {
		// An empty old string would match everywhere.
		hide = strings.NewReplacer(track, "{track}", artist, "{artist}")
	}
	fmt.Printf("\n%-5s %-5s  call\n", "ours", "given")
	for _, c := range calls {
		a, b := call(ctx, ours, c[0], c[1]), call(ctx, theirs, c[0], c[1])
		mark := " "
		if a.status != b.status {
			mark = "*"
		}
		fmt.Printf("%-5d %-5d%s %s %s\n", a.status, b.status, mark, c[0], hide.Replace(c[1]))
		if mark == "*" && b.note != "" {
			fmt.Printf("              given: %s\n", hide.Replace(b.note))
		}
		if a.status == 200 && b.status == 200 {
			if d := missing(a.body, b.body); len(d) > 0 {
				fmt.Printf("              fields only ours gets: %s\n", strings.Join(d, ", "))
			}
			if d := missing(b.body, a.body); len(d) > 0 {
				fmt.Printf("              fields only the given id gets: %s\n", strings.Join(d, ", "))
			}
		}
	}
}

func newManager(id, redirect string) *auth.Manager {
	m, err := auth.New(auth.Config{ClientID: id, RedirectURI: redirect, Scopes: auth.DefaultScopes, Secrets: memory{}})
	if err != nil {
		log.Fatal(err)
	}
	return m
}

func signIn(ctx context.Context, name, id, redirect string) *auth.Manager {
	m := newManager(id, redirect)
	log.Printf("approve %s in the browser", name)
	if err := m.SignIn(ctx); err != nil {
		log.Fatalf("sign in with %s: %v", name, err)
	}
	return m
}

func call(ctx context.Context, m *auth.Manager, method, path string) answer {
	for try := 0; ; try++ {
		token, err := m.GetAccessToken(ctx)
		if err != nil {
			log.Fatal(err)
		}
		req, err := http.NewRequestWithContext(ctx, method, "https://api.spotify.com"+path, nil)
		if err != nil {
			log.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return answer{note: err.Error()}
		}
		raw, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		out := answer{status: resp.StatusCode}
		_ = json.Unmarshal(raw, &out.body)
		if resp.StatusCode == http.StatusTooManyRequests {
			out.note = "Retry-After " + resp.Header.Get("Retry-After")
			if d, err := time.ParseDuration(resp.Header.Get("Retry-After") + "s"); err == nil && d <= 10*time.Second && try < 2 {
				time.Sleep(d + time.Second)
				continue
			}
		} else if resp.StatusCode >= 400 {
			out.note = text(out.body, "error", "message")
		}
		time.Sleep(150 * time.Millisecond)
		return out
	}
}

func text(v any, keys ...string) string {
	for _, k := range keys {
		m, _ := v.(map[string]any)
		v = m[k]
	}
	s, _ := v.(string)
	return s
}

func playlists(v any, user string) (owned, followed string) {
	m, _ := v.(map[string]any)
	items, _ := m["items"].([]any)
	for _, it := range items {
		id := text(it, "id")
		if text(it, "owner", "id") == user {
			if owned == "" {
				owned = id
			}
		} else if followed == "" {
			followed = id
		}
	}
	return owned, followed
}

// missing lists the field paths a has and b doesn't, reading every element
// of a list as one, and leaving out what is under a field already missing.
func missing(a, b any) []string {
	have, want := map[string]bool{}, map[string]bool{}
	fields(b, "", have)
	fields(a, "", want)
	var out []string
	for f := range want {
		parent := ""
		if i := strings.LastIndexByte(f, '.'); i >= 0 {
			parent = f[:i]
		}
		if !have[f] && (parent == "" || have[parent]) {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

func fields(v any, at string, into map[string]bool) {
	switch v := v.(type) {
	case map[string]any:
		for k, child := range v {
			p := strings.TrimPrefix(at+"."+k, ".")
			into[p] = true
			fields(child, p, into)
		}
	case []any:
		for _, child := range v {
			fields(child, at, into)
		}
	}
}
