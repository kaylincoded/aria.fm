package webapi

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type accountStateRT struct {
	status int
	body   string
	auth   string
}

func (rt *accountStateRT) RoundTrip(r *http.Request) (*http.Response, error) {
	rt.auth = r.Header.Get("Authorization")
	return &http.Response{StatusCode: rt.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(rt.body))}, nil
}

func TestAccountStateReadsPlanAndCountry(t *testing.T) {
	rt := &accountStateRT{status: 200, body: `{"product":"premium","country":"US","ads":"0"}`}
	s, err := getAccountState(context.Background(), &http.Client{Transport: rt}, "tok")
	if err != nil || s.Product != "premium" || s.Country != "US" {
		t.Fatalf("got %+v, %v", s, err)
	}
	if rt.auth != "Bearer tok" {
		t.Errorf("asked with %q", rt.auth)
	}
}

func TestAccountStateReportsARefusal(t *testing.T) {
	for _, rt := range []*accountStateRT{{status: 403}, {status: 200, body: "<html>"}} {
		if s, err := getAccountState(context.Background(), &http.Client{Transport: rt}, "tok"); err == nil {
			t.Errorf("status %d %q read as %+v", rt.status, rt.body, s)
		}
	}
}
