package cli_test

import (
	"strings"
	"testing"
)

func TestProjectList(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(fixture(t, "projects.json"), "ls-projects", "--format", "JSON")
	res := e.mustRun(t, "project_list", "project", "list", "--host", "review")
	if res.stderr != "" {
		t.Fatalf("project list stderr = %q, want nothing when every project was listed", res.stderr)
	}
}

func TestProjectListMore(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(fixture(t, "projects_limited.json"), "ls-projects", "--format", "JSON", "--limit", "2")
	res := e.mustRun(t, "", "project", "list", "--host", "review", "-n", "2")
	if !strings.Contains(res.stderr, "raise --limit") {
		t.Fatalf("project list stderr = %q, want a note about more projects", res.stderr)
	}
}

func TestProjectListOptions(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(fixture(t, "projects_description.json"),
		"ls-projects", "--format", "JSON", "--prefix", "tools/", "--description")
	e.mustRun(t, "project_list_description", "project", "ls", "--host", "review", "-p", "tools/", "-d")

	e.fake.Reply("{}", "ls-projects", "--format", "JSON", "--match", "cli", "--limit", "5")
	e.mustRun(t, "", "project", "ls", "--host", "review", "-m", "cli", "-n", "5")
}

func TestProjectListJSON(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(fixture(t, "projects.json"), "ls-projects", "--format", "JSON")
	e.mustRun(t, "project_list_json", "project", "list", "--host", "review", "--json")
}

func TestProjectListEmpty(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply("{}", "ls-projects", "--format", "JSON", "--prefix", "nothing/")
	res := e.mustRun(t, "", "project", "list", "--host", "review", "--prefix", "nothing/")
	if res.stdout != "" || !strings.Contains(res.stderr, "No projects found") {
		t.Fatalf("project list = %q, stderr %q; want only a note on stderr", res.stdout, res.stderr)
	}
}
