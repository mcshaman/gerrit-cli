package completion_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/mcshaman/gerrit-cli/internal/cache"
	"github.com/mcshaman/gerrit-cli/internal/completion"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/gerrit/gerrittest"
)

var t0 = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

const projectsJSON = `{"tools/cli": {"state": "ACTIVE", "description": "Command-line helpers\nSecond line"}, "web": {"state": "ACTIVE"}}`

type refresh struct {
	kind    completion.Kind
	project string
}

func newSource(t *testing.T, fake *gerrittest.Fake, now *time.Time) (completion.Source, *[]refresh) {
	t.Helper()
	var refreshes []refresh
	return completion.Source{
		Store:   cache.Store{Dir: t.TempDir()},
		Client:  func() (gerrit.Client, error) { return fake, nil },
		Refresh: func(k completion.Kind, p string) { refreshes = append(refreshes, refresh{k, p}) },
		Now:     func() time.Time { return *now },
	}, &refreshes
}

func TestFetch(t *testing.T) {
	fake := gerrittest.New().
		Reply(projectsJSON, "ls-projects", "--format", "JSON").
		Reply("Release Team\tuuid-r\tPeople who cut releases\tAdmins\tuuid-a\ttrue\n", "ls-groups", "--verbose").
		Reply(`{"owner":{"name":"Alice Example","username":"alice"}}`+"\n",
			"query", "--format=JSON", "--all-reviewers", "--start", "0", "--", "-age:180d", "limit:500").
		Reply(`{"number":101,"subject":"Add a progress bar"}`+"\n",
			"query", "--format=JSON", "--", "status:open", "(owner:self OR reviewer:self)", "limit:100").
		ReplyBranches("tools/cli", "main", "stable")

	tests := []struct {
		kind    completion.Kind
		project string
		want    []completion.Item
	}{
		{completion.Projects, "", []completion.Item{{"tools/cli", ""}, {"web", ""}}},
		{completion.Groups, "", []completion.Item{{"Release Team", "People who cut releases"}}},
		{completion.Accounts, "", []completion.Item{{"self", "you"}, {"alice", "Alice Example"}}},
		{completion.Changes, "", []completion.Item{{"101", "Add a progress bar"}}},
		{completion.Branches, "tools/cli", []completion.Item{{"main", ""}, {"stable", ""}}},
	}
	for _, tt := range tests {
		t.Run(string(tt.kind), func(t *testing.T) {
			got, err := completion.Fetch(t.Context(), fake, tt.kind, tt.project)
			if err != nil {
				t.Fatalf("Fetch() error = %v", err)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("Fetch() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestFetchErrors(t *testing.T) {
	fake := gerrittest.New()
	for _, kind := range []completion.Kind{completion.Projects, completion.Groups, completion.Accounts, completion.Changes, "nope"} {
		if _, err := completion.Fetch(t.Context(), fake, kind, ""); err == nil {
			t.Errorf("Fetch(%s) error = nil", kind)
		}
	}
	for _, project := range []string{"", "other"} {
		if _, err := completion.Fetch(t.Context(), fake, completion.Branches, project); err == nil {
			t.Errorf("Fetch(branches, %q) error = nil", project)
		}
	}
}

func TestItemsCaching(t *testing.T) {
	now := t0
	fake := gerrittest.New().Reply(projectsJSON, "ls-projects", "--format", "JSON")
	src, refreshes := newSource(t, fake, &now)

	// Missing: fetched and saved.
	if got, err := src.Items(t.Context(), completion.Projects, ""); err != nil || len(got) != 2 {
		t.Fatalf("Items(cold) = %v, %v", got, err)
	}
	// Fresh: from the cache only.
	now = t0.Add(23 * time.Hour)
	if got, err := src.Items(t.Context(), completion.Projects, ""); err != nil || len(got) != 2 {
		t.Fatalf("Items(fresh) = %v, %v", got, err)
	}
	if n := len(fake.Calls()); n != 1 {
		t.Fatalf("server calls = %d, want 1", n)
	}
	// Stale: still answered from the cache, with one background refresh however often asked.
	now = t0.Add(25 * time.Hour)
	for range 3 {
		if got, err := src.Items(t.Context(), completion.Projects, ""); err != nil || len(got) != 2 {
			t.Fatalf("Items(stale) = %v, %v", got, err)
		}
	}
	if want := []refresh{{completion.Projects, ""}}; !slices.Equal(*refreshes, want) {
		t.Fatalf("refreshes = %v, want %v", *refreshes, want)
	}
	if n := len(fake.Calls()); n != 1 {
		t.Fatalf("server calls = %d, want still 1", n)
	}
}

func TestItemsAccountsMissDoesNotBlock(t *testing.T) {
	now := t0
	fake := gerrittest.New()
	src, refreshes := newSource(t, fake, &now)
	got, err := src.Items(t.Context(), completion.Accounts, "")
	if err != nil || !slices.Equal(got, []completion.Item{{"self", "you"}}) {
		t.Fatalf("Items(accounts, cold) = %v, %v; want only self", got, err)
	}
	if len(fake.Calls()) != 0 || len(*refreshes) != 1 {
		t.Fatalf("calls %v, refreshes %v; want no calls and one refresh", fake.Calls(), *refreshes)
	}
}

func TestItemsErrors(t *testing.T) {
	now := t0
	src, _ := newSource(t, gerrittest.New(), &now)
	if _, err := src.Items(t.Context(), completion.Groups, ""); err == nil {
		t.Fatal("Items() with a failing server: error = nil")
	}
	src.Client = func() (gerrit.Client, error) { return nil, errors.New("no host") }
	if _, err := src.Items(t.Context(), completion.Groups, ""); err == nil {
		t.Fatal("Items() without a client: error = nil")
	}
}

func TestMatches(t *testing.T) {
	items := []completion.Item{{"alice", "Alice Example"}, {"Alan", ""}, {"bob", ""}}
	if got := completion.Matches(items, "al"); !slices.Equal(got, []string{"alice\tAlice Example", "Alan"}) {
		t.Fatalf("Matches(al) = %q", got)
	}
	if got := completion.Matches(items, ""); len(got) != 3 {
		t.Fatalf("Matches(\"\") = %q, want all", got)
	}
}

func TestParseKindAndKey(t *testing.T) {
	for _, k := range completion.Kinds {
		if got, err := completion.ParseKind(string(k)); err != nil || got != k {
			t.Errorf("ParseKind(%s) = %v, %v", k, got, err)
		}
	}
	if _, err := completion.ParseKind("people"); err == nil {
		t.Error("ParseKind(people) error = nil")
	}
	if got := completion.Key(completion.Branches, "tools/cli"); got != "branches/tools/cli" {
		t.Errorf("Key(branches) = %q", got)
	}
	if completion.Changes.TTL() >= completion.Projects.TTL() {
		t.Error("changes should expire sooner than projects")
	}
}

func TestPathMatches(t *testing.T) {
	items := []completion.Item{
		{"tools/cli", "The CLI"}, {"tools/web/app", ""}, {"tools", "Top level"}, {"Web", "Site"}, {"demo", ""},
	}
	tests := []struct {
		prefix  string
		want    []string
		folders bool
	}{
		{"", []string{"tools/", "tools\tTop level", "Web\tSite", "demo"}, true},
		{"tools/", []string{"tools/cli\tThe CLI", "tools/web/"}, true},
		{"tools/w", []string{"tools/web/"}, true},
		{"tools/web/", []string{"tools/web/app"}, false},
		{"w", []string{"Web\tSite"}, false},
		{"nothing", nil, false},
	}
	for _, tt := range tests {
		got, folders := completion.PathMatches(items, tt.prefix)
		if !slices.Equal(got, tt.want) || folders != tt.folders {
			t.Errorf("PathMatches(%q) = %q, %v; want %q, %v", tt.prefix, got, folders, tt.want, tt.folders)
		}
	}
}

func TestPrefetch(t *testing.T) {
	now := t0
	fake := gerrittest.New().Reply(projectsJSON, "ls-projects", "--format", "JSON")
	src, refreshes := newSource(t, fake, &now)

	// Not cached: one background fetch, however often asked.
	src.Prefetch(completion.Branches, "demo")
	src.Prefetch(completion.Branches, "demo")
	if want := []refresh{{completion.Branches, "demo"}}; !slices.Equal(*refreshes, want) {
		t.Fatalf("refreshes = %v, want %v", *refreshes, want)
	}
	// Cached, even if stale: nothing to do; using the values refreshes them.
	if _, err := src.Items(t.Context(), completion.Projects, ""); err != nil {
		t.Fatal(err)
	}
	now = t0.Add(48 * time.Hour)
	src.Prefetch(completion.Projects, "")
	if len(*refreshes) != 1 || len(fake.Calls()) != 1 {
		t.Fatalf("refreshes %v, calls %v; want no more of either", *refreshes, fake.Calls())
	}
}
