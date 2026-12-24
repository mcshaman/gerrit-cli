package cli_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const rebaseChain10 = "changes/10/rebase:chain"

// rebaseLineArgs rebases one of the changes in the recorded chain, at its patch set.
func rebaseLineArgs(patchSet string) []string {
	return []string{"review", "--project", "tools/cli", "--rebase", patchSet}
}

// rebaseChainEnv is the recorded chain: 10 (at patch set 2) on 9 (at 1) on 8 (at 2). The
// lookups after a rebase find the patch sets it was at, as the fake rebases nothing.
func rebaseChainEnv(t *testing.T) *env {
	t.Helper()
	e := chainEnv(t)
	for _, n := range []int{8, 9, 10} {
		e.fake.Reply(chainLines(t, n), "query", "--format=JSON", "--current-patch-set", "--", fmt.Sprintf("change:%d", n))
	}
	return e
}

// writes are the write commands and requests that ran, in order.
func (e *env) writes() []string {
	var out []string
	for _, call := range e.fake.Calls() {
		if call[0] == "review" || call[0] == "POST" {
			out = append(out, call[len(call)-1])
		}
	}
	return out
}

func TestChangeRebaseChain(t *testing.T) {
	e := rebaseChainEnv(t)
	e.mustRun(t, "change_rebase_chain_dry_run", "change", "rebase", "10", "--chain", "--dry-run", "--host", "review.example.com")
	if got := e.writes(); len(got) != 0 {
		t.Fatalf("rebase --chain --dry-run ran %q", got)
	}

	// What Gerrit 3.14 says about a change at the bottom, recorded from the Docker Gerrit.
	e.fake.Fail(errors.New("fatal: Change is already up to date"), rebaseLineArgs("8,2")...)
	e.fake.Reply("", rebaseLineArgs("9,1")...)
	e.fake.Reply("", rebaseLineArgs("10,2")...)
	e.mustRun(t, "change_rebase_chain", "change", "rebase", "10", "--chain", "--host", "review.example.com")
	if got, want := e.writes(), []string{"8,2", "9,1", "10,2"}; !slices.Equal(got, want) {
		t.Fatalf("rebased %q, want %q: the chain bottom up, without the side branches", got, want)
	}
}

func TestChangeRebaseChainREST(t *testing.T) {
	e := rebaseChainEnv(t)
	withToken(t)
	e.mustRun(t, "change_rebase_chain_rest_dry_run", "change", "rebase", "10", "--chain", "--dry-run", "--host", "review.example.com")
	if got := e.writes(); len(got) != 0 {
		t.Fatalf("rebase --chain --dry-run ran %q", got)
	}

	e.fake.ReplyPost(fixture(t, "rest_rebase_chain_10.json"), rebaseChain10)
	e.mustRun(t, "change_rebase_chain_rest", "change", "rebase", "10", "--chain", "--host", "review.example.com")
	if got, want := e.writes(), []string{rebaseChain10}; !slices.Equal(got, want) {
		t.Fatalf("writes = %q, want only %q", got, want)
	}

	e.fake.FailPost(errors.New("409 Conflict: The whole chain is already up to date"), rebaseChain10)
	res := e.mustRun(t, "", "change", "rebase", "10", "--chain", "--host", "review.example.com")
	if strings.Count(res.stdout, "already up to date; nothing to rebase.\n") != 3 {
		t.Fatalf("rebase of an up-to-date chain = %q, want all 3 changes up to date", res.stdout)
	}
}

func TestChangeRebaseChainRefused(t *testing.T) {
	// What Gerrit 3.14 says over SSH and REST, recorded from the Docker Gerrit.
	conflict := errors.New("Change 9 could not be rebased due to a conflict during merge.\n\nmerge conflict(s):\n* README.md")
	tests := []struct {
		name  string
		token bool
		setup func(e *env)
		want  []string
	}{
		{"conflict above a rebased change", false, func(e *env) {
			e.fake.Reply("", rebaseLineArgs("8,2")...).Fail(conflict, rebaseLineArgs("9,1")...)
		}, []string{"change 9 can't be rebased", "1 change below it stayed rebased", "  gerrit checkout 10\n"}},
		{"conflict at the bottom", false, func(e *env) {
			e.fake.Fail(conflict, rebaseLineArgs("8,2")...)
		}, []string{"change 8 can't be rebased", "nothing was rebased"}},
		{"not permitted above a rebased change", false, func(e *env) {
			e.fake.Reply("", rebaseLineArgs("8,2")...).Fail(errors.New("not permitted"), rebaseLineArgs("9,1")...)
		}, []string{"rebase change 9: not permitted", "1 change below it stayed rebased"}},
		{"conflict over REST", true, func(e *env) {
			e.fake.FailPost(conflict, rebaseChain10)
		}, []string{"change 9 can't be rebased", "nothing was rebased", "  gerrit checkout 10\n"}},
		{"unnamed conflict over REST", true, func(e *env) {
			e.fake.FailPost(errors.New("conflict during merge"), rebaseChain10)
		}, []string{"a change in the chain can't be rebased"}},
		{"REST failing", true, func(e *env) {
			e.fake.FailPost(errors.New("down"), rebaseChain10)
		}, []string{"rebase the chain of change 10: down"}},
		{"finding the chain fails", false, func(e *env) {
			e.fake.Fail(errors.New("down"), append(slices.Clone(dependencyArgs), "project:tools/cli", "branch:main", "status:open")...)
		}, []string{"find the changes change 10 is built on"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := rebaseChainEnv(t)
			if tt.token {
				withToken(t)
			}
			tt.setup(e)
			res := e.run(t, "change", "rebase", "10", "--chain", "--host", "review.example.com")
			if res.err == nil {
				t.Fatalf("rebase --chain = %q, want an error", res.stdout)
			}
			for _, want := range tt.want {
				if !strings.Contains(res.err.Error(), want) {
					t.Errorf("error = %q, want it to contain %q", res.err, want)
				}
			}
			if slices.Contains(e.writes(), "10,2") {
				t.Error("change 10 was rebased after the one below it was refused")
			}
		})
	}
}

func TestChangeRebaseChainClosed(t *testing.T) {
	// Hand-written: a merged change, and one built on an abandoned change.
	e := newEnv(t)
	e.fake.Reply(`{"project":"demo","branch":"main","number":1,"status":"MERGED","open":false}`+"\n",
		append(slices.Clone(dependencyArgs), "change:1")...)
	e.fake.Reply(`{"project":"demo","branch":"main","number":2,"status":"ABANDONED","open":false}`+"\n",
		append(slices.Clone(dependencyArgs), "change:2")...)
	e.fake.Reply(`{"project":"demo","branch":"main","number":3,"status":"NEW","open":true,"dependsOn":[{"number":2}]}`+"\n",
		append(slices.Clone(dependencyArgs), "change:3")...)
	e.fake.Reply("", append(slices.Clone(dependencyArgs), "project:demo", "branch:main", "status:open")...)
	for number, want := range map[string]string{
		"1": "change 1 is merged",
		"3": "change 3 is built on change 2, which is abandoned",
	} {
		res := e.run(t, "change", "rebase", number, "--chain", "--host", "review.example.com")
		if res.err == nil || !strings.Contains(res.err.Error(), want) {
			t.Errorf("rebase %s --chain: error = %v, want %q", number, res.err, want)
		}
	}
	if got := e.writes(); len(got) != 0 {
		t.Errorf("refused rebases ran %q", got)
	}
}
