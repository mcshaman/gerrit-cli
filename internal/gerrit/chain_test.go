package gerrit_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/gerrit/gerrittest"
)

// stackChange is a change in the query reply format, built on parent's patch set ps
// (no parent when parent is 0).
func stackChange(number int, status string, parent, ps int, current bool) string {
	open := status == "NEW"
	deps := ""
	if parent != 0 {
		deps = fmt.Sprintf(`,"dependsOn":[{"number":%d,"ref":"refs/changes/%02d/%d/%d","isCurrentPatchSet":%t}]`,
			parent, parent%100, parent, ps, current)
	}
	return fmt.Sprintf(`{"project":"demo","branch":"main","number":%d,"subject":"Change %d","status":%q,"open":%t,`+
		`"currentPatchSet":{"number":2}%s}`+"\n", number, number, status, open, deps)
}

var chainArgs = []string{"query", "--format=JSON", "--current-patch-set", "--dependencies", "--"}

func openArgs() []string {
	return append(slices.Clone(chainArgs), "project:demo", "branch:main", "status:open")
}

func changeArgs(n int) []string {
	return append(slices.Clone(chainArgs), fmt.Sprintf("change:%d", n))
}

func numbers(chain gerrit.Chain) []int {
	var out []int
	for _, l := range chain.Links {
		out = append(out, l.Change.Number)
	}
	return out
}

func chainOf(t *testing.T, fake *gerrittest.Fake, number int) gerrit.Chain {
	t.Helper()
	ch, err := gerrit.GetChangeWithDependencies(t.Context(), fake, fmt.Sprint(number))
	if err != nil {
		t.Fatal(err)
	}
	chain, err := gerrit.RelationChain(t.Context(), fake, ch)
	if err != nil {
		t.Fatalf("RelationChain() error = %v", err)
	}
	return chain
}

func TestRelationChain(t *testing.T) {
	// 1 is merged; 2 is built on it, 3 on an old patch set of 2, and 4 and 5 both on 3.
	// 6 is open but in no chain.
	open := stackChange(2, "NEW", 1, 1, true) + stackChange(3, "NEW", 2, 1, false) +
		stackChange(4, "NEW", 3, 2, true) + stackChange(5, "NEW", 3, 2, true) + stackChange(6, "NEW", 0, 0, false)
	fake := gerrittest.New().
		Reply(open, openArgs()...).
		Reply(stackChange(2, "NEW", 1, 1, true), changeArgs(2)...).
		Reply(stackChange(1, "MERGED", 0, 0, false), changeArgs(1)...)

	chain := chainOf(t, fake, 2)
	if got, want := numbers(chain), []int{5, 4, 3, 2, 1}; !slices.Equal(got, want) {
		t.Fatalf("chain = %v, want %v", got, want)
	}
	if got := chain.Links[2].Outdated; got != "built on patch set 1 of change 2, which is now at 2" {
		t.Errorf("change 3 outdated = %q", got)
	}
	for _, i := range []int{0, 1, 3, 4} {
		if l := chain.Links[i]; l.Outdated != "" {
			t.Errorf("change %d outdated = %q, want it up to date", l.Change.Number, l.Outdated)
		}
	}
	if want := []int{3, 4, 5}; !slices.Equal(chain.Rebase, want) {
		t.Errorf("rebase order = %v, want %v", chain.Rebase, want)
	}
}

func TestRelationChainAbandonedParent(t *testing.T) {
	open := stackChange(2, "NEW", 1, 1, true) + stackChange(3, "NEW", 2, 2, true)
	fake := gerrittest.New().
		Reply(open, openArgs()...).
		Reply(stackChange(3, "NEW", 2, 2, true), changeArgs(3)...).
		Reply(stackChange(1, "ABANDONED", 0, 0, false), changeArgs(1)...)

	chain := chainOf(t, fake, 3)
	if got, want := numbers(chain), []int{3, 2, 1}; !slices.Equal(got, want) {
		t.Fatalf("chain = %v, want %v", got, want)
	}
	if l := chain.Links[1]; !l.ParentAbandoned || !strings.Contains(l.Outdated, "abandoned") {
		t.Fatalf("change 2 = %+v, want it flagged for its abandoned parent", l)
	}
	// Gerrit won't rebase 2, and 3 is fine until 2 moves.
	if len(chain.Rebase) != 0 {
		t.Fatalf("rebase order = %v, want none", chain.Rebase)
	}
}

func TestRelationChainErrors(t *testing.T) {
	ch := gerrit.Change{Number: 2, Project: "demo", Branch: "main", Open: true,
		DependsOn: []gerrit.Dependency{{Number: 1, IsCurrentPatchSet: true}}}
	if _, err := gerrit.RelationChain(t.Context(), gerrittest.New(), ch); err == nil {
		t.Fatal("RelationChain() with the open changes query failing: error = nil")
	}
	// The closed parent can't be found.
	fake := gerrittest.New().Reply(`{"type":"stats","rowCount":0}`+"\n", openArgs()...).
		Reply(`{"type":"stats","rowCount":0}`+"\n", changeArgs(1)...)
	if _, err := gerrit.RelationChain(t.Context(), fake, ch); err == nil {
		t.Fatal("RelationChain() with a missing parent: error = nil")
	}
}

func TestDependencyPatchSet(t *testing.T) {
	for ref, want := range map[string]int{"refs/changes/45/12345/3": 3, "": 0, "refs/changes/45/12345/x": 0} {
		if got := (gerrit.Dependency{Ref: ref}).PatchSet(); got != want {
			t.Errorf("PatchSet(%q) = %d, want %d", ref, got, want)
		}
	}
}
