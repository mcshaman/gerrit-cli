package gerrit_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/gerrit/gerrittest"
)

func TestListGroups(t *testing.T) {
	fake := gerrittest.New().Reply(
		"Developers\tuuid-dev\tPeople who write code\tAdministrators\tuuid-admin\ttrue\n"+
			"Release Team\tuuid-rel\t\tDevelopers\tuuid-dev\tfalse\n",
		"ls-groups", "--verbose", "--project", "demo", "--user", "alice", "--match", "e", "--owned", "--limit", "5")

	got, err := gerrit.ListGroups(t.Context(), fake, gerrit.GroupQuery{Project: "demo", User: "alice", Match: "e", Owned: true, Limit: 5})
	if err != nil {
		t.Fatalf("ListGroups() error = %v", err)
	}
	want := []gerrit.Group{
		{Name: "Developers", UUID: "uuid-dev", Description: "People who write code", OwnerName: "Administrators", OwnerUUID: "uuid-admin", VisibleToAll: true},
		{Name: "Release Team", UUID: "uuid-rel", OwnerName: "Developers", OwnerUUID: "uuid-dev"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListGroups() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestListGroupsErrors(t *testing.T) {
	short := gerrittest.New().Reply("Developers\tuuid\n", "ls-groups", "--verbose")
	if _, err := gerrit.ListGroups(t.Context(), short, gerrit.GroupQuery{}); err == nil {
		t.Fatal("ListGroups(short line) error = nil")
	}
	failing := gerrittest.New().Fail(errors.New("down"), "ls-groups", "--verbose")
	if _, err := gerrit.ListGroups(t.Context(), failing, gerrit.GroupQuery{}); err == nil {
		t.Fatal("ListGroups(transport) error = nil")
	}
}

func TestListMembers(t *testing.T) {
	fake := gerrittest.New().Reply(
		"id\tusername\tfull name\temail\n"+
			"1000001\talice\tAlice Example\talice@example.com\n"+
			"1000002\tci-bot\tn/a\tn/a\n",
		"ls-members", "Release Team", "--recursive")

	got, err := gerrit.ListMembers(t.Context(), fake, "Release Team", true)
	if err != nil {
		t.Fatalf("ListMembers() error = %v", err)
	}
	want := []gerrit.Member{
		{ID: 1000001, Username: "alice", Name: "Alice Example", Email: "alice@example.com"},
		{ID: 1000002, Username: "ci-bot"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListMembers() = %+v, want %+v", got, want)
	}
}

func TestListMembersErrors(t *testing.T) {
	tests := map[string]*gerrittest.Fake{
		"bad id":    gerrittest.New().Reply("id\tusername\tfull name\temail\nx\ta\tb\tc\n", "ls-members", "g"),
		"short":     gerrittest.New().Reply("1\ta\n", "ls-members", "g"),
		"transport": gerrittest.New().Fail(errors.New("connection refused"), "ls-members", "g"),
		"not found": gerrittest.New().Reply("Group not found or not visible\n", "ls-members", "g"),
	}
	for name, fake := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := gerrit.ListMembers(t.Context(), fake, "g", false)
			if err == nil {
				t.Fatal("ListMembers() error = nil, want an error")
			}
			if name == "not found" && !errors.Is(err, gerrit.ErrNotFound) {
				t.Fatalf("ListMembers() error = %v, want ErrNotFound", err)
			}
		})
	}
}
