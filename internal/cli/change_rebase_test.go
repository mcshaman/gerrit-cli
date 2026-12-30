package cli_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/cli"
	"github.com/mcshaman/gerrit-cli/internal/gitrepo"
	"github.com/mcshaman/gerrit-cli/internal/gitrepo/gittest"
	"github.com/mcshaman/gerrit-cli/internal/golden"
)

// mainTip is main's latest commit, as the conflict check fetches it.
const mainTip = "1111111111111111111111111111111111111111"

// conflictEnv is a demo clone where merging change 1's current patch set into main
// conflicts in files (none: it merges cleanly).
func conflictEnv(t *testing.T, files ...string) *env {
	t.Helper()
	e := demoClone(t)
	e.fake.Reply(fixture(t, "change_current.json"), resolveArgs...)
	e.git.Revs["FETCH_HEAD"] = mainTip
	e.git.Merges[gittest.MergeKey(mainTip, patchSet2)] = append([]string{}, files...)
	// demo inherits from All-Projects, which keeps Gerrit's defaults.
	e.git.Configs["origin"] = "[access]\n\tinheritFrom = All-Projects\n"
	e.git.Configs["ssh://admin@review.example.com:29418/All-Projects"] = "[submit]\n\tmergeContent = true\n"
	return e
}

func TestChangeConflictsClean(t *testing.T) {
	e := conflictEnv(t)
	e.mustRun(t, "change_conflicts_clean", "change", "conflicts", "1", "--host", "review.example.com")
	want := [][]string{{"fetch", "--quiet", "--no-tags", "--", "origin", "refs/heads/main", "refs/changes/01/1/2"}}
	if got := e.git.Calls(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("git calls = %q, want %q", got, want)
	}
}

func TestChangeConflicts(t *testing.T) {
	e := conflictEnv(t, "README.md", "internal/cli/root.go")
	res := e.run(t, "change", "conflicts", "1", "--host", "review.example.com")
	if code := cli.ExitCode(res.err); code != 1 || res.err.Error() != "exit status 1" {
		t.Fatalf("exit code = %d (error %v), want 1 and nothing more to report", code, res.err)
	}
	golden.Assert(t, "change_conflicts", []byte(res.stdout))
	for _, step := range []string{"gerrit checkout 1\n", "git rebase @{upstream}", "gerrit push\n"} {
		if !strings.Contains(res.stderr, step) {
			t.Errorf("stderr = %q, want the step %q", res.stderr, step)
		}
	}

	// On the latest patch set already, there's nothing to check out.
	e.git.HEAD = gitrepo.Head{Commit: patchSet2, ChangeID: changeID1}
	e.fake.Reply(fixture(t, "change_current.json"), "query", "--format=JSON", "--current-patch-set", "--", "change:"+changeID1)
	res = e.run(t, "change", "conflicts", "--host", "review.example.com")
	if cli.ExitCode(res.err) != 1 || strings.Contains(res.stderr, "gerrit checkout") ||
		!strings.Contains(res.stderr, "Change 1 (HEAD's Change-Id)") {
		t.Fatalf("conflicts on the latest patch set: error %v, stderr %q; want no checkout step", res.err, res.stderr)
	}

	// JSON keeps the exit code, and nothing but JSON is printed.
	res = e.run(t, "change", "conflicts", "1", "--json", "--host", "review.example.com")
	if cli.ExitCode(res.err) != 1 || res.stderr != "" {
		t.Fatalf("conflicts --json: error %v, stderr %q; want exit 1 and no steps", res.err, res.stderr)
	}
	golden.Assert(t, "change_conflicts_json", []byte(res.stdout))
}

func TestChangeConflictsClosed(t *testing.T) {
	e := demoClone(t)
	merged := strings.Replace(fixture(t, "change_current.json"), `"open":true,"status":"NEW"`, `"open":false,"status":"MERGED"`, 1)
	e.fake.Reply(merged, resolveArgs...)
	res := e.mustRun(t, "", "change", "conflicts", "1", "--host", "review.example.com")
	if res.stdout != "Change 1 is merged; nothing to check.\n" || len(e.git.Calls()) != 0 {
		t.Fatalf("conflicts of a merged change = %q, git calls %q; want only a note", res.stdout, e.git.Calls())
	}
	res = e.mustRun(t, "", "change", "conflicts", "1", "--json", "--host", "review.example.com")
	if !strings.Contains(res.stdout, `"status": "merged"`) || !strings.Contains(res.stdout, `"mergeable": null`) {
		t.Fatalf("conflicts --json of a merged change = %s, want status merged and mergeable null", res.stdout)
	}
}

func TestChangeConflictsErrors(t *testing.T) {
	tests := []struct {
		name  string
		setup func(e *env)
		args  []string
		want  string
	}{
		{"not in a clone", func(e *env) { e.remote = "" }, []string{"1"}, "inside a clone of demo"},
		{"other project", func(e *env) { e.remote = "ssh://review.example.com:29418/tools/cli" }, []string{"1"}, "remote origin is tools/cli"},
		{
			"fetch fails",
			func(e *env) {
				e.git.Fail(errors.New("git fetch: exit status 128"),
					"fetch", "--quiet", "--no-tags", "--", "origin", "refs/heads/main", "refs/changes/01/1/2")
			},
			[]string{"1"},
			"fetch main and change 1 from origin",
		},
		{"merge fails", func(e *env) { delete(e.git.Merges, gittest.MergeKey(mainTip, patchSet2)) }, []string{"1"}, "merge change 1 into main"},
		{"too many arguments", nil, []string{"1", "2"}, "accepts at most 1 arg"},
		{"unknown flag", nil, []string{"1", "--bogus"}, "unknown flag"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := conflictEnv(t)
			if tt.setup != nil {
				tt.setup(e)
			}
			res := e.run(t, append([]string{"change", "conflicts", "--host", "review.example.com"}, tt.args...)...)
			if cli.ExitCode(res.err) != 2 || !strings.Contains(res.err.Error(), tt.want) {
				t.Fatalf("conflicts: exit %d, error %v; want exit 2 and an error mentioning %q", cli.ExitCode(res.err), res.err, tt.want)
			}
		})
	}
}

var rebaseArgs = []string{"review", "--project", "demo", "--rebase", "1,2"}

func TestChangeRebase(t *testing.T) {
	e := writeEnv(t)
	e.mustRun(t, "change_rebase_dry_run", "change", "rebase", "1", "--dry-run", "--host", "review.example.com")
	if e.wrote(rebaseArgs...) {
		t.Fatal("rebase --dry-run ran the rebase")
	}

	e.fake.Reply("", rebaseArgs...)
	res := e.mustRun(t, "", "change", "rebase", "1", "--host", "review.example.com")
	if !e.wrote(rebaseArgs...) {
		t.Fatalf("calls = %q, want the rebase", e.fake.Calls())
	}
	// The fake's change keeps patch set 2; Gerrit's would have moved on to 3.
	if want := "Rebased change 1 \"Add a progress bar\": it is now patch set 2.\n"; res.stdout != want {
		t.Fatalf("rebase = %q, want %q", res.stdout, want)
	}
}

func TestChangeRebaseRefused(t *testing.T) {
	// What Gerrit 3.14 says, recorded from the Docker Gerrit.
	upToDate := errors.New("gerrit review on review.example.com: error: fatal: Change is already up to date.\n\n" +
		"fatal: one or more reviews failed; review output above: exit status 1")
	conflict := errors.New("gerrit review on review.example.com: error: fatal: Change 1 could not be rebased due to a " +
		"conflict during merge.\n\nmerge conflict(s):\n* README.md\n\n\nfatal: one or more reviews failed; review output above: exit status 1")

	e := writeEnv(t)
	e.fake.Fail(upToDate, rebaseArgs...)
	res := e.mustRun(t, "", "change", "rebase", "1", "--host", "review.example.com")
	if res.stdout != "Change 1 \"Add a progress bar\" is already up to date; nothing to rebase.\n" {
		t.Fatalf("rebase of an up-to-date change = %q", res.stdout)
	}

	e.fake.Fail(conflict, rebaseArgs...)
	res = e.run(t, "change", "rebase", "1", "--host", "review.example.com")
	if res.err == nil || !strings.Contains(res.err.Error(), "`gerrit change conflicts 1`") {
		t.Fatalf("rebase with a conflict: error = %v, want a pointer to gerrit change conflicts", res.err)
	}

	e.fake.Fail(errors.New("gerrit review on review.example.com: error: fatal: Cannot rebase a change with an "+
		"abandoned parent: I1234"), rebaseArgs...)
	if res := e.run(t, "change", "rebase", "1", "--host", "review.example.com"); res.err == nil ||
		!strings.Contains(res.err.Error(), "`gerrit change chain 1`") {
		t.Fatalf("rebase with an abandoned parent: error = %v, want a pointer to gerrit change chain", res.err)
	}

	e.fake.Fail(errors.New("gerrit review on review.example.com: error: not permitted"), rebaseArgs...)
	if res := e.run(t, "change", "rebase", "1", "--host", "review.example.com"); res.err == nil ||
		!strings.Contains(res.err.Error(), "not permitted") {
		t.Fatalf("rebase refused: error = %v, want Gerrit's reason", res.err)
	}
}

func TestChangeRebaseOnCurrentParent(t *testing.T) {
	// What Gerrit 3.14 says about a change on its parent's latest patch set.
	e := writeEnv(t)
	e.fake.Fail(errors.New("fatal: Change is already based on the latest patch set of the dependent change"), rebaseArgs...)
	res := e.mustRun(t, "", "change", "rebase", "1", "--host", "review.example.com")
	if !strings.Contains(res.stdout, "already up to date; nothing to rebase.") {
		t.Fatalf("rebase = %q, want nothing to do", res.stdout)
	}
}

func TestChangeRebaseCurrentChange(t *testing.T) {
	e := demoClone(t)
	e.git.HEAD = gitrepo.Head{Commit: patchSet2, ChangeID: changeID1}
	e.fake.Reply(fixture(t, "change_current.json"), "query", "--format=JSON", "--current-patch-set", "--", "change:"+changeID1)
	res := e.mustRun(t, "", "change", "rebase", "--dry-run", "--host", "review.example.com")
	if !strings.Contains(res.stdout, "gerrit review --project demo --rebase 1,2") {
		t.Fatalf("rebase --dry-run without a change = %q, want HEAD's change rebased", res.stdout)
	}
}

func TestChangeConflictsFastForwardOnly(t *testing.T) {
	// main only takes fast-forwards and has moved past the change's base; the files don't
	// overlap, so a rebase on the server will do.
	e := conflictEnv(t)
	e.git.Configs["origin"] = "[submit]\n\taction = fast forward only\n"
	res := e.run(t, "change", "conflicts", "1", "--host", "review.example.com")
	if cli.ExitCode(res.err) != 1 {
		t.Fatalf("exit code = %d (error %v), want 1", cli.ExitCode(res.err), res.err)
	}
	golden.Assert(t, "change_conflicts_fast_forward", []byte(res.stdout))
	if !strings.HasSuffix(res.stderr, "  gerrit change rebase 1\n") || strings.Contains(res.stderr, "git rebase") {
		t.Fatalf("stderr = %q, want the server rebase only", res.stderr)
	}

	// On top of main already: fine.
	e.git.Ancestors[gittest.MergeKey(mainTip, patchSet2)] = true
	if res := e.mustRun(t, "", "change", "conflicts", "1", "--host", "review.example.com"); !strings.Contains(res.stdout, "merges cleanly") {
		t.Fatalf("conflicts on top of main = %q, want it clean", res.stdout)
	}
}

func TestChangeConflictsWithoutContentMerge(t *testing.T) {
	const base = "2222222222222222222222222222222222222222"
	e := conflictEnv(t)
	e.git.Configs["origin"] = "[submit]\n\tmergeContent = false\n"
	e.git.MergeBases[gittest.MergeKey(mainTip, patchSet2)] = base
	e.git.Diffs[gittest.MergeKey(base, mainTip)] = []string{"README.md", "go.mod"}
	e.git.Diffs[gittest.MergeKey(base, patchSet2)] = []string{"README.md", "main.go"}
	e.git.Diffs[gittest.MergeKey(mainTip, patchSet2)] = []string{"README.md", "go.mod", "main.go"}
	res := e.run(t, "change", "conflicts", "1", "--host", "review.example.com")
	if cli.ExitCode(res.err) != 1 || !strings.Contains(res.stdout, "in 1 file:\n  README.md\n") ||
		!strings.Contains(res.stdout, "doesn't allow content merges") {
		t.Fatalf("conflicts without content merges: exit %d, %q; want README.md", cli.ExitCode(res.err), res.stdout)
	}
}

func TestChangeConflictsAssumedRules(t *testing.T) {
	// All-Projects is for administrators only.
	e := conflictEnv(t)
	delete(e.git.Configs, "ssh://admin@review.example.com:29418/All-Projects")
	res := e.mustRun(t, "", "change", "conflicts", "1", "--host", "review.example.com")
	if !strings.Contains(res.stderr, "Assuming Gerrit's default submit action (merge if necessary) and content merges (allowed): "+
		"read the submit settings of All-Projects") {
		t.Fatalf("stderr = %q, want a note on the assumed settings", res.stderr)
	}
}
