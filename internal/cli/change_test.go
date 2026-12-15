package cli_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

var detailArgs = []string{"query", "--format=JSON", "--current-patch-set", "--files", "--comments", "--all-reviewers", "--commit-message", "--dependencies", "--"}

// replyView scripts the queries change view runs for id: the change's details with reply,
// and the is:mergeable search with mergeable, or when that's empty with the recorded reply
// of a server that doesn't support the operator.
func (e *env) replyView(t *testing.T, id, reply, mergeable string) {
	t.Helper()
	if mergeable == "" {
		mergeable = fixture(t, "change_mergeable.json")
	}
	e.fake.Reply(reply, append(slices.Clone(detailArgs), "change:"+id)...)
	e.fake.Reply(mergeable, "query", "--format=JSON", "--", "change:"+id, "is:mergeable")
}

// replyList scripts the queries change list runs for terms with the recorded replies: the
// changes with their current patch sets, and those that are submittable.
func (e *env) replyList(t *testing.T, terms ...string) {
	t.Helper()
	main := append([]string{"query", "--format=JSON", "--current-patch-set", "--"}, terms...)
	and := func(operator string) []string {
		return append(append(append([]string{"query", "--format=JSON", "--", "("}, terms...), ")"), operator)
	}
	e.fake.Reply(fixture(t, "change_list.json"), main...)
	e.fake.Reply(fixture(t, "change_list_submittable.json"), and("is:submittable")...)
}

func TestChangeList(t *testing.T) {
	e := newEnv(t)
	e.replyList(t, "status:open", "limit:25")
	res := e.mustRun(t, "change_list", "change", "list", "--host", "review.example.com")
	if res.stderr != "" {
		t.Fatalf("change list stderr = %q, want nothing outside a repository", res.stderr)
	}
}

func TestChangeListTable(t *testing.T) {
	e := newEnv(t)
	e.replyList(t, "status:open", "limit:25")
	e.mustRun(t, "change_list_table", "change", "list", "--host", "review.example.com", "--table")

	if res := e.run(t, "change", "list", "--host", "review.example.com", "--table", "--json"); res.err == nil {
		t.Fatal("change list --table --json error = nil, want an error")
	}
}

func TestChangeListColor(t *testing.T) {
	e := newEnv(t)
	e.color = true
	e.replyList(t, "status:open", "limit:25")
	res := e.mustRun(t, "", "change", "list", "--host", "review.example.com")
	for _, want := range []string{"Code-Review  \x1b[32m+2\x1b[0m", "Code-Review  \x1b[31m-1\x1b[0m"} {
		if !strings.Contains(res.stdout, want) {
			t.Errorf("change list = %q, want it to contain %q", res.stdout, want)
		}
	}
	// Tables and JSON stay plain.
	for _, flag := range []string{"--table", "--json"} {
		if res := e.mustRun(t, "", "change", "list", "--host", "review.example.com", flag); strings.Contains(res.stdout, "\x1b[") {
			t.Errorf("change list %s = %q, want no colour", flag, res.stdout)
		}
	}
}

func TestChangeListFilters(t *testing.T) {
	e := newEnv(t)
	e.replyList(t, "status:merged", "owner:self", `reviewer:"Carol Example"`,
		"project:tools/cli", "branch:main", "topic:progress", "-is:wip", "limit:5")
	e.mustRun(t, "", "change", "ls", "--host", "review.example.com", "-s", "merged", "-o", "self",
		"-r", "Carol Example", "-p", "tools/cli", "-b", "main", "-t", "progress", "-n", "5", "--", "-is:wip")
}

func TestChangeListCurrentRepo(t *testing.T) {
	e := newEnv(t)
	e.remote = "ssh://alice@review.example.com:29418/tools/cli"
	e.replyList(t, "status:open", "project:tools/cli", "limit:25")
	res := e.mustRun(t, "", "change", "list", "--host", "review.example.com")
	if !strings.Contains(res.stderr, "project tools/cli (current repo)") {
		t.Fatalf("change list stderr = %q, want a note about the current repo", res.stderr)
	}

	// --json keeps stderr quiet; --all-projects and --project skip the repo.
	if res := e.mustRun(t, "", "change", "list", "--host", "review.example.com", "--json"); res.stderr != "" {
		t.Fatalf("change list --json stderr = %q, want nothing", res.stderr)
	}
	e.replyList(t, "status:open", "limit:25")
	e.mustRun(t, "", "change", "list", "--host", "review.example.com", "--all-projects")
	e.replyList(t, "status:open", "project:web/frontend", "limit:25")
	e.mustRun(t, "", "change", "list", "--host", "review.example.com", "--project", "web/frontend")

	// A remote on another server is ignored.
	e.remote = "git@github.com:example/cli.git"
	e.mustRun(t, "", "change", "list", "--host", "review.example.com")
}

func TestChangeListJSONAndEmpty(t *testing.T) {
	e := newEnv(t)
	e.replyList(t, "status:open", "limit:25")
	e.mustRun(t, "change_list_json", "change", "list", "--host", "review.example.com", "--json")

	none := `{"type":"stats","rowCount":0}`
	e.fake.Reply(none, "query", "--format=JSON", "--current-patch-set", "--", "status:abandoned", "limit:25")
	e.fake.Reply(none, "query", "--format=JSON", "--", "(", "status:abandoned", "limit:25", ")", "is:submittable")
	res := e.mustRun(t, "", "change", "list", "--host", "review.example.com", "--status", "abandoned")
	if res.stdout != "" || !strings.Contains(res.stderr, "No matching changes") {
		t.Fatalf("change list = %q, stderr %q; want only a note on stderr", res.stdout, res.stderr)
	}
	res = e.mustRun(t, "", "change", "list", "--host", "review.example.com", "--status", "abandoned", "--json")
	if res.stdout != "[]\n" {
		t.Fatalf("change list --json = %q, want an empty array", res.stdout)
	}
}

func TestChangeListBadStatus(t *testing.T) {
	e := newEnv(t)
	if res := e.run(t, "change", "list", "--host", "review.example.com", "--status", "pending"); res.err == nil {
		t.Fatal("change list --status pending error = nil, want an error")
	}
	if len(e.fake.Calls()) != 0 {
		t.Fatalf("calls = %q, want none", e.fake.Calls())
	}
}

func TestChangeView(t *testing.T) {
	e := newEnv(t)
	e.replyView(t, "1", fixture(t, "change_detail.json"), "")
	e.mustRun(t, "change_view", "change", "view", "1", "--host", "review.example.com")
	e.mustRun(t, "change_view_all_comments", "change", "view", "1", "--all-comments", "--host", "review.example.com")
	e.mustRun(t, "change_view_json", "change", "view", "1", "--json", "--host", "review.example.com")
}

func TestChangeViewMinimal(t *testing.T) {
	e := newEnv(t)
	e.replyView(t, "7", `{"project":"demo","branch":"main","id":"I22","number":7,"subject":"Tiny","owner":{"email":"dee@example.com"},"url":"https://review.example.com/c/demo/+/7","status":"MERGED","wip":true,"createdOn":0,"lastUpdated":0}`, "")
	e.mustRun(t, "change_view_minimal", "change", "view", "7", "--host", "review.example.com")
}

// TestChangeViewStatuses covers the statuses of open changes on a server that computes
// mergeability, which the Docker Gerrit doesn't, so the replies are hand-written.
func TestChangeViewStatuses(t *testing.T) {
	const (
		change    = `{"project":"demo","branch":"main","id":"I44","number":4,"subject":"Busy","owner":{"username":"bob"},"url":"https://review.example.com/c/demo/+/4","status":"NEW","open":true%s}`
		mergeable = `{"project":"demo","branch":"main","id":"I44","number":4,"subject":"Busy","status":"NEW","open":true}` + "\n" + `{"type":"stats","rowCount":1}`
		conflicts = `{"type":"stats","rowCount":0}`
	)
	tests := []struct {
		name, extra, mergeable string
		color                  bool
		want                   string
	}{
		{"active", "", mergeable, false, "Status:    Active\n"},
		{"active unknown", "", "", false, "Status:    Active\n"},
		{"wip", `,"wip":true`, mergeable, false, "Status:    Work in Progress\n"},
		{"conflict", "", conflicts, false, "Status:    Merge Conflict\n"},
		{"conflict and wip", `,"wip":true`, conflicts, false, "Status:    Merge Conflict, Work in Progress\n"},
		{"color", `,"wip":true`, conflicts, true, "Status:    \x1b[97;41m Merge Conflict \x1b[0m \x1b[97;43m Work in Progress \x1b[0m\n"},
		{"color active", "", mergeable, true, "Status:    \x1b[30;103m Active \x1b[0m\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.color = tt.color
			e.replyView(t, "4", fmt.Sprintf(change, tt.extra), tt.mergeable)
			res := e.mustRun(t, "", "change", "view", "4", "--host", "review.example.com")
			if !strings.Contains(res.stdout, tt.want) {
				t.Errorf("change view = %q, want it to contain %q", res.stdout, tt.want)
			}
		})
	}
}

func TestChangeViewClosedColor(t *testing.T) {
	for status, want := range map[string]string{
		"MERGED":    "Status:    \x1b[97;100m Merged \x1b[0m\n",
		"ABANDONED": "Status:    \x1b[9;30;47m Abandoned \x1b[0m\n",
	} {
		e := newEnv(t)
		e.color = true
		e.replyView(t, "5", `{"project":"demo","branch":"main","id":"I55","number":5,"subject":"Done","owner":{"username":"bob"},"status":"`+status+`","wip":true}`, "")
		res := e.mustRun(t, "", "change", "view", "5", "--host", "review.example.com")
		if !strings.Contains(res.stdout, want) {
			t.Errorf("change view of a %s change = %q, want it to contain %q", status, res.stdout, want)
		}
		// JSON stays plain.
		if res := e.mustRun(t, "", "change", "view", "5", "--json", "--host", "review.example.com"); strings.Contains(res.stdout, "\x1b[") {
			t.Errorf("change view --json = %q, want no colour", res.stdout)
		}
	}
}

func TestChangeViewMergeableError(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(`{"project":"demo","branch":"main","id":"I44","number":4,"subject":"Busy","status":"NEW","open":true}`, append(slices.Clone(detailArgs), "change:4")...)
	e.fake.Reply(`{"type":"error","message":"too busy"}`, "query", "--format=JSON", "--", "change:4", "is:mergeable")
	if res := e.run(t, "change", "view", "4", "--host", "review.example.com"); res.err == nil ||
		!strings.Contains(res.err.Error(), "check whether change 4 merges: query changes: too busy") {
		t.Fatalf("change view error = %v, want the mergeability check's error", res.err)
	}
}

// TestChangeViewVoteChips covers votes next to the owner and reviewers, in colour, and a
// merge commit's parents. The reply is hand-written.
func TestChangeViewVoteChips(t *testing.T) {
	e := newEnv(t)
	e.color = true
	e.replyView(t, "6", `{"project":"demo","branch":"main","id":"I66","number":6,"subject":"Merge stable","owner":{"name":"Bill Smith","username":"bill"},"status":"NEW","open":true,`+
		`"allReviewers":[{"name":"Bill Smith","username":"bill"},{"name":"Carol Example","username":"carol"},{"name":"Dave Example","username":"dave"},{"name":"Erin Example","username":"erin"}],`+
		`"currentPatchSet":{"number":1,"parents":["aaa","bbb"],"approvals":[{"type":"Code-Review","value":"1","by":{"name":"Bill Smith","username":"bill"}},`+
		`{"type":"Code-Review","value":"-1","by":{"name":"Carol Example","username":"carol"}},{"type":"Verified","value":"1","by":{"name":"Dave Example","username":"dave"}}]}}`,
		`{"type":"stats","rowCount":1}`)
	res := e.mustRun(t, "", "change", "view", "6", "--host", "review.example.com")
	for _, want := range []string{
		"  Parents:   aaa, bbb\n",
		"  Owner:     \x1b[32mBill Smith [+1]\x1b[0m\n",
		// The owner isn't listed again; only Code-Review votes show next to names.
		"  Reviewers: \x1b[31mCarol Example [-1]\x1b[0m, Dave Example, Erin Example\n",
		"Votes:\n  Code-Review: \x1b[32mBill Smith [+1]\x1b[0m, \x1b[31mCarol Example [-1]\x1b[0m\n  Verified:    \x1b[32mDave Example [+1]\x1b[0m\n",
	} {
		if !strings.Contains(res.stdout, want) {
			t.Errorf("change view = %q, want it to contain %q", res.stdout, want)
		}
	}
}

func TestChangeViewNotFound(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(`{"type":"stats","rowCount":0}`, append(detailArgs, "change:999")...)
	if res := e.run(t, "change", "view", "999", "--host", "review.example.com"); res.err == nil || !strings.Contains(res.err.Error(), "not found") {
		t.Fatalf("change view 999 error = %v, want not found", res.err)
	}
}

// TestChangeViewVotesAndFileTypes covers what the recorded fixtures can't easily show:
// votes from several people, negative and zero votes, every kind of file change, and a
// patch set size left out of the merge list that Gerrit's own total counts.
// The reply is hand-written.
func TestChangeViewVotesAndFileTypes(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(`{"project":"demo","branch":"main","id":"I33","number":3,"subject":"Rework the bar","owner":{"username":"bob"},"url":"https://review.example.com/c/demo/+/3","status":"NEW","createdOn":0,"lastUpdated":0,`+
		`"currentPatchSet":{"number":4,"sizeInsertions":9,"sizeDeletions":9,`+
		`"approvals":[{"type":"Verified","value":"-1","by":{"name":"CI Bot"}},{"type":"Code-Review","value":"2","by":{"name":"Carol Example"}},{"type":"Code-Review","value":"0","by":{"username":"dave"}},{"type":"Code-Review","value":"x","by":{"username":"eve"}}],`+
		`"files":[{"file":"a.go","type":"MODIFIED","insertions":3,"deletions":2},{"file":"b.go","type":"DELETED","deletions":7},{"file":"c.go","type":"RENAMED"},`+
		`{"file":"d.go","type":"COPIED"},{"file":"e.go","type":"REWRITE","insertions":2},{"file":"f.go","type":"ODD"},{"file":"/MERGE_LIST","type":"ADDED","insertions":4}]}}`,
		append(slices.Clone(detailArgs), "change:3")...)
	e.fake.Reply(`{"type":"stats","rowCount":0}`, "query", "--format=JSON", "--", "change:3", "is:mergeable")
	e.mustRun(t, "change_view_votes_and_files", "change", "view", "3", "--host", "review.example.com")
}
