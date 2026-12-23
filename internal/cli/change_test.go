package cli_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/cli"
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
	main := append([]string{"query", "--format=JSON", "--current-patch-set", "--files", "--all-reviewers", "--"}, terms...)
	submittable := append(append([]string{"query", "--format=JSON", "--", "("}, terms...), ")", "status:open", "is:submittable")
	e.fake.Reply(fixture(t, "change_list.json"), main...)
	e.fake.Reply(fixture(t, "change_list_submittable.json"), submittable...)
}

func TestChangeList(t *testing.T) {
	e := newEnv(t)
	e.replyList(t, "status:open", "limit:25")
	res := e.mustRun(t, "change_list", "change", "list", "--host", "review.example.com")
	if res.stderr != "" {
		t.Fatalf("change list stderr = %q, want nothing outside a repository", res.stderr)
	}
}

func TestChangeListColor(t *testing.T) {
	e := newEnv(t)
	e.color = true
	e.replyList(t, "status:open", "limit:25")
	res := e.mustRun(t, "", "change", "list", "--host", "review.example.com")
	for _, want := range []string{
		"  Owner:         \x1b[32mAdministrator [+2]\x1b[0m\n",
		"  Code-Review:   \x1b[32m+2\x1b[0m\n",
		"  Code-Review:   \x1b[31m-1\x1b[0m\n",
	} {
		if !strings.Contains(res.stdout, want) {
			t.Errorf("change list = %q, want it to contain %q", res.stdout, want)
		}
	}
	// JSON stays plain.
	if res := e.mustRun(t, "", "change", "list", "--host", "review.example.com", "--json"); strings.Contains(res.stdout, "\x1b[") {
		t.Errorf("change list --json = %q, want no colour", res.stdout)
	}
}

const restChangeList = "changes/?q=change:3+OR+change:2+OR+change:1&n=3&o=SUBMIT_REQUIREMENTS&o=DETAILED_LABELS&o=DETAILED_ACCOUNTS"

func TestChangeListSubmitRequirements(t *testing.T) {
	e := newEnv(t)
	withToken(t)
	e.replyList(t, "status:open", "limit:25")
	e.fake.ReplyREST(fixture(t, "rest_change_list.json"), restChangeList)
	e.mustRun(t, "change_list_submit_requirements", "change", "list", "--host", "review.example.com")

	// A failing REST request is an error, except for --json, which doesn't use it.
	e.fake.FailREST(errors.New("refused"), restChangeList)
	res := e.run(t, "change", "list", "--host", "review.example.com")
	if res.err == nil || !strings.Contains(res.err.Error(), "submit requirements: refused") || res.stdout != "" {
		t.Errorf("change list = %q, error %v; want only the REST API's error", res.stdout, res.err)
	}
	e.mustRun(t, "change_list_json", "change", "list", "--host", "review.example.com", "--json")
}

// TestChangeListLabels covers what the Docker Gerrit doesn't produce: labels of a server's
// own, requirements in every status and over several labels, and reviewers' votes. The
// replies are hand-written.
func TestChangeListLabels(t *testing.T) {
	const change = `{"project":"demo","branch":"main","number":1,"subject":"Busy","owner":{"name":"Bill"},"url":"https://review.example.com/c/demo/+/1","status":"NEW","open":true,
"allReviewers":[{"name":"Bill"},{"name":"Carol"},{"name":"Dave"}],
"currentPatchSet":{"number":1,"sizeInsertions":40,"sizeDeletions":-20,"approvals":[
{"type":"Verified","value":"1","by":{"name":"CI"}},{"type":"CI-Verified","value":"-1","by":{"name":"CI"}},{"type":"Code-Review","value":"-1","by":{"name":"Carol"}},{"type":"Code-Review","value":"1","by":{"name":"Bill"}}]}}`
	reply := strings.ReplaceAll(change, "\n", "")
	e := newEnv(t)
	e.fake.Reply(reply, "query", "--format=JSON", "--current-patch-set", "--files", "--all-reviewers", "--", "status:open", "limit:25")
	e.fake.Reply(reply, "query", "--format=JSON", "--", "(", "status:open", "limit:25", ")", "status:open", "is:submittable")
	details := "Busy\n" +
		"  Change:      1\n" +
		"  Owner:       Bill [+1]\n" +
		"  Reviewers:   Carol [-1], Dave\n" +
		"  Repo:        demo\n" +
		"  Branch:      main\n" +
		"  Size:        M (+40 -20)\n" +
		"  Status:      Ready\n"
	want := details +
		"  Code-Review: +1 -1\n" +
		"  CI-Verified: -1\n" +
		"  Verified:    +1\n"
	if res := e.mustRun(t, "", "change", "list", "--host", "review.example.com"); res.stdout != want {
		t.Errorf("change list =\n%s\nwant\n%s", res.stdout, want)
	}

	withToken(t)
	e.fake.ReplyREST(`[{"_number":1,"status":"NEW","labels":{"Code-Review":{"all":[{"value":-1},{"value":1}]},"CI-Verified":{"all":[{"value":-1}]},"QA":{"all":[{"value":1}]},"Build":{"all":[{"value":1}]},"Unvoted":{}},
"submit_requirements":[
 {"name":"Verified","status":"UNSATISFIED","submittability_expression_result":{"expression":"label:Verified=MAX"}},
 {"name":"CI-Verified","status":"UNSATISFIED","submittability_expression_result":{"expression":"label:CI-Verified=MAX AND label:QA=+1"}},
 {"name":"Code-Review","status":"SATISFIED","submittability_expression_result":{"expression":"label:Code-Review=MAX"}},
 {"name":"Hotfix","status":"OVERRIDDEN","submittability_expression_result":{"expression":"is:true"}},
 {"name":"Broken","status":"ERROR","submittability_expression_result":{"expression":"bad:"}}]}]`,
		"changes/?q=change:1&n=1&o=SUBMIT_REQUIREMENTS&o=DETAILED_LABELS&o=DETAILED_ACCOUNTS")
	want = details +
		"  Code-Review: ✓ +1 -1\n" +
		"  Broken:      ✗ (error)\n" +
		"  Build:       +1\n" +
		"  CI-Verified: ✗ CI-Verified -1 QA +1\n" +
		"  Hotfix:      ✓ (overridden)\n" +
		"  Verified:    ✗\n"
	if res := e.mustRun(t, "", "change", "list", "--host", "review.example.com"); res.stdout != want {
		t.Errorf("change list with a token =\n%s\nwant\n%s", res.stdout, want)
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
	// A blank line sets the note apart from the changes.
	if !strings.Contains(res.stderr, "project tools/cli (current repo)") || !strings.HasSuffix(res.stderr, ".\n\n") {
		t.Fatalf("change list stderr = %q, want a note about the current repo and a blank line", res.stderr)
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
	e.fake.Reply(none, "query", "--format=JSON", "--current-patch-set", "--files", "--all-reviewers", "--", "status:abandoned", "limit:25")
	e.fake.Reply(none, "query", "--format=JSON", "--", "(", "status:abandoned", "limit:25", ")", "status:open", "is:submittable")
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

const (
	restChange1    = "changes/1?o=SUBMIT_REQUIREMENTS&o=DETAILED_LABELS&o=DETAILED_ACCOUNTS"
	restMergeable1 = "changes/1/revisions/current/mergeable"
)

// withToken sets up an HTTP access token through the environment, for the REST API. Call it
// after newEnv, which clears GERRIT_* variables.
func withToken(t *testing.T) {
	t.Helper()
	t.Setenv("GERRIT_HTTP_USER", "alice")
	t.Setenv("GERRIT_HTTP_TOKEN", "t0ken")
}

func TestChangeViewSubmitRequirements(t *testing.T) {
	e := newEnv(t)
	withToken(t)
	e.replyView(t, "1", fixture(t, "change_detail.json"), "")
	e.fake.ReplyREST(fixture(t, "rest_change_1.json"), restChange1)
	e.fake.ReplyREST(fixture(t, "rest_mergeable_1.json"), restMergeable1)
	res := e.mustRun(t, "change_view_submit_requirements", "change", "view", "1", "--host", "review.example.com")
	if res.stderr != "" {
		t.Errorf("stderr = %q, want nothing", res.stderr)
	}
	// The REST API's address is the root of the change's URL.
	if want := []string{"https://review.example.com/", "alice", "t0ken"}; !slices.Equal(e.rest, want) {
		t.Errorf("REST client = %q, want %q", e.rest, want)
	}
}

// TestChangeViewSubmitRequirementStates covers what the Docker Gerrit doesn't produce:
// every requirement status, one requirement over several labels, colour, and a merge
// conflict only the REST API knows about. The reply is hand-written.
func TestChangeViewSubmitRequirementStates(t *testing.T) {
	e := newEnv(t)
	withToken(t)
	e.color = true
	e.replyView(t, "1", `{"project":"demo","branch":"main","id":"I11","number":1,"subject":"Busy","owner":{"username":"bob"},"url":"https://example.com/r/c/demo/+/1","status":"NEW","open":true}`, "")
	e.fake.ReplyREST(`{"status":"NEW","labels":{"Code-Review":{"all":[{"value":2,"name":"Alice"}]},"Verified":{"all":[{"value":-1,"name":"CI"}]},"QA":{"all":[{"value":1,"name":"Quinn"}]},"Trigger-Build":{}},
"submit_requirements":[
 {"name":"Code-Review","status":"SATISFIED","submittability_expression_result":{"expression":"label:Code-Review=MAX"}},
 {"name":"Verified","status":"UNSATISFIED","submittability_expression_result":{"expression":"label:Verified=MAX AND label:QA=+1"}},
 {"name":"Hotfix","status":"OVERRIDDEN","submittability_expression_result":{"expression":"is:true"}},
 {"name":"Broken","status":"ERROR","submittability_expression_result":{"expression":"bad:"}}]}`, restChange1)
	e.fake.ReplyREST(`{"mergeable":false}`, restMergeable1)
	res := e.mustRun(t, "", "change", "view", "1", "--host", "review.example.com")
	for _, want := range []string{
		"  Status:    \x1b[97;41m Merge Conflict \x1b[0m\n",
		"Submit Requirements:\n" +
			"  \x1b[32m✓\x1b[0m Code-Review:         \x1b[32mAlice [+2]\x1b[0m\n" +
			"  \x1b[90m✗\x1b[0m Verified:            \x1b[31mCI [Verified -1]\x1b[0m, \x1b[32mQuinn [QA +1]\x1b[0m\n" +
			"  \x1b[32m✓\x1b[0m Hotfix (overridden):\n" +
			"  \x1b[31m✗\x1b[0m Broken (error):\n",
		"Trigger Votes:\n  Trigger-Build:\n",
	} {
		if !strings.Contains(res.stdout, want) {
			t.Errorf("change view = %q, want it to contain %q", res.stdout, want)
		}
	}
	if strings.Contains(res.stdout, "Votes:\n  Code-Review") {
		t.Errorf("change view = %q, want no Votes section beside the submit requirements", res.stdout)
	}
	if want := []string{"https://example.com/r/", "alice", "t0ken"}; !slices.Equal(e.rest, want) {
		t.Errorf("REST client = %q, want %q", e.rest, want)
	}
	// --json takes the REST API's mergeability too.
	if res := e.mustRun(t, "", "change", "view", "1", "--json", "--host", "review.example.com"); !strings.Contains(res.stdout, `"mergeable": false`) {
		t.Errorf("change view --json = %q, want mergeable false", res.stdout)
	}
}

// TestChangeViewSubmitRequirementsFail: with a token set, the user wants the REST API, so
// when it fails the view fails with only the error.
func TestChangeViewSubmitRequirementsFail(t *testing.T) {
	tests := map[string]struct {
		env  map[string]string
		want string
	}{
		"request fails":  {map[string]string{"GERRIT_HTTP_USER": "alice", "GERRIT_HTTP_TOKEN": "t0ken"}, "get the submit requirements of change 1: refused"},
		"no user":        {map[string]string{"GERRIT_HTTP_TOKEN": "t0ken"}, "set http_user to the Username under Settings → HTTP Credentials"},
		"no web address": {map[string]string{"GERRIT_HTTP_USER": "alice", "GERRIT_HTTP_TOKEN": "t0ken"}, "can't tell the server's web address from \"\": set http_url"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			reply := `{"project":"demo","branch":"main","id":"I11","number":1,"subject":"Busy","owner":{"username":"bob"},"url":"https://review.example.com/c/demo/+/1","status":"NEW","open":true}`
			if name == "no web address" {
				reply = strings.Replace(reply, `"https://review.example.com/c/demo/+/1"`, `""`, 1)
			}
			e.replyView(t, "1", reply, "")
			e.fake.FailREST(errors.New("refused"), restChange1).ReplyREST(`{"mergeable":true}`, restMergeable1)
			for _, args := range [][]string{{}, {"--json"}} {
				res := e.run(t, append([]string{"change", "view", "1", "--host", "review.example.com"}, args...)...)
				if res.err == nil || !strings.Contains(res.err.Error(), tt.want) {
					t.Errorf("change view %q error = %v, want it to contain %q", args, res.err, tt.want)
				}
				if res.stdout != "" {
					t.Errorf("change view %q stdout = %q, want nothing", args, res.stdout)
				}
			}
		})
	}
}

func TestChangeViewTokenCommand(t *testing.T) {
	e := newEnv(t)
	e.writeConfig(t, "http_user: alice\nhttp_token_command: secret-tool lookup service gerrit-cli\n")
	e.tokenOut = "from-the-keyring\n"
	e.replyView(t, "1", `{"number":1,"status":"MERGED","url":"https://review.example.com/c/demo/+/1"}`, "")
	e.fake.ReplyREST(`{"status":"MERGED"}`, restChange1)
	e.mustRun(t, "", "change", "view", "1", "--host", "review.example.com")
	if want := []string{"secret-tool lookup service gerrit-cli"}; !slices.Equal(e.tokenRuns, want) {
		t.Errorf("token commands run = %q, want %q", e.tokenRuns, want)
	}
	if want := []string{"https://review.example.com/", "alice", "from-the-keyring"}; !slices.Equal(e.rest, want) {
		t.Errorf("REST client = %q, want %q (the output without its newline)", e.rest, want)
	}

	// http_token wins, and the command doesn't run.
	e.tokenRuns, e.rest = nil, nil
	t.Setenv("GERRIT_HTTP_TOKEN", "t0ken")
	e.mustRun(t, "", "change", "view", "1", "--host", "review.example.com")
	if len(e.tokenRuns) != 0 || !slices.Equal(e.rest, []string{"https://review.example.com/", "alice", "t0ken"}) {
		t.Errorf("with http_token: token commands %q, REST client %q; want t0ken and no command", e.tokenRuns, e.rest)
	}

	// Commands that don't use the REST API don't run it.
	e.tokenRuns = nil
	t.Setenv("GERRIT_HTTP_TOKEN", "")
	e.replyList(t, "status:open", "limit:25")
	e.mustRun(t, "", "change", "list", "--host", "review.example.com", "--json")
	if len(e.tokenRuns) != 0 {
		t.Errorf("change list --json ran %q, want no token command", e.tokenRuns)
	}
}

func TestChangeViewTokenCommandFails(t *testing.T) {
	tests := map[string]struct {
		out    string
		err    error
		config bool // set in the config file, not the environment
		want   []string
	}{
		"fails": {"", errors.New("exit status 1"), false, []string{
			"get the HTTP access token: http_token_command failed: exit status 1.\n",
			"  It ran: pass show gerrit-cli\n",
			"  Set in: $GERRIT_HTTP_TOKEN_COMMAND\n",
			"check that it\n  is unlocked",
			"put GERRIT_HTTP_TOKEN_COMMAND= in front of\n  the command.",
		}},
		"prints nothing": {" \n", nil, false, []string{
			"http_token_command printed nothing.\n",
			"  It ran: pass show gerrit-cli\n",
		}},
		"set in the config file": {"", errors.New("exit status 1"), true, []string{
			"  It ran: pass show gerrit-cli\n",
			"config.yaml\n",
		}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			t.Setenv("GERRIT_HTTP_USER", "alice")
			if tt.config {
				e.writeConfig(t, "http_token_command: pass show gerrit-cli\n")
				tt.want = append(tt.want, "  Set in: "+e.configPath+"\n")
			} else {
				t.Setenv("GERRIT_HTTP_TOKEN_COMMAND", "pass show gerrit-cli")
			}
			e.tokenOut, e.tokenErr = tt.out, tt.err
			e.replyView(t, "1", `{"number":1,"status":"MERGED","url":"https://review.example.com/c/demo/+/1"}`, "")
			res := e.run(t, "change", "view", "1", "--host", "review.example.com")
			if res.err == nil || res.stdout != "" {
				t.Fatalf("change view: error %v, stdout %q; want only an error", res.err, res.stdout)
			}
			for _, want := range tt.want {
				if !strings.Contains(res.err.Error(), want) {
					t.Errorf("error %q\ndoesn't contain %q", res.err, want)
				}
			}
		})
	}
}

// The way round a failing http_token_command that its error suggests: an empty
// GERRIT_HTTP_TOKEN_COMMAND turns the one in the config file off, and the command works over
// ssh alone.
func TestChangeViewEmptyTokenCommandEnv(t *testing.T) {
	e := newEnv(t)
	e.writeConfig(t, "http_user: alice\nhttp_token_command: pass show gerrit-cli\n")
	t.Setenv("GERRIT_HTTP_TOKEN_COMMAND", "")
	e.tokenErr = errors.New("exit status 1")
	e.replyView(t, "1", `{"number":1,"status":"MERGED","url":"https://review.example.com/c/demo/+/1"}`, "")
	e.mustRun(t, "", "change", "view", "1", "--host", "review.example.com")
	if len(e.tokenRuns) != 0 || len(e.rest) != 0 {
		t.Errorf("token commands run %q, REST client %q; want neither", e.tokenRuns, e.rest)
	}
}

func TestRunTokenCommand(t *testing.T) {
	run := cli.DefaultDeps().RunTokenCommand
	if out, err := run(t.Context(), "printf '%s\\n' tok | tr t T"); err != nil || out != "Tok\n" {
		t.Errorf("run(pipe) = %q, %v; want \"Tok\\n\"", out, err)
	}
	if _, err := run(t.Context(), "exit 3"); err == nil {
		t.Error("run(exit 3) error = nil")
	}
}

func TestChangeViewHTTPSettings(t *testing.T) {
	// With the user from --user, and http_url from the config file.
	e := newEnv(t)
	e.writeConfig(t, "http_url: https://web.example.com/\nhttp_token: t0ken\n")
	e.replyView(t, "1", `{"number":1,"status":"MERGED"}`, "")
	e.fake.ReplyREST(`{"status":"MERGED"}`, restChange1)
	e.mustRun(t, "", "change", "view", "1", "--host", "review.example.com", "--user", "bob")
	if want := []string{"https://web.example.com/", "bob", "t0ken"}; !slices.Equal(e.rest, want) {
		t.Errorf("REST client = %q, want %q", e.rest, want)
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
		`"currentPatchSet":{"number":4,"sizeInsertions":9,"sizeDeletions":-9,`+
		`"approvals":[{"type":"Verified","value":"-1","by":{"name":"CI Bot"}},{"type":"Code-Review","value":"2","by":{"name":"Carol Example"}},{"type":"Code-Review","value":"0","by":{"username":"dave"}},{"type":"Code-Review","value":"x","by":{"username":"eve"}}],`+
		`"files":[{"file":"a.go","type":"MODIFIED","insertions":3,"deletions":-2},{"file":"b.go","type":"DELETED","deletions":-7},{"file":"c.go","type":"RENAMED"},`+
		`{"file":"d.go","type":"COPIED"},{"file":"e.go","type":"REWRITE","insertions":2},{"file":"f.go","type":"ODD"},{"file":"/MERGE_LIST","type":"ADDED","insertions":4}]}}`,
		append(slices.Clone(detailArgs), "change:3")...)
	e.fake.Reply(`{"type":"stats","rowCount":0}`, "query", "--format=JSON", "--", "change:3", "is:mergeable")
	e.mustRun(t, "change_view_votes_and_files", "change", "view", "3", "--host", "review.example.com")
}
