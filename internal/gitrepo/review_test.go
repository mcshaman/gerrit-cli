package gitrepo_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gitrepo"
)

func TestPushArgs(t *testing.T) {
	got, err := gitrepo.PushArgs("origin", "main", gitrepo.PushOptions{
		Topic:     "login fix",
		Reviewers: []string{"alice", "Release Team"},
		CC:        []string{"bob@example.com"},
		Hashtags:  []string{"ux"},
		WIP:       true,
	})
	want := []string{
		"push",
		"-o", "topic=login fix",
		"-o", "r=alice",
		"-o", "r=Release Team",
		"-o", "cc=bob@example.com",
		"-o", "hashtag=ux",
		"-o", "wip",
		"--", "origin", "HEAD:refs/for/main",
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("PushArgs() = %q, %v; want %q", got, err, want)
	}

	got, err = gitrepo.PushArgs("gerrit", "release/2.0", gitrepo.PushOptions{Ready: true})
	want = []string{"push", "-o", "ready", "--", "gerrit", "HEAD:refs/for/release/2.0"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("PushArgs(ready) = %q, %v; want %q", got, err, want)
	}
}

func TestPushArgsErrors(t *testing.T) {
	tests := []struct {
		name           string
		remote, branch string
		opts           gitrepo.PushOptions
		want           string
	}{
		{"no branch", "origin", "", gitrepo.PushOptions{}, "branch"},
		{"remote like an option", "--mirror", "main", gitrepo.PushOptions{}, "remote"},
		{"branch with a space", "origin", "my branch", gitrepo.PushOptions{}, "branch"},
		{"wip and ready", "origin", "main", gitrepo.PushOptions{WIP: true, Ready: true}, "not both"},
		{"empty reviewer", "origin", "main", gitrepo.PushOptions{Reviewers: []string{""}}, "give a value"},
		{"two-line topic", "origin", "main", gitrepo.PushOptions{Topic: "a\nb"}, "one line"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := gitrepo.PushArgs(tt.remote, tt.branch, tt.opts); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("PushArgs() error = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestChangeRefAndBranch(t *testing.T) {
	for _, tt := range []struct {
		change, ps int
		ref        string
	}{
		{12345, 3, "refs/changes/45/12345/3"},
		{7, 1, "refs/changes/07/7/1"},
		{100, 12, "refs/changes/00/100/12"},
	} {
		if got := gitrepo.ChangeRef(tt.change, tt.ps); got != tt.ref {
			t.Errorf("ChangeRef(%d, %d) = %q, want %q", tt.change, tt.ps, got, tt.ref)
		}
	}
	if got := gitrepo.ChangeBranch(12345, 3); got != "change/12345/3" {
		t.Errorf("ChangeBranch() = %q", got)
	}
}

func TestCheckoutArgs(t *testing.T) {
	base := gitrepo.Checkout{Remote: "origin", Change: 12, PatchSet: 3, Revision: "abc", Target: "main"}
	fetchAndCreate := func(create string) [][]string {
		return [][]string{
			{"fetch", "--", "origin", "refs/changes/12/12/3", "refs/heads/main"},
			{"switch", create, "change/12/3", "FETCH_HEAD"},
			{"config", "branch.change/12/3.remote", "origin"},
			{"config", "branch.change/12/3.merge", "refs/heads/main"},
		}
	}
	tests := []struct {
		name  string
		tip   string
		force bool
		want  [][]string
		err   string
	}{
		{name: "new branch", want: fetchAndCreate("--create")},
		{name: "branch at the patch set", tip: "abc", want: [][]string{{"switch", "--", "change/12/3"}}},
		{name: "branch moved", tip: "def", err: "gerrit checkout 12 --patch-set 3 --force"},
		{name: "branch moved, forced", tip: "def", force: true, want: fetchAndCreate("--force-create")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := base
			c.Tip, c.Force = tt.tip, tt.force
			got, err := gitrepo.CheckoutArgs(c)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("CheckoutArgs() error = %v, want it to mention %q", err, tt.err)
				}
				return
			}
			if err != nil || !slices.EqualFunc(got, tt.want, slices.Equal) {
				t.Fatalf("CheckoutArgs() = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
	bad := base
	bad.Remote = "-x"
	if _, err := gitrepo.CheckoutArgs(bad); err == nil {
		t.Fatal("CheckoutArgs(remote -x) error = nil, want an error")
	}
	bad = base
	bad.Target = "-x"
	if _, err := gitrepo.CheckoutArgs(bad); err == nil {
		t.Fatal("CheckoutArgs(target -x) error = nil, want an error")
	}
}
