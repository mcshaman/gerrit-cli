package gerrit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Project is one entry from ls-projects.
type Project struct {
	Name        string `json:"name"`
	State       string `json:"state"`
	Description string `json:"description,omitempty"`
}

// ProjectQuery filters ls-projects. Zero values mean "no filter".
type ProjectQuery struct {
	Prefix       string
	Match        string
	Limit        int
	Descriptions bool
}

// ListProjects returns the matching projects sorted by name, and whether the server has
// more beyond the limit.
func ListProjects(ctx context.Context, c Client, q ProjectQuery) (projects []Project, more bool, err error) {
	args := []string{"ls-projects", "--format", "JSON"}
	if q.Prefix != "" {
		args = append(args, "--prefix", q.Prefix)
	}
	if q.Match != "" {
		args = append(args, "--match", q.Match)
	}
	if q.Limit > 0 {
		args = append(args, "--limit", strconv.Itoa(q.Limit))
	}
	if q.Descriptions {
		args = append(args, "--description")
	}
	out, err := c.Run(ctx, args...)
	if err != nil {
		return nil, false, fmt.Errorf("list projects: %w", err)
	}
	if len(bytes.TrimSpace(out)) == 0 {
		return []Project{}, false, nil
	}

	var raw map[string]struct {
		State        string `json:"state"`
		Description  string `json:"description"`
		MoreProjects bool   `json:"_more_projects"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, false, fmt.Errorf("list projects: unexpected reply: %w", err)
	}
	projects = make([]Project, 0, len(raw))
	for name, p := range raw {
		projects = append(projects, Project{Name: name, State: p.State, Description: p.Description})
		more = more || p.MoreProjects
	}
	slices.SortFunc(projects, func(a, b Project) int { return strings.Compare(a.Name, b.Name) })
	return projects, more, nil
}
