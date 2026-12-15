package cli_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/cli"
	"github.com/mcshaman/gerrit-cli/internal/gitrepo"
	"github.com/mcshaman/gerrit-cli/internal/golden"
)

var dependencyArgs = []string{"query", "--format=JSON", "--current-patch-set", "--dependencies", "--"}

// Change 10's Change-Id in the recorded chain fixtures: 10 is built on 9, and 9 on an old
// patch set of 8.
const changeID10 = "Ic000010000000000000000000000000000000000"

func chainEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.fake.Reply(fixture(t, "chain_top.json"), append(slices.Clone(dependencyArgs), "change:10")...)
	e.fake.Reply(fixture(t, "chain_open.json"),
		append(slices.Clone(dependencyArgs), "project:tools/cli", "branch:main", "status:open")...)
	return e
}

func TestChangeChain(t *testing.T) {
	e := chainEnv(t)
	res := e.run(t, "change", "chain", "10", "--host", "review.example.com")
	if code := cli.ExitCode(res.err); code != 1 || res.err.Error() != "exit status 1" {
		t.Fatalf("exit code = %d (error %v), want 1 and nothing more to report", code, res.err)
	}
	golden.Assert(t, "change_chain", []byte(res.stdout))
	if want := "  gerrit change rebase 9\n  gerrit change rebase 10\n"; !strings.HasSuffix(res.stderr, want) {
		t.Fatalf("stderr = %q, want the rebases of 9 then 10", res.stderr)
	}

	res = e.run(t, "change", "chain", "10", "--json", "--host", "review.example.com")
	if cli.ExitCode(res.err) != 1 || res.stderr != "" {
		t.Fatalf("chain --json: error %v, stderr %q; want exit 1 and nothing on stderr", res.err, res.stderr)
	}
	golden.Assert(t, "change_chain_json", []byte(res.stdout))
}

func TestChangeChainCurrentChange(t *testing.T) {
	e := chainEnv(t)
	e.remote = "ssh://review.example.com:29418/tools/cli"
	e.git.HEAD = gitrepo.Head{Commit: "abc", ChangeID: changeID10}
	e.fake.Reply(fixture(t, "chain_top.json"), append(slices.Clone(dependencyArgs), "change:"+changeID10)...)
	res := e.run(t, "change", "chain", "--host", "review.example.com")
	if cli.ExitCode(res.err) != 1 || !strings.Contains(res.stdout, "→  10") ||
		!strings.Contains(res.stderr, "Change 10 (HEAD's Change-Id)") {
		t.Fatalf("chain of HEAD's change: error %v, stdout %q, stderr %q", res.err, res.stdout, res.stderr)
	}
}

func TestChangeChainAlone(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(fixture(t, "change_current.json"), append(slices.Clone(dependencyArgs), "change:1")...)
	e.fake.Reply(fixture(t, "changes.json"), append(slices.Clone(dependencyArgs), "project:demo", "branch:main", "status:open")...)
	res := e.mustRun(t, "", "change", "chain", "1", "--host", "review.example.com")
	if !strings.Contains(res.stdout, "isn't in a relation chain") {
		t.Fatalf("chain of a change on its own = %q", res.stdout)
	}
}

func TestChangeChainAbandonedParent(t *testing.T) {
	// Hand-written: 3 is built on 2, which is abandoned.
	top := `{"project":"demo","branch":"main","number":3,"subject":"On top","status":"NEW","open":true,` +
		`"currentPatchSet":{"number":1},"dependsOn":[{"number":2,"ref":"refs/changes/02/2/1","isCurrentPatchSet":true}]}` + "\n"
	parent := `{"project":"demo","branch":"main","number":2,"subject":"Dropped","status":"ABANDONED","open":false,` +
		`"currentPatchSet":{"number":1}}` + "\n"
	e := newEnv(t)
	e.fake.Reply(top, append(slices.Clone(dependencyArgs), "change:3")...)
	e.fake.Reply(top, append(slices.Clone(dependencyArgs), "project:demo", "branch:main", "status:open")...)
	e.fake.Reply(parent, append(slices.Clone(dependencyArgs), "change:2")...)
	res := e.run(t, "change", "chain", "3", "--host", "review.example.com")
	if cli.ExitCode(res.err) != 1 || strings.Contains(res.stderr, "gerrit change rebase") ||
		!strings.Contains(res.stderr, "git rebase --onto @{upstream} HEAD~1") {
		t.Fatalf("chain with an abandoned parent: error %v, stderr %q; want the local steps", res.err, res.stderr)
	}
}

func TestChangeChainErrors(t *testing.T) {
	e := chainEnv(t)
	e.fake.Fail(errors.New("down"), append(slices.Clone(dependencyArgs), "project:tools/cli", "branch:main", "status:open")...)
	for _, args := range [][]string{{"10"}, {"10", "11"}, {"10", "--bogus"}} {
		res := e.run(t, append([]string{"change", "chain", "--host", "review.example.com"}, args...)...)
		if cli.ExitCode(res.err) != 2 {
			t.Errorf("chain %q: exit %d (error %v), want 2", args, cli.ExitCode(res.err), res.err)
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
