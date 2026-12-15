package gerrit_test

import (
	"errors"
	"reflect"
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

func TestVoters(t *testing.T) {
	alice := gerrit.Account{Name: "Alice", Username: "alice"}
	bob := gerrit.Account{Name: "Bob", Email: "bob@example.com"}
	ps := &gerrit.PatchSet{Approvals: []gerrit.Approval{
		{Type: "Code-Review", Value: "-1", By: alice},
		{Type: "Verified", Value: "1", By: bob},
		{Type: "Code-Review", Value: "2", By: bob},
		{Type: "Code-Review", Value: "0", By: gerrit.Account{Username: "carol"}},
		{Type: "SUBM", Value: "1", By: alice},
	}}
	got := ps.Voters()
	want := []gerrit.LabelVoters{
		{Label: "Code-Review", Voters: []gerrit.Voter{{Account: bob, Value: 2}, {Account: alice, Value: -1}}},
		{Label: "Verified", Voters: []gerrit.Voter{{Account: bob, Value: 1}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Voters() = %+v, want %+v", got, want)
	}
	for _, tt := range []struct {
		label   string
		account gerrit.Account
		want    int
	}{
		{"Code-Review", gerrit.Account{Username: "alice"}, -1},
		{"Code-Review", gerrit.Account{Email: "bob@example.com"}, 2},
		{"Verified", alice, 0},
		{"Code-Review", gerrit.Account{Username: "carol"}, 0},
	} {
		if got := ps.Vote(tt.label, tt.account); got != tt.want {
			t.Errorf("Vote(%s, %+v) = %d, want %d", tt.label, tt.account, got, tt.want)
		}
	}
	var none *gerrit.PatchSet
	if got := none.Vote("Code-Review", alice); got != 0 {
		t.Errorf("Vote on no patch set = %d, want 0", got)
	}
}

func TestAccountSame(t *testing.T) {
	tests := []struct {
		a, b gerrit.Account
		want bool
	}{
		{gerrit.Account{Username: "a", Name: "A"}, gerrit.Account{Username: "a", Name: "Other"}, true},
		{gerrit.Account{Username: "a"}, gerrit.Account{Username: "b"}, false},
		{gerrit.Account{Username: "a", Email: "x@example.com"}, gerrit.Account{Email: "x@example.com"}, false},
		{gerrit.Account{Email: "x@example.com"}, gerrit.Account{Email: "x@example.com", Name: "X"}, true},
		{gerrit.Account{Name: "X"}, gerrit.Account{Name: "X"}, true},
		{gerrit.Account{Name: "X"}, gerrit.Account{Name: "Y"}, false},
	}
	for _, tt := range tests {
		if got := tt.a.Same(tt.b); got != tt.want {
			t.Errorf("%+v.Same(%+v) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}
