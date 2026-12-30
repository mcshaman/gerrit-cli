package gerritrest_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gerritrest"
)

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, token, ok := r.BasicAuth()
		switch {
		case !ok || user != "alice" || token != "t0ken":
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/r/a/changes/1" && r.URL.Query()["o"][0] == "LABELS":
			_, _ = w.Write([]byte(")]}'\n{\"_number\":1}"))
		case r.URL.Path == "/r/a/plain":
			_, _ = w.Write([]byte("<html>"))
		default:
			http.Error(w, "Not found: "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := &gerritrest.Client{URL: srv.URL + "/r/", User: "alice", Token: "t0ken", HTTP: srv.Client()}
	body, err := c.Get(t.Context(), "changes/1?o=LABELS")
	if err != nil || strings.TrimSpace(string(body)) != `{"_number":1}` {
		t.Fatalf("Get() = %q, %v", body, err)
	}

	tests := map[string]struct {
		client gerritrest.Client
		path   string
		want   string
	}{
		"bad token":   {gerritrest.Client{URL: srv.URL + "/r", User: "alice", Token: "wrong"}, "changes/1?o=LABELS", "refused the HTTP access token for alice"},
		"not found":   {gerritrest.Client{URL: srv.URL + "/r", User: "alice", Token: "t0ken"}, "changes/2", "404 Not Found: Not found: /r/a/changes/2"},
		"not gerrit":  {gerritrest.Client{URL: srv.URL + "/r", User: "alice", Token: "t0ken"}, "plain", "is http_url right?"},
		"bad url":     {gerritrest.Client{URL: "review.example.com", User: "alice", Token: "t0ken"}, "changes/1", "not a web address"},
		"unreachable": {gerritrest.Client{URL: "http://127.0.0.1:1/", User: "alice", Token: "t0ken"}, "changes/1", "GET changes/1"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := tt.client.Get(t.Context(), tt.path)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Get() error = %v, want it to contain %q", err, tt.want)
			}
			if strings.Contains(err.Error(), tt.client.Token) && tt.client.Token != "" {
				t.Fatalf("Get() error %q shows the token", err)
			}
		})
	}
}

func TestPost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, token, _ := r.BasicAuth()
		if r.Method != http.MethodPost || user != "alice" || token != "t0ken" || r.URL.Path != "/a/changes/1/rebase:chain" {
			http.Error(w, "Change 1 could not be rebased", http.StatusConflict)
			return
		}
		_, _ = w.Write([]byte(")]}'\n{}"))
	}))
	defer srv.Close()

	c := &gerritrest.Client{URL: srv.URL, User: "alice", Token: "t0ken"}
	if body, err := c.Post(t.Context(), "changes/1/rebase:chain"); err != nil || strings.TrimSpace(string(body)) != "{}" {
		t.Fatalf("Post() = %q, %v", body, err)
	}
	_, err := c.Post(t.Context(), "changes/2/rebase:chain")
	if want := "POST changes/2/rebase:chain: 409 Conflict: Change 1 could not be rebased"; err == nil || err.Error() != want {
		t.Fatalf("Post() refused: error = %v, want %q", err, want)
	}
}

func TestPostCommand(t *testing.T) {
	c := &gerritrest.Client{URL: "https://example.com/r/", User: "alice smith", Token: "t0ken"}
	got, err := c.PostCommand("changes/1/rebase:chain")
	if want := "curl --request POST --user 'alice smith' https://example.com/r/a/changes/1/rebase:chain"; err != nil || got != want {
		t.Fatalf("PostCommand() = %q, %v; want %q", got, err, want)
	}
	c.URL = "review.example.com"
	if _, err := c.PostCommand("changes/1"); err == nil || !strings.Contains(err.Error(), "not a web address") {
		t.Fatalf("PostCommand() with a bad url: error = %v", err)
	}
}
