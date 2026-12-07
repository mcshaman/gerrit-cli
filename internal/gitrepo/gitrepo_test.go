package gitrepo_test

import (
	"os/exec"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gitrepo"
)

func TestParseRemoteURL(t *testing.T) {
	tests := []struct {
		raw  string
		want gitrepo.Remote
		ok   bool
	}{
		{"ssh://alice@review.example.com:29418/tools/demo", gitrepo.Remote{Scheme: "ssh", Host: "review.example.com", Port: 29418, Project: "tools/demo"}, true},
		{"ssh://review/demo.git", gitrepo.Remote{Scheme: "ssh", Host: "review", Project: "demo"}, true},
		{"https://review.example.com/a/tools/demo", gitrepo.Remote{Scheme: "https", Host: "review.example.com", Project: "tools/demo"}, true},
		{"http://review.example.com:8080/demo/", gitrepo.Remote{Scheme: "http", Host: "review.example.com", Port: 8080, Project: "demo"}, true},
		{"alice@review:tools/demo.git", gitrepo.Remote{Scheme: "scp", Host: "review", Project: "tools/demo"}, true},
		{"review:demo", gitrepo.Remote{Scheme: "scp", Host: "review", Project: "demo"}, true},
		{"/srv/git/demo.git", gitrepo.Remote{}, false},
		{"../demo", gitrepo.Remote{}, false},
		{"ssh://review.example.com/", gitrepo.Remote{}, false},
		{"file:///srv/demo", gitrepo.Remote{}, false},
	}
	for _, tt := range tests {
		got, ok := gitrepo.ParseRemoteURL(tt.raw)
		if ok != tt.ok || got != tt.want {
			t.Errorf("ParseRemoteURL(%q) = %+v, %v; want %+v, %v", tt.raw, got, ok, tt.want, tt.ok)
		}
	}
}

func TestMatches(t *testing.T) {
	sshRemote := gitrepo.Remote{Scheme: "ssh", Host: "review.example.com", Port: 29418}
	if !sshRemote.Matches("REVIEW.example.com", 0) {
		t.Error("same host should match")
	}
	if !sshRemote.Matches("review-alias", 29418) {
		t.Error("ssh remote on the configured port should match an ssh alias")
	}
	if sshRemote.Matches("other", 2222) {
		t.Error("different host and port should not match")
	}
	https := gitrepo.Remote{Scheme: "https", Host: "review.example.com", Port: 29418}
	if https.Matches("review-alias", 29418) {
		t.Error("only ssh remotes match by port")
	}
}

func TestRemoteURL(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q"},
		{"remote", "add", "origin", "ssh://review.example.com:29418/demo"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	t.Chdir(dir)

	got, err := gitrepo.RemoteURL(t.Context(), "origin")
	if err != nil || got != "ssh://review.example.com:29418/demo" {
		t.Fatalf("RemoteURL(origin) = %q, %v", got, err)
	}
	if _, err := gitrepo.RemoteURL(t.Context(), "missing"); err == nil {
		t.Fatal("RemoteURL(missing) error = nil")
	}
}
