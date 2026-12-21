package gerrit_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/gerrit/gerrittest"
)

// stackChange is a change in the query reply format, at patch set 2, built on parent's patch
// set ps (no parent when parent is 0). Status WIP is an open change that is work in progress.
func stackChange(number int, status string, parent, ps int) string {
	wip := status == "WIP"
	if wip {
		status = "NEW"
	}
	deps := ""
	if parent != 0 {
		deps = fmt.Sprintf(`,"dependsOn":[{"number":%d,"revision":"r%d-%d","ref":"refs/changes/%02d/%d/%d","isCurrentPatchSet":%t}]`,
			parent, parent, ps, parent%100, parent, ps, ps == 2)
	}
	return fmt.Sprintf(`{"project":"demo","branch":"main","number":%d,"subject":"Change %d","status":%q,"open":%t,"wip":%t,`+
		`"currentPatchSet":{"number":2,"revision":"r%d-2"}%s}`+"\n", number, number, status, status == "NEW", wip, number, deps)
}

var chainArgs = []string{"query", "--format=JSON", "--current-patch-set", "--dependencies", "--"}

func openArgs() []string {
	return append(slices.Clone(chainArgs), "project:demo", "branch:main", "status:open")
}

func submittableArgs() []string {
	return []string{"query", "--format=JSON", "--", "project:demo", "branch:main", "status:open", "is:submittable"}
}

func branchMergeableArgs() []string {
	return []string{"query", "--format=JSON", "--", "project:demo", "branch:main", "status:open", "is:mergeable"}
}

// noMergeable is the reply of a server that doesn't index whether changes merge.
const noMergeable = `{"type":"error","message":"'is:mergeable' operator is not supported on this gerrit host"}` + "\n"

func changeArgs(n int) []string {
	return append(slices.Clone(chainArgs), fmt.Sprintf("change:%d", n))
}

func chainOf(t *testing.T, fake *gerrittest.Fake, number int) gerrit.Chain {
	t.Helper()
	ch, err := gerrit.GetChangeWithDependencies(t.Context(), fake, fmt.Sprint(number))
	if err != nil {
		t.Fatal(err)
	}
	chain, err := gerrit.RelationChain(t.Context(), fake, nil, ch)
	if err != nil {
		t.Fatalf("RelationChain() error = %v", err)
	}
	return chain
}

// describe is each change in the chain as "number parent patch-set state".
func describe(chain gerrit.Chain) []string {
	var out []string
	for _, l := range chain.Links {
		parent := 0
		if l.Parent != nil {
			parent = l.Parent.Number
		}
		out = append(out, fmt.Sprintf("%d on %d ps%d %s", l.Change.Number, parent, l.PatchSet, l.State))
	}
	return out
}

func TestRelationChain(t *testing.T) {
	// 1 is merged. The line asked for is 4 on 3, 3 on an old patch set of 2, and 2 on 1.
	// Beside it: 5 and 8 on 4, 8 on an old patch set; 6 on 3; 7 on the current patch set of
	// 2, which the line isn't built on. 11 is on patch set 1 of 1, from before 1 was merged.
	// 9 is another chain, on the merged patch set of 1, and 10 is in no chain.
	open := stackChange(2, "NEW", 1, 2) + stackChange(3, "NEW", 2, 1) + stackChange(4, "NEW", 3, 2) +
		stackChange(5, "WIP", 4, 2) + stackChange(6, "NEW", 3, 2) + stackChange(7, "NEW", 2, 2) +
		stackChange(8, "NEW", 4, 1) + stackChange(9, "NEW", 1, 2) + stackChange(10, "NEW", 0, 0) +
		stackChange(11, "NEW", 1, 1)
	fake := gerrittest.New().
		Reply(open, openArgs()...).
		Reply(stackChange(6, "NEW", 3, 2), submittableArgs()...).
		// 7 conflicts with the branch.
		Reply(strings.ReplaceAll(open, stackChange(7, "NEW", 2, 2), ""), branchMergeableArgs()...).
		Reply(stackChange(4, "NEW", 3, 2), changeArgs(4)...).
		Reply(stackChange(1, "MERGED", 0, 0), changeArgs(1)...)

	chain := chainOf(t, fake, 4)
	want := []string{
		"8 on 4 ps2 Indirect relation",
		"5 on 4 ps2 WIP",
		"4 on 3 ps2 Active",
		"6 on 3 ps2 Submittable",
		"3 on 2 ps2 Active",
		"7 on 2 ps2 Indirect relation",
		"2 on 1 ps1 Not current",
		"11 on 1 ps2 Indirect relation",
		"1 on 0 ps2 Merged",
	}
	if got := describe(chain); !slices.Equal(got, want) {
		t.Fatalf("chain =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if chain.Branch != "main" {
		t.Errorf("branch = %q, want main", chain.Branch)
	}
	for _, l := range chain.Links {
		if wantIn := slices.Contains([]int{1, 2, 3, 4}, l.Change.Number); l.InLine != wantIn {
			t.Errorf("change %d in line = %v, want %v", l.Change.Number, l.InLine, wantIn)
		}
	}
	if got := chain.Links[4].Outdated; got != "built on patch set 1 of change 2, which is now at 2" {
		t.Errorf("change 3 outdated = %q", got)
	}
	if l := chain.Links[5]; *l.Change.Mergeable || l.Outdated != "conflicts with branch main" {
		t.Errorf("change 7 = %+v, want it to conflict", l)
	}
	if !*chain.Links[0].Change.Mergeable || chain.Links[8].Change.Mergeable != nil {
		t.Errorf("mergeable of 8 = %v and of merged 1 = %v, want true and unknown",
			*chain.Links[0].Change.Mergeable, chain.Links[8].Change.Mergeable)
	}
	// 11, built on an old patch set of 1; 7, which conflicts; then 3 and everything built on
	// it, which includes 8 (itself outdated).
	if want := []int{11, 7, 3, 4, 5, 8, 6}; !slices.Equal(chain.Rebase, want) {
		t.Errorf("rebase order = %v, want %v", chain.Rebase, want)
	}
}

func TestRelationChainMergedNotCurrent(t *testing.T) {
	// 2 is built on patch set 1 of 1, and patch set 2 of 1 was merged.
	fake := gerrittest.New().
		Reply(stackChange(2, "NEW", 1, 1), openArgs()...).
		Reply(noChanges, submittableArgs()...).
		Reply(noMergeable, branchMergeableArgs()...).
		Reply(stackChange(2, "NEW", 1, 1), changeArgs(2)...).
		Reply(stackChange(1, "MERGED", 0, 0), changeArgs(1)...)

	want := []string{"2 on 1 ps2 Active", "1 on 0 ps1 Merged, not current"}
	if got := describe(chainOf(t, fake, 2)); !slices.Equal(got, want) {
		t.Fatalf("chain = %q, want %q", got, want)
	}
}

func TestRelationChainREST(t *testing.T) {
	// 2 is built on 1, which is merged, and conflicts with the branch; 3 is another chain.
	// With the REST API, only the open changes in the chain are asked about, and no
	// is:mergeable search is made.
	fake := gerrittest.New().
		Reply(stackChange(2, "NEW", 1, 2)+stackChange(3, "NEW", 0, 0), openArgs()...).
		Reply(noChanges, submittableArgs()...).
		Reply(stackChange(2, "NEW", 1, 2), changeArgs(2)...).
		Reply(stackChange(1, "MERGED", 0, 0), changeArgs(1)...).
		ReplyREST(`{"mergeable":false}`, "changes/2/revisions/current/mergeable")
	ch, err := gerrit.GetChangeWithDependencies(t.Context(), fake, "2")
	if err != nil {
		t.Fatal(err)
	}
	chain, err := gerrit.RelationChain(t.Context(), fake, fake, ch)
	if err != nil {
		t.Fatalf("RelationChain() error = %v", err)
	}
	if l := chain.Links[0]; l.Change.Mergeable == nil || *l.Change.Mergeable || l.Outdated != "conflicts with branch main" {
		t.Errorf("change 2 = %+v, want it to conflict", l)
	}
	if !slices.Equal(chain.Rebase, []int{2}) {
		t.Errorf("rebase order = %v, want [2]", chain.Rebase)
	}

	fake.FailREST(errors.New("down"), "changes/2/revisions/current/mergeable")
	if _, err := gerrit.RelationChain(t.Context(), fake, fake, ch); err == nil || !strings.Contains(err.Error(), "check whether change 2 merges: down") {
		t.Fatalf("RelationChain() with the REST API failing: error = %v", err)
	}
}

func TestRelationChainOfMergedChange(t *testing.T) {
	// 1 is merged; 2 is built on it, and 3 is another chain on the branch.
	fake := gerrittest.New().
		Reply(stackChange(2, "NEW", 1, 2)+stackChange(3, "NEW", 0, 0), openArgs()...).
		Reply(noChanges, submittableArgs()...).
		Reply(noMergeable, branchMergeableArgs()...).
		Reply(stackChange(1, "MERGED", 0, 0), changeArgs(1)...)

	want := []string{"2 on 1 ps2 Active", "1 on 0 ps2 Merged"}
	if got := describe(chainOf(t, fake, 1)); !slices.Equal(got, want) {
		t.Fatalf("chain = %q, want %q", got, want)
	}
}

func TestRelationChainAbandonedParent(t *testing.T) {
	open := stackChange(2, "NEW", 1, 2) + stackChange(3, "NEW", 2, 2)
	fake := gerrittest.New().
		Reply(open, openArgs()...).
		Reply(noChanges, submittableArgs()...).
		Reply(noMergeable, branchMergeableArgs()...).
		Reply(stackChange(3, "NEW", 2, 2), changeArgs(3)...).
		Reply(stackChange(1, "ABANDONED", 0, 0), changeArgs(1)...)

	chain := chainOf(t, fake, 3)
	want := []string{"3 on 2 ps2 Active", "2 on 1 ps2 Active", "1 on 0 ps2 Abandoned"}
	if got := describe(chain); !slices.Equal(got, want) {
		t.Fatalf("chain = %q, want %q", got, want)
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
	if _, err := gerrit.RelationChain(t.Context(), gerrittest.New(), nil, ch); err == nil {
		t.Fatal("RelationChain() with the open changes query failing: error = nil")
	}
	fake := gerrittest.New().Reply(noChanges, openArgs()...)
	if _, err := gerrit.RelationChain(t.Context(), fake, nil, ch); err == nil {
		t.Fatal("RelationChain() with the is:submittable query failing: error = nil")
	}
	fake = gerrittest.New().Reply(noChanges, openArgs()...).Reply(noChanges, submittableArgs()...).
		Reply(`{"type":"error","message":"too busy"}`, branchMergeableArgs()...)
	if _, err := gerrit.RelationChain(t.Context(), fake, nil, ch); err == nil || !strings.Contains(err.Error(), "merges") {
		t.Fatalf("RelationChain() with the is:mergeable query failing: error = %v", err)
	}
	// The closed parent can't be found.
	fake = gerrittest.New().Reply(noChanges, openArgs()...).Reply(noChanges, submittableArgs()...).
		Reply(noMergeable, branchMergeableArgs()...).Reply(noChanges, changeArgs(1)...)
	if _, err := gerrit.RelationChain(t.Context(), fake, nil, ch); err == nil {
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

func TestOwnedBy(t *testing.T) {
	numbers := make([]int, 101)
	terms := make([]string, 100)
	for i := range numbers {
		numbers[i] = i + 1
		if i < 100 {
			terms[i] = fmt.Sprintf("change:%d", i+1)
		}
	}
	// A hundred changes at a time, so the query stays short.
	fake := gerrittest.New().
		Reply(stackChange(2, "NEW", 0, 0), "query", "--format=JSON", "--", "(", strings.Join(terms, " OR "), ")", `owner:"Alice Example"`).
		Reply(stackChange(101, "NEW", 0, 0), "query", "--format=JSON", "--", "(", "change:101", ")", `owner:"Alice Example"`)
	owned, err := gerrit.OwnedBy(t.Context(), fake, "Alice Example", numbers)
	if err != nil {
		t.Fatal(err)
	}
	if len(owned) != 2 || !owned[2] || !owned[101] {
		t.Fatalf("owned = %v, want 2 and 101", owned)
	}

	fake = gerrittest.New().Fail(errors.New("down"), "query", "--format=JSON", "--", "(", "change:1", ")", "owner:self")
	if _, err := gerrit.OwnedBy(t.Context(), fake, "self", []int{1}); err == nil || !strings.Contains(err.Error(), "find the changes self owns") {
		t.Fatalf("OwnedBy() with the query failing: error = %v", err)
	}
}

func TestChainOnly(t *testing.T) {
	// The chain of TestRelationChain, keeping 5 (on 4) and 7 (on 2): 8 and 6 go, the line
	// stays.
	open := stackChange(2, "NEW", 1, 2) + stackChange(3, "NEW", 2, 1) + stackChange(4, "NEW", 3, 2) +
		stackChange(5, "WIP", 4, 2) + stackChange(6, "NEW", 3, 2) + stackChange(7, "NEW", 2, 2) +
		stackChange(8, "NEW", 4, 1)
	fake := gerrittest.New().
		Reply(open, openArgs()...).
		Reply(noChanges, submittableArgs()...).
		Reply(noMergeable, branchMergeableArgs()...).
		Reply(stackChange(4, "NEW", 3, 2), changeArgs(4)...).
		Reply(stackChange(1, "MERGED", 0, 0), changeArgs(1)...)
	chain := chainOf(t, fake, 4).Only(func(l gerrit.Link) bool { return l.Change.Number == 5 || l.Change.Number == 7 })
	var got []int
	for _, l := range chain.Links {
		got = append(got, l.Change.Number)
	}
	if want := []int{5, 4, 3, 7, 2, 1}; !slices.Equal(got, want) {
		t.Fatalf("links = %v, want %v", got, want)
	}
	if want := []int{3, 4, 5}; !slices.Equal(chain.Rebase, want) || chain.Branch != "main" {
		t.Fatalf("rebase = %v on %q, want %v on main", chain.Rebase, chain.Branch, want)
	}
}
