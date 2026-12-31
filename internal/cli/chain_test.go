package cli_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gitrepo"
)

var dependencyArgs = []string{"query", "--format=JSON", "--current-patch-set", "--dependencies", "--"}

// mergeableArgs looks for the open changes on project's main branch that merge.
func mergeableArgs(project string) []string {
	return []string{"query", "--format=JSON", "--", "project:" + project, "branch:main", "status:open", "is:mergeable"}
}

// submittableArgs looks for the open changes that can be submitted on project's main branch.
func submittableArgs(project string) []string {
	return []string{"query", "--format=JSON", "--", "project:" + project, "branch:main", "status:open", "is:submittable"}
}

// Change 10's Change-Id in the recorded chain fixtures: 10 is built on 9, and 9 on an old
// patch set of 8. 11 is built on 9 beside 10, 12 on 11, and 13 on an old patch set of 10.
const changeID10 = "Ic000010000000000000000000000000000000000"

func chainEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.fake.Reply(fixture(t, "chain_top.json"), append(slices.Clone(dependencyArgs), "change:10")...)
	e.fake.Reply(fixture(t, "chain_open.json"),
		append(slices.Clone(dependencyArgs), "project:tools/cli", "branch:main", "status:open")...)
	e.fake.Reply(fixture(t, "chain_submittable.json"), submittableArgs("tools/cli")...)
	// The Docker Gerrit doesn't index whether changes merge, so this says it can't tell.
	e.fake.Reply(fixture(t, "chain_mergeable.json"), mergeableArgs("tools/cli")...)
	return e
}

// ownerArgs looks for the changes of the recorded chain that owner owns.
func ownerArgs(owner string) []string {
	return []string{"query", "--format=JSON", "--", "(", "change:13 OR change:10 OR change:12 OR change:11 OR change:9 OR change:8", ")", "owner:" + owner}
}

// chainLines are the lines of the recorded chain_open.json for the changes numbers.
func chainLines(t *testing.T, numbers ...int) string {
	t.Helper()
	var b strings.Builder
	for line := range strings.Lines(fixture(t, "chain_open.json")) {
		for _, n := range numbers {
			if strings.Contains(line, fmt.Sprintf(`,"number":%d,"subject":`, n)) {
				b.WriteString(line)
			}
		}
	}
	return b.String()
}

func TestChangeChainOwner(t *testing.T) {
	e := chainEnv(t)
	// The seed makes every change as admin, so these are picked from the recorded ones: alice
	// owns 11 and 12, the branch beside 10.
	e.fake.Reply(chainLines(t, 11, 12), ownerArgs("alice")...)
	res := e.mustRun(t, "", "change", "chain", "10", "--owner", "alice", "--host", "review.example.com")
	const dates = "Created: 2025-12-05 02:00 · Updated: 2025-12-05 02:00"
	want := "● 10  Print the usage\n│ (Active) Administrator\n│ " + dates + "\n│\n" +
		"│ ○ 12  Document the exit codes\n│ │ (Active) Administrator\n│ │ " + dates + "\n│ │\n" +
		"│ ○ 11  Add a --verbose flag\n│ │ (Active) Administrator\n│ │ Topic: verbose · " + dates + "\n" +
		"├─╯\n○ 9  Validate the flags\n"
	if !strings.HasPrefix(res.stdout, want) {
		t.Errorf("chain --owner alice = %q, want it to start %q, without 13", res.stdout, want)
	}

	e.color = true
	res = e.mustRun(t, "", "change", "chain", "10", "--owner", "alice", "--host", "review.example.com")
	for _, want := range []string{
		"● 10  \x1b[1;90mPrint the usage\x1b[0m\n", // the change asked for, someone else's
		"○ 9  \x1b[90mValidate the flags\x1b[0m\n",
		"│ ○ 11  Add a --verbose flag\n",
	} {
		if !strings.Contains(res.stdout, want) {
			t.Errorf("chain --owner alice in colour = %q, want %q", res.stdout, want)
		}
	}

	res = e.mustRun(t, "", "change", "chain", "10", "--owner", "alice", "--json", "--host", "review.example.com")
	var report struct {
		Chain []struct {
			Number       int
			Owner        struct{ Username string }
			OwnedByOwner *bool
		}
	}
	if err := json.Unmarshal([]byte(res.stdout), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Chain) != 5 {
		t.Errorf("chain --json has %d changes, want 5, without 13", len(report.Chain))
	}
	for _, l := range report.Chain {
		if l.OwnedByOwner == nil || *l.OwnedByOwner != (l.Number == 11 || l.Number == 12) || l.Owner.Username != "admin" {
			t.Errorf("change %d in --json: ownedByOwner %v, owner %q", l.Number, l.OwnedByOwner, l.Owner.Username)
		}
	}

	e.fake.Fail(errors.New("down"), ownerArgs("bob")...)
	if res := e.run(t, "change", "chain", "10", "--owner", "bob", "--host", "review.example.com"); res.err == nil {
		t.Error("chain --owner with the query failing: error = nil")
	}
}

func TestChangeChainMergeConflictREST(t *testing.T) {
	// With an HTTP access token, each open change in the chain is asked about over REST.
	e := chainEnv(t)
	withToken(t)
	for _, n := range []int{8, 9, 10, 11, 12, 13} {
		e.fake.ReplyREST(fmt.Sprintf(`{"mergeable":%t}`, n != 11), fmt.Sprintf("changes/%d/revisions/current/mergeable", n))
	}
	res := e.mustRun(t, "", "change", "chain", "10", "--host", "review.example.com")
	if want := "│ ○ 11  Add a --verbose flag\n│ │ (Merge Conflict) Administrator\n"; !strings.Contains(res.stdout, want) || strings.Count(res.stdout, "Merge Conflict") != 1 {
		t.Errorf("chain = %q, want only %q", res.stdout, want)
	}
}

func TestChangeChainMergeConflict(t *testing.T) {
	e := chainEnv(t)
	// Hand-written, as the Docker Gerrit can't tell: every open change merges but 12.
	var merges strings.Builder
	for _, n := range []int{8, 9, 10, 11, 13} {
		fmt.Fprintf(&merges, `{"project":"tools/cli","branch":"main","number":%d,"status":"NEW","open":true}`+"\n", n)
	}
	e.fake.Reply(merges.String(), mergeableArgs("tools/cli")...)
	res := e.mustRun(t, "", "change", "chain", "10", "--host", "review.example.com")
	if want := "│ ○ 12  Document the exit codes\n│ │ (Merge Conflict) Administrator\n"; !strings.Contains(res.stdout, want) || strings.Count(res.stdout, "Merge Conflict") != 1 {
		t.Errorf("chain = %q, want only %q", res.stdout, want)
	}
	e.color = true
	res = e.mustRun(t, "", "change", "chain", "10", "--host", "review.example.com")
	if want := "│ ○ 12  Document the exit codes\n│ │ \x1b[97;41m Merge Conflict \x1b[0m \x1b[90mAdministrator\x1b[0m\n"; !strings.Contains(res.stdout, want) {
		t.Errorf("chain in colour = %q, want %q", res.stdout, want)
	}
	res = e.mustRun(t, "", "change", "chain", "10", "--json", "--host", "review.example.com")
	var report struct {
		Chain []struct {
			Number    int
			Mergeable *bool
			Reason    string
		}
		Rebase []int
	}
	if err := json.Unmarshal([]byte(res.stdout), &report); err != nil {
		t.Fatal(err)
	}
	for _, l := range report.Chain {
		if l.Number == 12 && (l.Mergeable == nil || *l.Mergeable || l.Reason != "conflicts with branch main") {
			t.Errorf("change 12 in --json = mergeable %v, reason %q, want false and the conflict", l.Mergeable, l.Reason)
		}
	}
	if !slices.Contains(report.Rebase, 12) {
		t.Errorf("rebase = %v, want 12 in it", report.Rebase)
	}
}

func TestChangeChain(t *testing.T) {
	e := chainEnv(t)
	// A chain that needs rebasing is still shown without an error.
	res := e.mustRun(t, "change_chain", "change", "chain", "10", "--host", "review.example.com")
	if res.stderr != "" {
		t.Fatalf("stderr = %q, want nothing", res.stderr)
	}
	e.mustRun(t, "change_chain_json", "change", "chain", "10", "--json", "--host", "review.example.com")
}

func TestChangeChainColor(t *testing.T) {
	e := chainEnv(t)
	e.color = true
	res := e.mustRun(t, "", "change", "chain", "10", "--host", "review.example.com")
	for _, want := range []string{
		"● 10  \x1b[1mPrint the usage\x1b[0m\n",                                                           // the change asked for, in bold
		"│ \x1b[97;48;5;166m Not current \x1b[0m \x1b[90mAdministrator\x1b[0m\n",                          // 9 is built on its old patch set
		"○ 8  Parse the flags \x1b[32m✓\x1b[0m\n",                                                         // approved, so submittable
		"○ 13  Colour the usage\n│ \x1b[30;102m Indirect relation \x1b[0m \x1b[90mAdministrator\x1b[0m\n", // on an old patch set of 10
		"│ \x1b[90mCreated: 2025-12-05 02:00 · Updated: 2025-12-05 02:00\x1b[0m\n",
		"│ ○ 12  Document the exit codes\n│ │ \x1b[30;103m Active \x1b[0m \x1b[90mAdministrator\x1b[0m\n", // beside 10, in a column of its own
	} {
		if !strings.Contains(res.stdout, want) {
			t.Errorf("chain in colour = %q, want it to contain %q", res.stdout, want)
		}
	}
	if res := e.mustRun(t, "", "change", "chain", "10", "--json", "--host", "review.example.com"); strings.Contains(res.stdout, "\x1b[") {
		t.Errorf("chain --json = %q, want no colour", res.stdout)
	}
}

func TestChangeChainCurrentChange(t *testing.T) {
	e := chainEnv(t)
	e.remote = "ssh://review.example.com:29418/tools/cli"
	e.git.HEAD = gitrepo.Head{Commit: "abc", ChangeID: changeID10}
	e.fake.Reply(fixture(t, "chain_top.json"), append(slices.Clone(dependencyArgs), "change:"+changeID10)...)
	res := e.run(t, "change", "chain", "--host", "review.example.com")
	if res.err != nil || !strings.Contains(res.stdout, "● 10  Print the usage\n│ (Active) Administrator\n") ||
		!strings.Contains(res.stderr, "Change 10 (HEAD's Change-Id)") {
		t.Fatalf("chain of HEAD's change: error %v, stdout %q, stderr %q", res.err, res.stdout, res.stderr)
	}
}

func TestChangeChainAlone(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(fixture(t, "change_current.json"), append(slices.Clone(dependencyArgs), "change:1")...)
	e.fake.Reply(fixture(t, "changes.json"), append(slices.Clone(dependencyArgs), "project:demo", "branch:main", "status:open")...)
	e.fake.Reply("", submittableArgs("demo")...)
	e.fake.Reply(fixture(t, "change_mergeable.json"), mergeableArgs("demo")...)
	res := e.mustRun(t, "", "change", "chain", "1", "--host", "review.example.com")
	if !strings.Contains(res.stdout, "isn't in a relation chain") {
		t.Fatalf("chain of a change on its own = %q", res.stdout)
	}
}

func TestChangeChainAbandonedParent(t *testing.T) {
	// Hand-written: 3 is built on 2, which is abandoned and has no dates.
	top := `{"project":"demo","branch":"main","number":3,"subject":"On top","status":"NEW","open":true,"createdOn":1764900000,"lastUpdated":1765000000,` +
		`"currentPatchSet":{"number":1},"dependsOn":[{"number":2,"ref":"refs/changes/02/2/1","isCurrentPatchSet":true}]}` + "\n"
	parent := `{"project":"demo","branch":"main","number":2,"subject":"Dropped","status":"ABANDONED","open":false,` +
		`"currentPatchSet":{"number":1}}` + "\n"
	e := newEnv(t)
	e.fake.Reply(top, append(slices.Clone(dependencyArgs), "change:3")...)
	e.fake.Reply(top, append(slices.Clone(dependencyArgs), "project:demo", "branch:main", "status:open")...)
	e.fake.Reply(parent, append(slices.Clone(dependencyArgs), "change:2")...)
	e.fake.Reply("", submittableArgs("demo")...)
	e.fake.Reply(fixture(t, "change_mergeable.json"), mergeableArgs("demo")...)
	res := e.mustRun(t, "", "change", "chain", "3", "--host", "review.example.com")
	if want := "● 3  On top\n│ (Active)\n│ Created: 2025-12-05 02:00 · Updated: 2025-12-06 05:46\n│\n○ 2  Dropped\n│ (Abandoned)\n│\n◆ main\n"; res.stdout != want {
		t.Fatalf("chain with an abandoned parent = %q, want %q", res.stdout, want)
	}
}

func TestChangeChainErrors(t *testing.T) {
	e := chainEnv(t)
	e.fake.Fail(errors.New("down"), append(slices.Clone(dependencyArgs), "project:tools/cli", "branch:main", "status:open")...)
	for _, args := range [][]string{{"10"}, {"10", "11"}, {"10", "--bogus"}} {
		res := e.run(t, append([]string{"change", "chain", "--host", "review.example.com"}, args...)...)
		if res.err == nil {
			t.Errorf("chain %q: error = nil", args)
		}
	}
}

func TestChangeViewParent(t *testing.T) {
	// Change 9 in the recorded chain is built on patch set 1 of 8. view shows the commit it
	// is built on; gerrit change chain shows the changes.
	var nine string
	for line := range strings.Lines(fixture(t, "chain_open.json")) {
		if strings.Contains(line, `"number":9,`) {
			nine = line
		}
	}
	var recorded struct {
		CurrentPatchSet struct{ Parents []string }
	}
	if err := json.Unmarshal([]byte(nine), &recorded); err != nil || len(recorded.CurrentPatchSet.Parents) != 1 {
		t.Fatalf("change 9 in chain_open.json: %v, parents %q", err, recorded.CurrentPatchSet.Parents)
	}
	e := newEnv(t)
	e.replyView(t, "9", nine, "")
	res := e.mustRun(t, "", "change", "view", "9", "--host", "review.example.com")
	if !strings.Contains(res.stdout, "  Parent:    "+recorded.CurrentPatchSet.Parents[0]+"\n") ||
		strings.Contains(res.stdout, "Depends on") || strings.Contains(res.stdout, "Needed by") {
		t.Errorf("change view = %q, want the parent commit and no relation chain", res.stdout)
	}
}

func TestChangeChainPick(t *testing.T) {
	e := chainEnv(t)
	e.terminal = true
	e.remote = "ssh://review.example.com:29418/tools/cli"
	e.fake.Reply(fixture(t, "chain_patch_sets.json"),
		"query", "--format=JSON", "--current-patch-set", "--patch-sets", "--", "change:8")

	// Quitting leaves the clone alone.
	e.mustRun(t, "", "change", "chain", "10", "--host", "review.example.com")
	if len(e.pages) != 1 || len(e.git.Calls()) != 0 {
		t.Fatalf("%d views and git calls %q, want one view and no git", len(e.pages), e.git.Calls())
	}
	page := e.pages[0]
	lines := strings.Split(page.Text, "\n")
	var titles []string
	for _, item := range page.Items {
		titles = append(titles, string([]rune(lines[item.Line])[item.Column:]))
	}
	want := []string{
		"13  Colour the usage", "10  Print the usage", "12  Document the exit codes",
		"11  Add a --verbose flag", "9  Validate the flags", "8  Parse the flags ✓",
	}
	if !slices.Equal(titles, want) || page.Selected != 1 || page.Action != "check out" {
		t.Fatalf("items = %q with %d selected to %q, want %q with 10 selected", titles, page.Selected, page.Action, want)
	}

	// Picking 8, which the chain is built on patch set 1 of, checks out its latest, 2.
	e.pick = 5
	e.mustRun(t, "", "change", "chain", "10", "--host", "review.example.com")
	calls := e.git.Calls()
	if len(calls) != 4 || !slices.Equal(calls[0], []string{"fetch", "--", "origin", "refs/changes/08/8/2", "refs/heads/main"}) ||
		!slices.Equal(calls[1], []string{"switch", "--create", "change/8/2", "FETCH_HEAD"}) {
		t.Fatalf("git calls = %q, want patch set 2 of 8 checked out", calls)
	}
	e.git.Branches["change/8/2"] = "moved"
	if res := e.run(t, "change", "chain", "10", "--host", "review.example.com"); res.err == nil ||
		!strings.Contains(res.err.Error(), "gerrit checkout 8 --patch-set 2 --force") {
		t.Fatalf("picking a change whose branch has moved: error = %v, want how to reset it", res.err)
	}
	e.fake.Fail(errors.New("down"), "query", "--format=JSON", "--current-patch-set", "--patch-sets", "--", "change:8")
	if res := e.run(t, "change", "chain", "10", "--host", "review.example.com"); res.err == nil {
		t.Fatal("picking a change with the server down: error = nil")
	}
}
