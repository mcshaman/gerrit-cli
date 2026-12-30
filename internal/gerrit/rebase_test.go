package gerrit_test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/gerrit/gerrittest"
)

func TestOpenLine(t *testing.T) {
	otherBranch := strings.Replace(stackChange(1, "NEW", 0, 0), `"branch":"main"`, `"branch":"stable"`, 1)
	tests := []struct {
		name string
		open string
		one  string // change 1, when it isn't among the open changes
		want []int
	}{
		{"whole chain, without side branches", stackChange(1, "NEW", 0, 0) + stackChange(2, "WIP", 1, 1) + stackChange(4, "NEW", 2, 2), "", []int{1, 2, 3}},
		{"on a merged change", stackChange(2, "NEW", 1, 2), stackChange(1, "MERGED", 0, 0), []int{2, 3}},
		{"on a change for another branch", stackChange(2, "NEW", 1, 2), otherBranch, []int{2, 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			top := stackChange(3, "NEW", 2, 2)
			fake := gerrittest.New().Reply(top, changeArgs(3)...).Reply(tt.open+top, openArgs()...)
			if tt.one != "" {
				fake.Reply(tt.one, changeArgs(1)...)
			}
			ch, err := gerrit.GetChangeWithDependencies(t.Context(), fake, "3")
			if err != nil {
				t.Fatal(err)
			}
			line, err := gerrit.OpenLine(t.Context(), fake, ch)
			if err != nil {
				t.Fatalf("OpenLine() error = %v", err)
			}
			var got []int
			for _, l := range line {
				got = append(got, l.Number)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("OpenLine() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOpenLineErrors(t *testing.T) {
	ch := gerrit.Change{Number: 2, Project: "demo", Branch: "main", Open: true,
		DependsOn: []gerrit.Dependency{{Number: 1, IsCurrentPatchSet: true}}}

	fake := gerrittest.New().Reply(noChanges, openArgs()...).Reply(stackChange(1, "ABANDONED", 0, 0), changeArgs(1)...)
	_, err := gerrit.OpenLine(t.Context(), fake, ch)
	var abandoned *gerrit.AbandonedParentError
	if !errors.As(err, &abandoned) || abandoned.Change != 2 || abandoned.Parent != 1 {
		t.Fatalf("OpenLine() on an abandoned change: error = %v, want an AbandonedParentError of 2 on 1", err)
	}
	if _, err := gerrit.OpenLine(t.Context(), gerrittest.New(), ch); err == nil {
		t.Fatal("OpenLine() with the open changes query failing: error = nil")
	}
	fake = gerrittest.New().Reply(noChanges, openArgs()...).Reply(noChanges, changeArgs(1)...)
	if _, err := gerrit.OpenLine(t.Context(), fake, ch); err == nil {
		t.Fatal("OpenLine() with a missing parent: error = nil")
	}
}

func TestRebaseChain(t *testing.T) {
	const path = "changes/3/rebase:chain"
	fake := gerrittest.New().ReplyPost(
		`{"rebased_changes":[{"_number":2,"current_revision_number":1},{"_number":3,"current_revision_number":4}]}`, path)
	got, err := gerrit.RebaseChain(t.Context(), fake, 3)
	if want := map[int]int{2: 1, 3: 4}; err != nil || !maps.Equal(got, want) {
		t.Fatalf("RebaseChain() = %v, %v; want %v", got, err, want)
	}
	fake.ReplyPost("[]", path)
	if _, err := gerrit.RebaseChain(t.Context(), fake, 3); err == nil || !strings.Contains(err.Error(), "unexpected reply") {
		t.Fatalf("RebaseChain() with an odd reply: error = %v", err)
	}
	fake.FailPost(errors.New("down"), path)
	if _, err := gerrit.RebaseChain(t.Context(), fake, 3); err == nil || !strings.Contains(err.Error(), "rebase the chain of change 3: down") {
		t.Fatalf("RebaseChain() failing: error = %v", err)
	}
}
