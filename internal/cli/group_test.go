package cli_test

import (
	"strings"
	"testing"
)

const groupsVerbose = "Administrators\tuuid-admins\tGerrit Site Administrators\tAdministrators\tuuid-admins\tfalse\n" +
	"Release Team\tuuid-release\tPeople who cut releases\tAdministrators\tuuid-admins\ttrue\n"

const membersOutput = "id\tusername\tfull name\temail\n" +
	"1000001\talice\tAlice Example\talice@example.com\n" +
	"1000002\tbob\tn/a\tn/a\n"

func TestGroupList(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(groupsVerbose, "ls-groups", "--verbose")
	e.mustRun(t, "group_list", "group", "list", "--host", "review")
}

func TestGroupListOptions(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(groupsVerbose, "ls-groups", "--verbose", "--project", "tools/cli", "--user", "alice", "--match", "Team", "--owned", "--limit", "2")
	e.mustRun(t, "group_list_json", "group", "ls", "--host", "review", "-p", "tools/cli", "--member", "alice", "-m", "Team", "--owned", "-n", "2", "--json")
}

func TestGroupListEmpty(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply("", "ls-groups", "--verbose")
	if res := e.mustRun(t, "", "group", "list", "--host", "review"); !strings.Contains(res.stderr, "No groups found") {
		t.Fatalf("group list stderr = %q, want a note", res.stderr)
	}
}

func TestGroupMembers(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(membersOutput, "ls-members", "Release Team", "--recursive")
	e.mustRun(t, "group_members", "group", "members", "Release Team", "--recursive", "--host", "review")
}

func TestGroupMembersJSON(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(membersOutput, "ls-members", "Release Team")
	e.mustRun(t, "group_members_json", "group", "members", "Release Team", "--json", "--host", "review")
}

func TestGroupMembersEmptyAndErrors(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply("id\tusername\tfull name\temail\n", "ls-members", "Empty")
	if res := e.mustRun(t, "", "group", "members", "Empty", "--host", "review"); !strings.Contains(res.stderr, "no members") {
		t.Fatalf("group members stderr = %q, want a note", res.stderr)
	}
	e.fake.Reply("Group not found or not visible\n", "ls-members", "Missing")
	if res := e.run(t, "group", "members", "Missing", "--host", "review"); res.err == nil || !strings.Contains(res.err.Error(), "not found") {
		t.Fatalf("group members error = %v, want not found", res.err)
	}
}
