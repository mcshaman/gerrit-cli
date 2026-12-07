package cli_test

import (
	"strings"
	"testing"
)

const changeList = `{"project":"tools/cli","branch":"main","id":"I0a1b2c3d4e5f60718293a4b5c6d7e8f901234567","number":101,"subject":"Add a progress bar","owner":{"name":"Alice Example","email":"alice@example.com","username":"alice"},"url":"https://review.example.com/c/tools/cli/+/101","status":"NEW","open":true,"createdOn":1764900000,"lastUpdated":1765000000}
{"project":"web/frontend","branch":"release-2","id":"I1a1b2c3d4e5f60718293a4b5c6d7e8f901234567","number":98,"subject":"Fix the login redirect","owner":{"username":"bob"},"url":"https://review.example.com/c/web/frontend/+/98","status":"NEW","open":true,"createdOn":1764800000,"lastUpdated":1764950000}
{"type":"stats","rowCount":2,"runTimeMilliseconds":4,"moreChanges":false}
`

const changeDetail = `{"project":"tools/cli","branch":"main","topic":"progress","hashtags":["ux"],"id":"I0a1b2c3d4e5f60718293a4b5c6d7e8f901234567","number":101,"subject":"Add a progress bar","owner":{"name":"Alice Example","email":"alice@example.com","username":"alice"},"url":"https://review.example.com/c/tools/cli/+/101","commitMessage":"Add a progress bar\n\nShow progress while large downloads run.\n\nChange-Id: I0a1b2c3d4e5f60718293a4b5c6d7e8f901234567\n","status":"NEW","open":true,"createdOn":1764900000,"lastUpdated":1765000000,` +
	`"comments":[` +
	`{"timestamp":1764900100,"reviewer":{"name":"Alice Example"},"message":"Uploaded patch set 1."},` +
	`{"timestamp":1764900200,"reviewer":{"name":"CI Bot"},"message":"Patch Set 1: Verified-1\n\nBuild failed."},` +
	`{"timestamp":1764900300,"reviewer":{"name":"Alice Example"},"message":"Uploaded patch set 2."},` +
	`{"timestamp":1764900400,"reviewer":{"name":"CI Bot"},"message":"Patch Set 2: Verified+1"},` +
	`{"timestamp":1764900500,"reviewer":{"username":"bob"},"message":"Patch Set 2: Code-Review+1\n\nLooks good.  \nOne nit inline."},` +
	`{"timestamp":1764900600,"reviewer":{"name":"Carol Example"},"message":"Patch Set 2: Code-Review+2"}],` +
	`"allReviewers":[{"username":"bob"},{"name":"Carol Example"},{"name":"CI Bot"}],` +
	`"currentPatchSet":{"number":2,"revision":"abc123","ref":"refs/changes/01/101/2","uploader":{"name":"Alice Example"},"author":{"name":"Alice Example"},"createdOn":1764900300,"kind":"REWORK",` +
	`"approvals":[{"type":"Verified","description":"Verified","value":"1","by":{"name":"CI Bot"}},{"type":"Code-Review","value":"2","by":{"name":"Carol Example"}},{"type":"Code-Review","value":"1","by":{"username":"bob"}},{"type":"Code-Review","value":"0","by":{"name":"Dave Example"}}],` +
	`"files":[{"file":"/COMMIT_MSG","type":"ADDED","insertions":9,"deletions":0},{"file":"internal/progress/bar.go","type":"ADDED","insertions":80,"deletions":0},{"file":"internal/cli/get.go","type":"MODIFIED","insertions":12,"deletions":3},{"file":"old/spinner.go","type":"DELETED","insertions":0,"deletions":40}],` +
	`"sizeInsertions":92,"sizeDeletions":43}}
{"type":"stats","rowCount":1,"runTimeMilliseconds":5,"moreChanges":false}
`

var detailArgs = []string{"query", "--format=JSON", "--current-patch-set", "--files", "--comments", "--all-reviewers", "--commit-message", "--"}

func TestChangeList(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(changeList, "query", "--format=JSON", "--", "status:open", "limit:25")
	res := e.mustRun(t, "change_list", "change", "list", "--host", "review.example.com")
	if res.stderr != "" {
		t.Fatalf("change list stderr = %q, want nothing outside a repository", res.stderr)
	}
}

func TestChangeListFilters(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(changeList, "query", "--format=JSON", "--", "status:merged", "owner:self", `reviewer:"Carol Example"`,
		"project:tools/cli", "branch:main", "topic:progress", "-is:wip", "limit:5")
	e.mustRun(t, "", "change", "ls", "--host", "review.example.com", "-s", "merged", "-o", "self",
		"-r", "Carol Example", "-p", "tools/cli", "-b", "main", "-t", "progress", "-n", "5", "--", "-is:wip")
}

func TestChangeListCurrentRepo(t *testing.T) {
	e := newEnv(t)
	e.remote = "ssh://alice@review.example.com:29418/tools/cli"
	e.fake.Reply(changeList, "query", "--format=JSON", "--", "status:open", "project:tools/cli", "limit:25")
	res := e.mustRun(t, "", "change", "list", "--host", "review.example.com")
	if !strings.Contains(res.stderr, "project tools/cli (current repo)") {
		t.Fatalf("change list stderr = %q, want a note about the current repo", res.stderr)
	}

	// --json keeps stderr quiet; --all-projects and --project skip the repo.
	if res := e.mustRun(t, "", "change", "list", "--host", "review.example.com", "--json"); res.stderr != "" {
		t.Fatalf("change list --json stderr = %q, want nothing", res.stderr)
	}
	e.fake.Reply(changeList, "query", "--format=JSON", "--", "status:open", "limit:25")
	e.mustRun(t, "", "change", "list", "--host", "review.example.com", "--all-projects")
	e.fake.Reply(changeList, "query", "--format=JSON", "--", "status:open", "project:web/frontend", "limit:25")
	e.mustRun(t, "", "change", "list", "--host", "review.example.com", "--project", "web/frontend")

	// A remote on another server is ignored.
	e.remote = "git@github.com:example/cli.git"
	e.mustRun(t, "", "change", "list", "--host", "review.example.com")
}

func TestChangeListJSONAndEmpty(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(changeList, "query", "--format=JSON", "--", "status:open", "limit:25")
	e.mustRun(t, "change_list_json", "change", "list", "--host", "review.example.com", "--json")

	e.fake.Reply(`{"type":"stats","rowCount":0}`, "query", "--format=JSON", "--", "status:abandoned", "limit:25")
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
	e.fake.Reply(changeDetail, append(detailArgs, "change:101")...)
	e.mustRun(t, "change_view", "change", "view", "101", "--host", "review.example.com")
	e.mustRun(t, "change_view_all_comments", "change", "view", "101", "--all-comments", "--host", "review.example.com")
	e.mustRun(t, "change_view_json", "change", "view", "101", "--json", "--host", "review.example.com")
}

func TestChangeViewMinimal(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(`{"project":"demo","branch":"main","id":"I22","number":7,"subject":"Tiny","owner":{"email":"dee@example.com"},"url":"https://review.example.com/c/demo/+/7","status":"MERGED","wip":true,"createdOn":0,"lastUpdated":0}`,
		append(detailArgs, "change:7")...)
	e.mustRun(t, "change_view_minimal", "change", "view", "7", "--host", "review.example.com")
}

func TestChangeViewNotFound(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(`{"type":"stats","rowCount":0}`, append(detailArgs, "change:999")...)
	if res := e.run(t, "change", "view", "999", "--host", "review.example.com"); res.err == nil || !strings.Contains(res.err.Error(), "not found") {
		t.Fatalf("change view 999 error = %v, want not found", res.err)
	}
}
