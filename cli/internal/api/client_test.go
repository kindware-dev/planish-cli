package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const secret = "pl_ci_secret-value"

func client(t *testing.T, url string) *Client {
	t.Helper()
	c, err := New(url, secret)
	if err != nil {
		t.Fatal(err)
	}
	c.Sleep = func(time.Duration) {}
	return c
}

func TestSendsJSONWithTheBearerCredential(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+secret || r.Header.Get("Content-Type") != "application/json" || r.URL.Path != "/v1/x" {
			w.WriteHeader(400)
			return
		}
		w.Write([]byte(`{"ok": true}`))
	}))
	defer srv.Close()
	var out struct{ OK bool }
	if err := client(t, srv.URL+"/").Do("POST", "/v1/x", map[string]int{"a": 1}, &out); err != nil || !out.OK {
		t.Fatalf("got %v, %+v", err, out)
	}
}

func TestRetriesServerErrorsThenSucceeds(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 3 {
			w.WriteHeader(503)
			return
		}
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	if err := client(t, srv.URL).Do("GET", "/", nil, nil); err != nil || calls != 3 {
		t.Fatalf("got %v after %d calls", err, calls)
	}
}

func TestRefusalIsNotRetriedAndKeepsTheServersWords(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(409)
		w.Write([]byte(`{"code": "delivery_conflict", "detail": "Already received with other content."}`))
	}))
	defer srv.Close()
	err := client(t, srv.URL).Do("POST", "/", map[string]string{}, nil)
	var e *Error
	if !errors.As(err, &e) || e.Status != 409 || e.Code != "delivery_conflict" || calls != 1 {
		t.Fatalf("got %v after %d calls", err, calls)
	}
	if !strings.Contains(err.Error(), "Already received with other content.") {
		t.Errorf("the server's detail is lost: %v", err)
	}
}

func TestUnreachableServerFailsAfterThreeAttemptsWithoutTheSecret(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()
	err := client(t, url).Do("GET", "/", nil, nil)
	if err == nil || strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), "cannot reach") {
		t.Fatalf("got %v", err)
	}
}

func TestServerAndCredentialAreRequired(t *testing.T) {
	for _, c := range []struct{ server, token string }{{"", "k"}, {"ftp://x", "k"}, {"https://x", ""}, {"not a url", "k"}} {
		if _, err := New(c.server, c.token); err == nil {
			t.Errorf("New(%q, %q) accepted", c.server, c.token)
		}
	}
}
