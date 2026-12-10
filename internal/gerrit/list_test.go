package gerrit_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/gerrit/gerrittest"
)

func listFake(main, submittable string) *gerrittest.Fake {
	return gerrittest.New().
		Reply(main, "query", "--format=JSON", "--current-patch-set", "--", "status:open").
		Reply(submittable, "query", "--format=JSON", "--", "(", "status:open", ")", "is:submittable")
}

func TestListChanges(t *testing.T) {
	fake := listFake(twoChanges, `{"number":101}`+"\n")

	got, err := gerrit.ListChanges(t.Context(), fake, []string{"status:open"})
	if err != nil {
		t.Fatalf("ListChanges() error = %v", err)
	}
	if len(got) != 2 || !got[0].Submittable || got[1].Submittable {
		t.Fatalf("ListChanges() = %+v, want only 101 submittable", got)
	}
}

func TestListChangesErrors(t *testing.T) {
	none := `{"type":"stats","rowCount":0}` + "\n"
	bad := `{"type":"error","message":"bad query"}` + "\n"
	tests := map[string]*gerrittest.Fake{
		"main":        listFake(bad, none),
		"submittable": listFake(twoChanges, bad),
		"transport":   gerrittest.New().Fail(errors.New("down"), "query", "--format=JSON", "--current-patch-set", "--", "status:open"),
	}
	for name, fake := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := gerrit.ListChanges(t.Context(), fake, []string{"status:open"}); err == nil {
				t.Fatal("ListChanges() error = nil, want an error")
			}
		})
	}
}

func TestChangeState(t *testing.T) {
	tests := []struct {
		ch   gerrit.Change
		want string
	}{
		{gerrit.Change{Status: "MERGED"}, "Merged"},
		{gerrit.Change{Status: "ABANDONED"}, "Abandoned"},
		{gerrit.Change{Status: "NEW", WIP: true, Submittable: true}, "WIP"},
		{gerrit.Change{Status: "NEW", Submittable: true}, "Ready"},
		{gerrit.Change{Status: "NEW"}, "Not ready"},
	}
	for _, tt := range tests {
		if got := tt.ch.State(); got != tt.want {
			t.Errorf("%+v.State() = %q, want %q", tt.ch, got, tt.want)
		}
	}
}

func TestPatchSetVotes(t *testing.T) {
	ps := gerrit.PatchSet{Approvals: []gerrit.Approval{
		{Type: "Code-Review", Value: "1"},
		{Type: "Verified", Value: "-1"},
		{Type: "Code-Review", Value: "2"},
		{Type: "Code-Review", Value: "0"},
		{Type: "SUBM", Value: "1"},
		{Type: "Odd", Value: "x"},
	}}
	got := ps.Votes()
	want := []gerrit.Vote{{Label: "Code-Review", Values: []int{2, 1}}, {Label: "Verified", Values: []int{-1}}}
	if !slices.EqualFunc(got, want, func(a, b gerrit.Vote) bool {
		return a.Label == b.Label && slices.Equal(a.Values, b.Values)
	}) {
		t.Fatalf("Votes() = %+v, want %+v", got, want)
	}
}
