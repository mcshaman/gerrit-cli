package cli_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gitrepo"
)

func TestChangeListOperators(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		terms []string
	}{
		{"negated without --", []string{"-A", "owner:alice", "-is:wip"},
			[]string{"status:open", "owner:alice", "-is:wip", "limit:25"}},
		{"negated group", []string{"-(is:wip OR is:private)"},
			[]string{"status:open", "-(is:wip OR is:private)", "limit:25"}},
		{"after --", []string{"--", "-is:wip", "-o"}, []string{"status:open", "-is:wip", "-o", "limit:25"}},
		{"status: replaces open", []string{"status:merged"}, []string{"status:merged", "limit:25"}},
		{"is:closed replaces open", []string{"is:closed"}, []string{"is:closed", "limit:25"}},
		{"is:wip keeps open", []string{"is:wip"}, []string{"status:open", "is:wip", "limit:25"}},
		{"--status still wins", []string{"--status", "merged", "status:open"},
			[]string{"status:merged", "status:open", "limit:25"}},
		{"limit: replaces 25", []string{"limit:5"}, []string{"status:open", "limit:5"}},
		{"-n still wins", []string{"-n", "3", "limit:5"}, []string{"status:open", "limit:5", "limit:3"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.fake.Reply(fixture(t, "changes.json"), append([]string{"query", "--format=JSON", "--"}, tt.terms...)...)
			e.mustRun(t, "", append([]string{"change", "list", "--host", "review.example.com"}, tt.args...)...)
		})
	}
}

func TestChangeListOperatorsInClone(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		terms []string
		note  string
	}{
		{"project: replaces the clone's", []string{"project:web"},
			[]string{"status:open", "project:web", "limit:25"}, ""},
		{"projects: too", []string{"projects:tools/"},
			[]string{"status:open", "projects:tools/", "limit:25"}, ""},
		{"branch: replaces the clone's branch", []string{"branch:stable"},
			[]string{"status:open", "project:demo", "branch:stable", "limit:25"}, "project demo (current repo)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := demoClone(t)
			e.git.Tracking = &gitrepo.Upstream{Remote: "origin", Branch: "main"}
			e.fake.Reply(fixture(t, "changes.json"), append([]string{"query", "--format=JSON", "--"}, tt.terms...)...)
			res := e.mustRun(t, "", append([]string{"change", "list", "--host", "review.example.com"}, tt.args...)...)
			if !strings.Contains(res.stderr, tt.note) || (tt.note == "" && res.stderr != "") {
				t.Fatalf("change list stderr = %q, want %q", res.stderr, tt.note)
			}
		})
	}
}

func TestChangeListUnknownFlag(t *testing.T) {
	// A word that isn't an operator is still an unknown flag.
	e := newEnv(t)
	res := e.run(t, "change", "list", "--host", "review.example.com", "-x:y")
	if res.err == nil || !strings.Contains(res.err.Error(), "unknown shorthand flag") {
		t.Fatalf("change list -x:y error = %v, want an unknown flag", res.err)
	}
}

func TestCompleteOperators(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(`{"tools/cli": {"state": "ACTIVE"}, "tools/web": {"state": "ACTIVE"}, "web": {"state": "ACTIVE"}}`,
		"ls-projects", "--format", "JSON").
		Reply(groupsForCompletion, "ls-groups", "--verbose").
		ReplyBranches("tools/cli", "main", "stable")
	h := []string{"change", "list", "--host", "review.example.com"}

	tests := []struct {
		args []string
		want []string
	}{
		{[]string{"ow"}, []string{"owner:\te.g. owner:self", "ownerin:\te.g. ownerin:Administrators"}},
		{[]string{"is:w"}, []string{"is:watched\tit's in a project you watch", "is:wip\twork in progress"}},
		{[]string{"-is:wi"}, []string{"-is:wip\twork in progress"}},
		{[]string{"(status:m"}, []string{"(status:merged"}},
		{[]string{"owner:"}, []string{"owner:self\tyou"}},
		{[]string{"project:"}, []string{"project:tools/", "project:web"}},
		{[]string{"project:tools/"}, []string{"project:tools/cli", "project:tools/web"}},
		{[]string{"ownerin:Rel"}, []string{"ownerin:Release Team\tPeople who cut releases"}},
		{[]string{"project:tools/cli", "branch:"}, []string{"branch:main", "branch:stable"}},
		{[]string{"-p", "tools/cli", "-is:wip", "branch:s"}, []string{"branch:stable"}},
		{[]string{"message:"}, nil},
		{[]string{"nosuch:"}, nil},
	}
	for _, tt := range tests {
		if got := e.complete(t, append(slices.Clone(h), tt.args...)...); !slices.Equal(got, tt.want) {
			t.Errorf("complete %q = %q, want %q", tt.args, got, tt.want)
		}
	}

	// Operator names don't get a space after them, so the value can follow.
	res := e.run(t, append([]string{"__complete"}, append(h, "lab")...)...)
	if want := "label:\te.g. label:Code-Review=+2\n:6\n"; !strings.HasPrefix(res.stdout, want) {
		t.Fatalf("label completion = %q, want %q", res.stdout, want)
	}
}
