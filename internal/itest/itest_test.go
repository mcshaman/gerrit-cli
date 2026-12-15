//go:build integration

// Package itest runs the gerrit command against a real Gerrit in Docker. Run it with
// scripts/itest.sh, which starts that Gerrit, seeds it and points GERRIT_CONFIG at it.
package itest_test

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/cli"
	"github.com/mcshaman/gerrit-cli/internal/completion"
)

func TestMain(m *testing.M) {
	if os.Getenv("GERRIT_ITEST") == "" {
		// Never run against whatever GERRIT_HOST happens to be set: only scripts/itest.sh's
		// throwaway server.
		os.Stderr.WriteString("itest: run these through scripts/itest.sh\n")
		os.Exit(1)
	}
	m.Run()
}

// gerrit runs the CLI with args and returns stdout; it fails the test on an error.
func gerrit(t *testing.T, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cli.Execute(t.Context(), args, &stdout, &stderr); code != 0 {
		t.Fatalf("gerrit %s: exit %d: %s", strings.Join(args, " "), code, stderr.String())
	}
	return stdout.String()
}

func decode[T any](t *testing.T, out string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
	return v
}

func TestVersion(t *testing.T) {
	v := decode[struct {
		Server struct{ Version string } `json:"server"`
	}](t, gerrit(t, "version", "--json"))
	// Any release: scripts/itest_latest.sh runs this against newer images too.
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(v.Server.Version) {
		t.Fatalf("server version = %q, want a release such as 3.14.6", v.Server.Version)
	}
}

func TestProjectList(t *testing.T) {
	projects := decode[[]struct{ Name string }](t, gerrit(t, "project", "list", "--json"))
	names := map[string]bool{}
	for _, p := range projects {
		names[p.Name] = true
	}
	if !names["demo"] || !names["tools/cli"] {
		t.Fatalf("projects = %v, want demo and tools/cli", projects)
	}
}

func TestChangeListAndView(t *testing.T) {
	changes := decode[[]struct {
		Number  int
		Project string
		Subject string
	}](t, gerrit(t, "change", "list", "--all-projects", "--project", "demo", "--json"))
	if len(changes) != 2 {
		t.Fatalf("demo changes = %+v, want 2", changes)
	}
	out := gerrit(t, "change", "view", "1")
	for _, want := range []string{
		"Add a progress bar:\n", "  Status:    Active\n", "  Topic:     progress\n", "  Repo:      demo\n",
		"  Owner:     Administrator [+1]\n",
		// From the REST API, with the dev config's HTTP access token.
		"Submit Requirements:\n  ✗ Code-Review: Administrator [+1]\n",
		"Trigger Votes:\n  Trigger-Build: Administrator [+1]\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("change view 1 = %q, want it to contain %q", out, want)
		}
	}
	if out := gerrit(t, "change", "view", "3"); !strings.Contains(out, "Submit Requirements:\n  ✓ Code-Review: Administrator [+2]\n") {
		t.Errorf("change view 3 = %q, want its Code-Review requirement satisfied", out)
	}
	// Negated terms reach the server, with or without "--".
	gerrit(t, "change", "list", "--all-projects", "--", "-is:wip")
	gerrit(t, "change", "list", "--all-projects", "-is:wip")
}

// change list's status follows the server's submit requirements: change 3 is approved, and
// change 2 has a -1 (testing/seed/gerrit.seed).
func TestChangeListStatus(t *testing.T) {
	out := gerrit(t, "change", "list", "-A", "change:2 OR change:3")
	for _, want := range []string{
		"3  Document the flags\n  status   Ready\n  votes\n    Code-Review  +2\n",
		"2  Fix the login redirect\n  status   Not ready\n  votes\n    Code-Review  -1\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("change list = %q, want it to contain %q", out, want)
		}
	}
	if out := gerrit(t, "change", "list", "-A", "--table", "change:3"); !strings.Contains(out, "3       Ready") {
		t.Errorf("change list --table = %q, want change 3 Ready", out)
	}
}

// Gerrit accepts every search operator completion offers, and each fixed value.
func TestCompletedOperators(t *testing.T) {
	for _, op := range completion.Operators {
		gerrit(t, "change", "list", "-A", "--json", op.Example)
		for _, v := range op.Values {
			gerrit(t, "change", "list", "-A", "--json", op.Name+":"+v.Value)
		}
	}
}

func TestGroups(t *testing.T) {
	if out := gerrit(t, "group", "list", "--member", "alice"); !strings.Contains(out, "Release Team") {
		t.Fatalf("group list --member alice = %q, want Release Team", out)
	}
	if out := gerrit(t, "group", "members", "Release Team"); !strings.Contains(out, "Alice Example") {
		t.Fatalf("group members = %q, want Alice Example", out)
	}
}

func TestCacheRefreshAndBranches(t *testing.T) {
	t.Setenv("GERRIT_CACHE_DIR", t.TempDir())
	out := gerrit(t, "cache", "refresh", "projects", "branches", "--project", "demo")
	if !strings.Contains(out, "branches of demo: 2") {
		t.Fatalf("cache refresh = %q, want 2 demo branches", out)
	}
}
