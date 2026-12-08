package gittest_test

import (
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gitrepo"
	"github.com/mcshaman/gerrit-cli/internal/gitrepo/gittest"
)

func TestFake(t *testing.T) {
	errBoom := errors.New("boom")
	fake := gittest.New().Fail(errBoom, "fetch", "origin")
	fake.Remotes["origin"] = "ssh://review.example.com/demo"
	fake.Branches["change/1/1"] = "abc"

	if url, err := fake.RemoteURL(t.Context(), "origin"); err != nil || url != "ssh://review.example.com/demo" {
		t.Errorf("RemoteURL(origin) = %q, %v", url, err)
	}
	if _, err := fake.RemoteURL(t.Context(), "other"); err == nil {
		t.Error("RemoteURL(other) error = nil")
	}
	if _, err := fake.Upstream(t.Context()); !errors.Is(err, gitrepo.ErrNoUpstream) {
		t.Errorf("Upstream() error = %v, want ErrNoUpstream", err)
	}
	fake.Tracking = &gitrepo.Upstream{Remote: "origin", Branch: "main"}
	if up, err := fake.Upstream(t.Context()); err != nil || up.Branch != "main" {
		t.Errorf("Upstream() = %+v, %v", up, err)
	}
	if tip, _ := fake.BranchTip(t.Context(), "change/1/1"); tip != "abc" {
		t.Errorf("BranchTip() = %q", tip)
	}
	if err := fake.Run(t.Context(), io.Discard, io.Discard, "fetch", "origin"); !errors.Is(err, errBoom) {
		t.Errorf("Run(fetch) error = %v, want %v", err, errBoom)
	}
	if err := fake.Run(t.Context(), io.Discard, io.Discard, "switch", "main"); err != nil {
		t.Errorf("Run(switch) error = %v", err)
	}
	want := [][]string{{"fetch", "origin"}, {"switch", "main"}}
	if got := fake.Calls(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("Calls() = %q, want %q", got, want)
	}
	fake.Revs["FETCH_HEAD"] = "base"
	fake.Merges[gittest.MergeKey("base", "abc")] = []string{"a.txt"}
	if commit, err := fake.Commit(t.Context(), "FETCH_HEAD"); err != nil || commit != "base" {
		t.Errorf("Commit(FETCH_HEAD) = %q, %v", commit, err)
	}
	if _, err := fake.Commit(t.Context(), "HEAD"); err == nil {
		t.Error("Commit(HEAD) error = nil")
	}
	if files, err := fake.MergeTree(t.Context(), "base", "abc"); err != nil || !slices.Equal(files, []string{"a.txt"}) {
		t.Errorf("MergeTree() = %q, %v", files, err)
	}
	if _, err := fake.MergeTree(t.Context(), "base", "other"); err == nil {
		t.Error("MergeTree() of an unscripted merge: error = nil")
	}
	if _, err := fake.Log(t.Context(), 2); err == nil {
		t.Error("Log() without a commit: error = nil")
	}
	fake.HEAD = gitrepo.Head{Commit: "c2"}
	fake.Parents = []gitrepo.Head{{Commit: "c1"}}
	if log, err := fake.Log(t.Context(), 5); err != nil || len(log) != 2 || log[1].Commit != "c1" {
		t.Errorf("Log(5) = %+v, %v", log, err)
	}
	fake.DefaultBranches["origin"] = "main"
	if b, _ := fake.DefaultBranch(t.Context(), "origin"); b != "main" {
		t.Errorf("DefaultBranch(origin) = %q", b)
	}
	if got := fake.CommandLine("switch", "a b"); got != "git switch 'a b'" {
		t.Errorf("CommandLine() = %q", got)
	}
}
