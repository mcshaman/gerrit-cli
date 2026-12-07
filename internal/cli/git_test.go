package cli_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gitrepo"
)

var patchSetArgs = []string{"query", "--format=JSON", "--current-patch-set", "--patch-sets", "--", "change:1"}

// Commits of change 1's patch sets in the recorded fixture.
const (
	patchSet1 = "0000000000000000000000000000000000000009"
	patchSet2 = "0000000000000000000000000000000000000007"
)

// demoClone is an env inside a clone of demo whose branch tracks origin/main.
func demoClone(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.remote = "ssh://admin@review.example.com:29418/demo"
	e.git.Tracking = &gitrepo.Upstream{Remote: "origin", Branch: "main"}
	return e
}

func TestPush(t *testing.T) {
	e := demoClone(t)
	e.mustRun(t, "", "push", "--topic", "progress", "-r", "alice", "-r", "bob", "--cc", "carol", "--hashtag", "ux", "--wip")
	want := []string{
		"push", "-o", "topic=progress", "-o", "r=alice", "-o", "r=bob", "-o", "cc=carol", "-o", "hashtag=ux", "-o", "wip",
		"--", "origin", "HEAD:refs/for/main",
	}
	if got := e.git.Calls(); len(got) != 1 || !slices.Equal(got[0], want) {
		t.Fatalf("git calls = %q, want %q", got, want)
	}
	if len(e.fake.Calls()) != 0 {
		t.Fatalf("push contacted Gerrit over ssh: %q", e.fake.Calls())
	}
}

func TestPushDryRun(t *testing.T) {
	e := demoClone(t)
	e.mustRun(t, "push_dry_run", "push", "--branch", "stable", "--topic", "login fix", "--ready", "--dry-run")
	if got := e.git.Calls(); len(got) != 0 {
		t.Fatalf("push --dry-run ran git: %q", got)
	}
}

func TestPushBranchErrors(t *testing.T) {
	tests := []struct {
		name     string
		tracking *gitrepo.Upstream
		args     []string
		want     string
	}{
		{"no upstream", nil, nil, "pass --branch"},
		{"upstream on another remote", &gitrepo.Upstream{Remote: "github", Branch: "main"}, nil, "pass --branch"},
		{"wip and ready", &gitrepo.Upstream{Remote: "origin", Branch: "main"}, []string{"--wip", "--ready"}, "not both"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := demoClone(t)
			e.git.Tracking = tt.tracking
			res := e.run(t, append([]string{"push"}, tt.args...)...)
			if res.err == nil || !strings.Contains(res.err.Error(), tt.want) {
				t.Fatalf("push error = %v, want it to mention %q", res.err, tt.want)
			}
			if len(e.git.Calls()) != 0 {
				t.Fatalf("git calls = %q, want none", e.git.Calls())
			}
		})
	}

	// A failed push reports git's error.
	e := demoClone(t)
	e.git.Fail(errors.New("git push: exit status 1"), "push", "--", "origin", "HEAD:refs/for/main")
	if res := e.run(t, "push"); res.err == nil || !strings.Contains(res.err.Error(), "git push") {
		t.Fatalf("push error = %v, want git's error", res.err)
	}
}

func TestCheckout(t *testing.T) {
	e := demoClone(t)
	e.fake.Reply(fixture(t, "change_patch_sets.json"), patchSetArgs...)
	e.mustRun(t, "checkout_dry_run", "checkout", "1", "--host", "review.example.com", "--dry-run")
	if len(e.git.Calls()) != 0 {
		t.Fatalf("checkout --dry-run ran git: %q", e.git.Calls())
	}

	e.mustRun(t, "", "checkout", "1", "--host", "review.example.com")
	want := [][]string{
		{"fetch", "--", "origin", "refs/changes/01/1/2"},
		{"switch", "--create", "change/1/2", "FETCH_HEAD"},
		{"config", "branch.change/1/2.remote", "origin"},
		{"config", "branch.change/1/2.merge", "refs/heads/main"},
	}
	if got := e.git.Calls(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("git calls = %q, want %q", got, want)
	}
}

func TestCheckoutExistingBranch(t *testing.T) {
	e := demoClone(t)
	e.fake.Reply(fixture(t, "change_patch_sets.json"), patchSetArgs...)

	// The branch still points at patch set 1: just switch.
	e.git.Branches["change/1/1"] = patchSet1
	e.mustRun(t, "", "checkout", "1", "-s", "1", "--host", "review.example.com")
	if got := e.git.Calls(); len(got) != 1 || !slices.Equal(got[0], []string{"switch", "--", "change/1/1"}) {
		t.Fatalf("git calls = %q, want only a switch", got)
	}

	// The branch moved on: stop, unless --force.
	e.git.Branches["change/1/1"] = patchSet2
	res := e.run(t, "checkout", "1", "-s", "1", "--host", "review.example.com")
	if res.err == nil || !strings.Contains(res.err.Error(), "pass --force") {
		t.Fatalf("checkout of a moved branch: error = %v, want a hint about --force", res.err)
	}
	e.mustRun(t, "", "checkout", "1", "-s", "1", "--force", "--host", "review.example.com")
	if got := e.git.Calls(); !slices.Equal(got[len(got)-3], []string{"switch", "--force-create", "change/1/1", "FETCH_HEAD"}) {
		t.Fatalf("git calls = %q, want the branch reset", got)
	}
}

func TestCheckoutErrors(t *testing.T) {
	tests := []struct {
		name   string
		remote string
		args   []string
		want   string
	}{
		{"other project", "ssh://review.example.com:29418/tools/cli", []string{"1"}, "is in project demo, but remote origin is tools/cli"},
		{"not in a repo", "", []string{"1"}, "inside a clone of demo"},
		{"no such patch set", "ssh://review.example.com:29418/demo", []string{"1", "-s", "3"}, "has no patch set 3 (the current one is 2)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.remote = tt.remote
			e.fake.Reply(fixture(t, "change_patch_sets.json"), patchSetArgs...)
			res := e.run(t, append([]string{"checkout", "--host", "review.example.com"}, tt.args...)...)
			if res.err == nil || !strings.Contains(res.err.Error(), tt.want) {
				t.Fatalf("checkout error = %v, want it to mention %q", res.err, tt.want)
			}
			if len(e.git.Calls()) != 0 {
				t.Fatalf("git calls = %q, want none", e.git.Calls())
			}
		})
	}
}

func TestOpen(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(fixture(t, "change_current.json"), "query", "--format=JSON", "--current-patch-set", "--", "change:1")
	e.mustRun(t, "", "open", "1", "--host", "review.example.com")
	if want := []string{"https://review.example.com/c/demo/+/1"}; !slices.Equal(e.opened, want) {
		t.Fatalf("opened %q, want %q", e.opened, want)
	}
	res := e.mustRun(t, "", "open", "1", "--print", "--host", "review.example.com")
	if res.stdout != "https://review.example.com/c/demo/+/1\n" || len(e.opened) != 1 {
		t.Fatalf("open --print = %q, opened %q; want only the address printed", res.stdout, e.opened)
	}

	e.fake.Reply(`{"number":2,"subject":"No URL","currentPatchSet":{"number":1}}`,
		"query", "--format=JSON", "--current-patch-set", "--", "change:2")
	if res := e.run(t, "open", "2", "--host", "review.example.com"); res.err == nil || !strings.Contains(res.err.Error(), "canonicalWebUrl") {
		t.Fatalf("open without a URL: error = %v, want a hint about canonicalWebUrl", res.err)
	}
}

func TestChangeListRepoBranch(t *testing.T) {
	tests := []struct {
		name     string
		tracking *gitrepo.Upstream
		args     []string
		terms    []string
		note     string
	}{
		{
			name:     "project and branch",
			tracking: &gitrepo.Upstream{Remote: "origin", Branch: "main"},
			terms:    []string{"project:demo", "branch:main"},
			note:     "project demo, branch main (current repo); use --all-branches or --all-projects",
		},
		{
			name:     "--all-branches",
			tracking: &gitrepo.Upstream{Remote: "origin", Branch: "main"},
			args:     []string{"--all-branches"},
			terms:    []string{"project:demo"},
			note:     "project demo (current repo); use --all-projects",
		},
		{
			name:     "--branch wins",
			tracking: &gitrepo.Upstream{Remote: "origin", Branch: "main"},
			args:     []string{"--branch", "stable"},
			terms:    []string{"project:demo", "branch:stable"},
			note:     "project demo (current repo)",
		},
		{
			name:     "upstream on another remote",
			tracking: &gitrepo.Upstream{Remote: "github", Branch: "main"},
			terms:    []string{"project:demo"},
			note:     "project demo (current repo)",
		},
		{
			name:  "no upstream",
			terms: []string{"project:demo"},
			note:  "project demo (current repo)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := demoClone(t)
			e.git.Tracking = tt.tracking
			query := append(append([]string{"query", "--format=JSON", "--", "status:open"}, tt.terms...), "limit:25")
			e.fake.Reply(fixture(t, "changes.json"), query...)
			res := e.mustRun(t, "", append([]string{"change", "list", "--host", "review.example.com"}, tt.args...)...)
			if !strings.Contains(res.stderr, tt.note) {
				t.Fatalf("change list stderr = %q, want it to contain %q", res.stderr, tt.note)
			}
		})
	}
}
