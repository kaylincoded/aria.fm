package statsfm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMeParsesUserAnd401(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/me" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"item":{"id":"u1","customId":"kaylin","displayName":"Kaylin","isPlus":true}}`))
	}))
	defer srv.Close()

	c := &Client{http: srv.Client(), base: srv.URL}

	u, err := c.Me(context.Background(), "good-token")
	if err != nil {
		t.Fatalf("Me(good): %v", err)
	}
	if u.DisplayName != "Kaylin" || !u.IsPlus || u.ID != "u1" {
		t.Errorf("parsed user = %+v", u)
	}

	if _, err := c.Me(context.Background(), "bad-token"); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("Me(bad) err = %v, want ErrUnauthorized", err)
	}

	if _, err := c.Me(context.Background(), ""); !errors.Is(err, ErrNoToken) {
		t.Errorf("Me(empty) err = %v, want ErrNoToken", err)
	}
}
