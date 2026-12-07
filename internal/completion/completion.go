// Package completion supplies the values shell completion offers: projects, groups,
// accounts, branches and changes. Values come from the on-disk cache; a stale entry is
// still used while a background refresh replaces it, and a missing one is fetched once.
package completion

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mcshaman/gerrit-cli/internal/cache"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"
)

// Kind is a type of value to complete.
type Kind string

// The kinds of values completion offers.
const (
	Projects Kind = "projects"
	Groups   Kind = "groups"
	Accounts Kind = "accounts"
	Branches Kind = "branches" // per project
	Changes  Kind = "changes"  // your open changes and those you review
)

// Kinds lists every kind, in the order `gerrit cache refresh` updates them.
var Kinds = []Kind{Projects, Groups, Accounts, Changes, Branches}

// ParseKind checks that s names a kind.
func ParseKind(s string) (Kind, error) {
	for _, k := range Kinds {
		if string(k) == s {
			return k, nil
		}
	}
	return "", fmt.Errorf("unknown cache kind %q: use projects, groups, accounts, changes or branches", s)
}

// TTL is how long cached values count as fresh.
func (k Kind) TTL() time.Duration {
	if k == Changes {
		return 5 * time.Minute
	}
	return 24 * time.Hour
}

// How far back RecentAccounts looks for people.
const (
	accountDays       = 180
	accountMaxChanges = 1000
	changeLimit       = 100
)

var selfItem = Item{Value: "self", Description: "you"}

// Item is one completion value with an optional description shown beside it.
type Item struct {
	Value       string `json:"value"`
	Description string `json:"description,omitempty"`
}

// Fetch gets the values of kind from the server. project is used only for Branches.
func Fetch(ctx context.Context, c gerrit.Client, kind Kind, project string) ([]Item, error) {
	switch kind {
	case Projects:
		// No descriptions: with hundreds of projects they turn the shell's list into
		// pages of text, and zsh is slow to lay them out.
		projects, _, err := gerrit.ListProjects(ctx, c, gerrit.ProjectQuery{})
		if err != nil {
			return nil, err
		}
		items := make([]Item, len(projects))
		for i, p := range projects {
			items[i] = Item{Value: p.Name}
		}
		return items, nil
	case Groups:
		groups, err := gerrit.ListGroups(ctx, c, gerrit.GroupQuery{})
		if err != nil {
			return nil, err
		}
		items := make([]Item, len(groups))
		for i, g := range groups {
			items[i] = Item{Value: g.Name, Description: firstLine(g.Description)}
		}
		return items, nil
	case Accounts:
		accounts, err := gerrit.RecentAccounts(ctx, c, accountDays, accountMaxChanges)
		if err != nil {
			return nil, err
		}
		items := []Item{selfItem}
		for _, a := range accounts {
			items = append(items, Item{Value: a.Key(), Description: a.Name})
		}
		return items, nil
	case Changes:
		changes, err := gerrit.QueryChanges(ctx, c,
			[]string{"status:open", "(owner:self OR reviewer:self)", "limit:" + strconv.Itoa(changeLimit)}, false)
		if err != nil {
			return nil, err
		}
		items := make([]Item, len(changes))
		for i, ch := range changes {
			items[i] = Item{Value: strconv.Itoa(ch.Number), Description: ch.Subject}
		}
		return items, nil
	case Branches:
		if project == "" {
			return nil, errors.New("list branches: no project given")
		}
		names, err := c.Branches(ctx, project)
		if err != nil {
			return nil, err
		}
		items := make([]Item, len(names))
		for i, n := range names {
			items[i] = Item{Value: n}
		}
		return items, nil
	default:
		return nil, fmt.Errorf("unknown cache kind %q", kind)
	}
}

// Source answers completion requests from the cache for one server.
type Source struct {
	Store  cache.Store
	Client func() (gerrit.Client, error)
	// Refresh starts a background refresh of kind (and project, for branches). It must not
	// wait for the refresh to finish.
	Refresh func(kind Kind, project string)
	Now     func() time.Time
}

// refreshClaim stops a burst of tab presses from starting a refresh each.
const refreshClaim = time.Minute

// Items returns the values of kind. A missing entry is fetched now and saved; a stale one
// is returned as it is while Refresh updates it.
func (s Source) Items(ctx context.Context, kind Kind, project string) ([]Item, error) {
	var items []Item
	key := Key(kind, project)
	now := s.Now()
	if fetched, ok := s.Store.Load(key, &items); ok {
		if now.Sub(fetched) > kind.TTL() && s.Store.Claim(key, now, refreshClaim) {
			s.Refresh(kind, project)
		}
		return items, nil
	}
	if kind == Accounts {
		// Fetching people takes seconds: don't hold up the shell. Offer "self" until the
		// background fetch has filled the cache.
		if s.Store.Claim(key, now, refreshClaim) {
			s.Refresh(kind, project)
		}
		return []Item{selfItem}, nil
	}
	c, err := s.Client()
	if err != nil {
		return nil, err
	}
	return s.Update(ctx, c, kind, project)
}

// Prefetch starts a background fetch of kind's values when none are cached yet, so a later
// completion of them needn't wait for the server.
func (s Source) Prefetch(kind Kind, project string) {
	key := Key(kind, project)
	var items []Item
	if _, ok := s.Store.Load(key, &items); ok {
		return
	}
	if s.Store.Claim(key, s.Now(), refreshClaim) {
		s.Refresh(kind, project)
	}
}

// Update fetches the values of kind from the server and saves them.
func (s Source) Update(ctx context.Context, c gerrit.Client, kind Kind, project string) ([]Item, error) {
	items, err := Fetch(ctx, c, kind, project)
	if err != nil {
		return nil, err
	}
	if err := s.Store.Save(Key(kind, project), items, s.Now()); err != nil {
		return nil, err
	}
	return items, nil
}

// Key is the cache entry name for kind, e.g. "projects" or "branches/tools/cli".
func Key(kind Kind, project string) string {
	if kind == Branches {
		return string(kind) + "/" + project
	}
	return string(kind)
}

// Matches returns the items whose value starts with prefix (ignoring case), formatted for
// Cobra as "value\tdescription".
func Matches(items []Item, prefix string) []string {
	var out []string
	lower := strings.ToLower(prefix)
	for _, it := range items {
		if !strings.HasPrefix(strings.ToLower(it.Value), lower) {
			continue
		}
		if it.Description != "" {
			out = append(out, it.Value+"\t"+it.Description)
		} else {
			out = append(out, it.Value)
		}
	}
	return out
}

// PathMatches is Matches for names with folders, such as projects: past what has been typed,
// each name is offered only up to its next slash, so hundreds of names fold into a few
// folders to pick from. folders reports whether any value offered ends at a slash; the shell
// shouldn't add a space after those.
func PathMatches(items []Item, prefix string) (out []string, folders bool) {
	lower := strings.ToLower(prefix)
	seen := map[string]bool{}
	for _, it := range items {
		if len(it.Value) < len(prefix) || !strings.HasPrefix(strings.ToLower(it.Value), lower) {
			continue
		}
		value := it.Value
		if i := strings.Index(value[len(prefix):], "/"); i >= 0 {
			value = value[:len(prefix)+i+1]
			folders = true
		} else if it.Description != "" {
			value += "\t" + it.Description
		}
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out, folders
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}
