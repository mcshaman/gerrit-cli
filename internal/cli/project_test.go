package cli_test

import (
	"strings"
	"testing"
)

const projectsJSON = `{
  "tools/cli": {"id": "tools%2Fcli", "state": "ACTIVE", "description": "Command-line helpers"},
  "All-Projects": {"id": "All-Projects", "state": "ACTIVE", "description": "Access inherited by all other projects."},
  "archive/old-site": {"id": "archive%2Fold-site", "state": "READ_ONLY"},
  "web/frontend": {"id": "web%2Ffrontend", "state": "ACTIVE", "_more_projects": true}
}`

func TestProjectList(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(projectsJSON, "ls-projects", "--format", "JSON")
	res := e.mustRun(t, "project_list", "project", "list", "--host", "review")
	if !strings.Contains(res.stderr, "raise --limit") {
		t.Fatalf("project list stderr = %q, want a note about more projects", res.stderr)
	}
}

func TestProjectListOptions(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(`{"tools/cli": {"id": "tools%2Fcli", "state": "ACTIVE", "description": "Command-line helpers"}}`,
		"ls-projects", "--format", "JSON", "--prefix", "tools/", "--match", "cli", "--limit", "5", "--description")
	e.mustRun(t, "project_list_description", "project", "ls", "--host", "review", "-p", "tools/", "-m", "cli", "-n", "5", "-d")
}

func TestProjectListJSON(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(projectsJSON, "ls-projects", "--format", "JSON")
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
