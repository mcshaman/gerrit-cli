package cli_test

import (
	"errors"
	"fmt"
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
		{"fetch", "--", "origin", "refs/changes/01/1/2", "refs/heads/main"},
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

// Change 1's Change-Id in the recorded fixtures.
const changeID1 = "I0000000000000000000000000000000000000005"

// onChange1 is a demo clone with HEAD at a patch set of change 1.
func onChange1(t *testing.T, commit string) *env {
	t.Helper()
	e := demoClone(t)
	e.git.HEAD = gitrepo.Head{Commit: commit, ChangeID: changeID1}
	e.fake.Reply(fixture(t, "change_patch_sets.json"), append(slices.Clone(patchSetArgs[:len(patchSetArgs)-1]), "change:"+changeID1)...)
	return e
}

func TestCheckoutCurrentChange(t *testing.T) {
	// HEAD is patch set 1; patch set 2 is the latest.
	e := onChange1(t, patchSet1)
	res := e.mustRun(t, "", "checkout", "--host", "review.example.com")
	want := []string{"fetch", "--", "origin", "refs/changes/01/1/2", "refs/heads/main"}
	if got := e.git.Calls(); len(got) != 4 || !slices.Equal(got[0], want) {
		t.Fatalf("git calls = %q, want patch set 2 fetched first", got)
	}
	if !strings.Contains(res.stderr, "Change 1 (HEAD's Change-Id)") {
		t.Fatalf("stderr = %q, want it to name the change it found", res.stderr)
	}

	// Already on the latest patch set: nothing to do.
	e = onChange1(t, patchSet2)
	res = e.mustRun(t, "", "checkout", "--host", "review.example.com")
	if res.stdout != "Already on patch set 2 of change 1, the latest.\n" || len(e.git.Calls()) != 0 {
		t.Fatalf("checkout on the latest = %q, git calls %q; want only a note", res.stdout, e.git.Calls())
	}
	// Unless another patch set is asked for.
	e.mustRun(t, "", "checkout", "-s", "1", "--host", "review.example.com")
	if len(e.git.Calls()) == 0 {
		t.Fatal("checkout -s 1 on the latest ran no git commands")
	}
}

func TestCurrentChangeErrors(t *testing.T) {
	notFound := `{"type":"stats","rowCount":0}` + "\n"
	tests := []struct {
		name   string
		remote string
		head   gitrepo.Head
		reply  string
		want   string
	}{
		{"not in a clone", "", gitrepo.Head{}, "", "run it inside a clone of a project on review.example.com"},
		{"no commit", "ssh://review.example.com:29418/demo", gitrepo.Head{}, "", "no commit to take it from"},
		{"no Change-Id", "ssh://review.example.com:29418/demo", gitrepo.Head{Commit: patchSet1}, "", "has no Change-Id line"},
		{"not uploaded", "ssh://review.example.com:29418/demo", gitrepo.Head{Commit: "abc", ChangeID: changeID1}, notFound, "upload it with `gerrit push`"},
		{
			"another project's change", "ssh://review.example.com:29418/tools/cli", gitrepo.Head{Commit: "abc", ChangeID: changeID1},
			"change_patch_sets.json", "is change 1 in project demo, not tools/cli",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.remote = tt.remote
			e.git.HEAD = tt.head
			reply := tt.reply
			if strings.HasSuffix(reply, ".json") {
				reply = fixture(t, reply)
			}
			if reply != "" {
				e.fake.Reply(reply, append(slices.Clone(patchSetArgs[:len(patchSetArgs)-1]), "change:"+changeID1)...)
			}
			res := e.run(t, "checkout", "--host", "review.example.com")
			if res.err == nil || !strings.Contains(res.err.Error(), tt.want) {
				t.Fatalf("checkout error = %v, want it to mention %q", res.err, tt.want)
			}
			if len(e.git.Calls()) != 0 {
				t.Fatalf("git calls = %q, want none", e.git.Calls())
			}
		})
	}
}

func TestCurrentChangeOnSeveralBranches(t *testing.T) {
	// The Change-Id was cherry-picked to stable: the branch this one tracks decides.
	twoBranches := `{"project":"demo","branch":"main","id":"` + changeID1 + `","number":1,"subject":"On main","status":"NEW"}` + "\n" +
		`{"project":"demo","branch":"stable","id":"` + changeID1 + `","number":7,"subject":"On stable","status":"NEW"}` + "\n"
	e := demoClone(t)
	e.git.HEAD = gitrepo.Head{Commit: "abc", ChangeID: changeID1}
	e.fake.Reply(twoBranches, append(slices.Clone(detailArgs), "change:"+changeID1)...)
	res := e.mustRun(t, "", "change", "view", "--host", "review.example.com")
	if !strings.HasPrefix(res.stdout, "1: On main") {
		t.Fatalf("change view = %q, want change 1, the one on main", res.stdout)
	}

	// Tracking neither branch, there's no telling which.
	e.git.Tracking = &gitrepo.Upstream{Remote: "origin", Branch: "release"}
	if res := e.run(t, "change", "view", "--host", "review.example.com"); res.err == nil ||
		!strings.Contains(res.err.Error(), "1 (demo, main), 7 (demo, stable)") {
		t.Fatalf("change view error = %v, want both changes listed", res.err)
	}
}

func TestOpenCurrentChange(t *testing.T) {
	e := demoClone(t)
	e.git.HEAD = gitrepo.Head{Commit: "abc", ChangeID: changeID1}
	e.fake.Reply(fixture(t, "change_current.json"), "query", "--format=JSON", "--current-patch-set", "--", "change:"+changeID1)
	e.mustRun(t, "", "open", "--host", "review.example.com")
	if want := []string{"https://review.example.com/c/demo/+/1"}; !slices.Equal(e.opened, want) {
		t.Fatalf("opened %q, want %q", e.opened, want)
	}
}

func TestPushPicksBranch(t *testing.T) {
	const (
		head   = "I1111111111111111111111111111111111111111"
		parent = "I2222222222222222222222222222222222222222"
	)
	query := []string{"query", "--format=JSON", "--", "project:demo", "(change:" + head + " OR change:" + parent + ")"}
	change := func(number int, id, branch string) string {
		return fmt.Sprintf(`{"project":"demo","branch":%q,"id":%q,"number":%d,"status":"NEW","open":true}`+"\n",
			branch, id, number)
	}
	tests := []struct {
		name    string
		host    bool   // a Gerrit server is configured
		reply   string // Gerrit's answer to the query; "" fails it
		dflt    string // origin's default branch
		branch  string // pushed to
		message string // on stderr
	}{
		{
			name: "HEAD's change", host: true, reply: change(7, head, "stable") + change(3, parent, "main"),
			branch: "stable", message: "Pushing to stable (HEAD is a patch set of change 7); pass --branch to choose another.\n",
		},
		{
			name: "the change HEAD is built on", host: true, reply: change(3, parent, "stable"), dflt: "main",
			branch: "stable", message: "Pushing to stable (HEAD is built on change 3)",
		},
		{
			name: "no change: the default branch", host: true, reply: `{"type":"stats","rowCount":0}` + "\n", dflt: "master",
			branch: "master", message: "Pushing to master (origin's default branch)",
		},
		{name: "no server to ask", dflt: "master", branch: "master", message: "(origin's default branch)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := demoClone(t)
			e.git.Tracking = nil
			e.git.HEAD = gitrepo.Head{Commit: "c3", ChangeID: head}
			e.git.Parents = []gitrepo.Head{{Commit: "c2"}, {Commit: "c1", ChangeID: parent}}
			if tt.dflt != "" {
				e.git.DefaultBranches["origin"] = tt.dflt
			}
			e.fake.Reply(tt.reply, query...)
			args := []string{"push"}
			if tt.host {
				args = append(args, "--host", "review.example.com")
			}
			res := e.mustRun(t, "", args...)
			want := []string{"push", "--", "origin", "HEAD:refs/for/" + tt.branch}
			if got := e.git.Calls(); len(got) != 1 || !slices.Equal(got[0], want) {
				t.Fatalf("git calls = %q, want %q", got, want)
			}
			if !strings.Contains(res.stderr, tt.message) {
				t.Fatalf("stderr = %q, want %q", res.stderr, tt.message)
			}
		})
	}

	// The tracked branch needs no explaining.
	e := demoClone(t)
	if res := e.mustRun(t, "", "push", "--host", "review.example.com"); res.stderr != "" {
		t.Fatalf("push to the tracked branch: stderr %q, want nothing", res.stderr)
	}

	// The same Change-Id on two branches: no guessing.
	e = demoClone(t)
	e.git.Tracking = nil
	e.git.HEAD = gitrepo.Head{Commit: "c3", ChangeID: head}
	e.git.Parents = []gitrepo.Head{{Commit: "c1", ChangeID: parent}}
	e.fake.Reply(change(7, head, "main")+change(8, head, "stable"), query...)
	if res := e.run(t, "push", "--host", "review.example.com"); res.err == nil ||
		!strings.Contains(res.err.Error(), "is on branches main, stable: pass --branch") {
		t.Fatalf("push with a Change-Id on two branches: error = %v", res.err)
	}

	// Gerrit can't be asked.
	e.fake.Fail(errors.New("connection refused"), query...)
	if res := e.run(t, "push", "--host", "review.example.com"); res.err == nil ||
		!strings.Contains(res.err.Error(), "find the branch to push to (or pass --branch)") {
		t.Fatalf("push with Gerrit down: error = %v", res.err)
	}
	if len(e.git.Calls()) != 0 {
		t.Fatalf("git calls = %q, want none", e.git.Calls())
	}
}
