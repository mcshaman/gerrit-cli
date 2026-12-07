package gerrit_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/gerrit/gerrittest"
)

func TestListProjects(t *testing.T) {
	fake := gerrittest.New().Reply(`{
		"tools/zeta": {"id": "tools%2Fzeta", "state": "ACTIVE"},
		"alpha": {"id": "alpha", "state": "READ_ONLY", "description": "First project", "_more_projects": true}
	}`, "ls-projects", "--format", "JSON", "--prefix", "a", "--match", "l", "--limit", "2", "--description")

	got, more, err := gerrit.ListProjects(t.Context(), fake, gerrit.ProjectQuery{Prefix: "a", Match: "l", Limit: 2, Descriptions: true})
	if err != nil {
		t.Fatalf("ListProjects() error = %v", err)
	}
	want := []gerrit.Project{
		{Name: "alpha", State: "READ_ONLY", Description: "First project"},
		{Name: "tools/zeta", State: "ACTIVE"},
	}
	if !reflect.DeepEqual(got, want) || !more {
		t.Fatalf("ListProjects() = %+v, %v; want %+v, true", got, more, want)
	}
}

func TestListProjectsEmptyAndErrors(t *testing.T) {
	got, more, err := gerrit.ListProjects(t.Context(), gerrittest.New().Reply("\n", "ls-projects", "--format", "JSON"), gerrit.ProjectQuery{})
	if err != nil || len(got) != 0 || more {
		t.Fatalf("ListProjects(empty) = %v, %v, %v", got, more, err)
	}
	if _, _, err := gerrit.ListProjects(t.Context(), gerrittest.New().Reply("nope", "ls-projects", "--format", "JSON"), gerrit.ProjectQuery{}); err == nil {
		t.Fatal("ListProjects(bad JSON) error = nil")
	}
	failing := gerrittest.New().Fail(errors.New("down"), "ls-projects", "--format", "JSON")
	if _, _, err := gerrit.ListProjects(t.Context(), failing, gerrit.ProjectQuery{}); err == nil {
		t.Fatal("ListProjects(transport error) error = nil")
	}
}
