package cli_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gitrepo"
)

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
	if res.err == nil {
		t.Fatal("rebase with a conflict: error = nil")
	}
	for _, step := range []string{"change 1 can't be rebased", "gerrit checkout 1\n", "git rebase @{upstream}", "gerrit push"} {
		if !strings.Contains(res.err.Error(), step) {
			t.Errorf("rebase with a conflict: error = %v, want %q in it", res.err, step)
		}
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
