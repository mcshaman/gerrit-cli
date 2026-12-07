package gerrit

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
)

// Group is one entry from ls-groups --verbose.
type Group struct {
	Name         string `json:"name"`
	UUID         string `json:"uuid"`
	Description  string `json:"description,omitempty"`
	OwnerName    string `json:"ownerName,omitempty"`
	OwnerUUID    string `json:"ownerUuid,omitempty"`
	VisibleToAll bool   `json:"visibleToAll"`
}

// GroupQuery filters ls-groups. Zero values mean "no filter".
type GroupQuery struct {
	Project string
	User    string
	Match   string
	Owned   bool
	Limit   int
}

// ListGroups returns the groups the server lists for q, in the server's order.
func ListGroups(ctx context.Context, c Client, q GroupQuery) ([]Group, error) {
	args := []string{"ls-groups", "--verbose"}
	if q.Project != "" {
		args = append(args, "--project", q.Project)
	}
	if q.User != "" {
		args = append(args, "--user", q.User)
	}
	if q.Match != "" {
		args = append(args, "--match", q.Match)
	}
	if q.Owned {
		args = append(args, "--owned")
	}
	if q.Limit > 0 {
		args = append(args, "--limit", strconv.Itoa(q.Limit))
	}
	out, err := c.Run(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("list groups: %w", err)
	}

	groups := []Group{}
	for _, fields := range tabLines(out) {
		if len(fields) < 6 {
			return nil, fmt.Errorf("list groups: unexpected line with %d columns", len(fields))
		}
		groups = append(groups, Group{
			Name:         fields[0],
			UUID:         fields[1],
			Description:  fields[2],
			OwnerName:    fields[3],
			OwnerUUID:    fields[4],
			VisibleToAll: fields[5] == "true",
		})
	}
	return groups, nil
}

// Member is one account in a group.
type Member struct {
	ID       int    `json:"id"`
	Username string `json:"username,omitempty"`
	Name     string `json:"name,omitempty"`
	Email    string `json:"email,omitempty"`
}

// ListMembers returns the members of a group; with recursive, members of included groups too.
func ListMembers(ctx context.Context, c Client, group string, recursive bool) ([]Member, error) {
	args := []string{"ls-members", group}
	if recursive {
		args = append(args, "--recursive")
	}
	out, err := c.Run(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("list members of %s: %w", group, err)
	}

	members := []Member{}
	for i, fields := range tabLines(out) {
		if i == 0 && len(fields) > 0 && fields[0] == "id" {
			continue // header
		}
		if i == 0 && len(fields) == 1 {
			// Gerrit reports an unknown group on stdout and exits 0.
			return nil, fmt.Errorf("group %q: %w (%s)", group, ErrNotFound, fields[0])
		}
		if len(fields) < 4 {
			return nil, fmt.Errorf("list members of %s: unexpected line with %d columns", group, len(fields))
		}
		id, err := strconv.Atoi(fields[0])
		if err != nil {
			return nil, fmt.Errorf("list members of %s: unexpected account id %q", group, fields[0])
		}
		members = append(members, Member{ID: id, Username: notNA(fields[1]), Name: notNA(fields[2]), Email: notNA(fields[3])})
	}
	return members, nil
}

// tabLines splits output into non-empty lines of tab-separated fields.
func tabLines(out []byte) [][]string {
	var lines [][]string
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		if line := strings.TrimRight(sc.Text(), "\r"); line != "" {
			lines = append(lines, strings.Split(line, "\t"))
		}
	}
	return lines
}

// notNA maps Gerrit's "n/a" placeholder to an empty string.
func notNA(s string) string {
	if s == "n/a" {
		return ""
	}
	return s
}
