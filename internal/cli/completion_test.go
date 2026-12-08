package cli_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mcshaman/gerrit-cli/internal/cli"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const groupsForCompletion = "Release Team\tuuid-r\tPeople who cut releases\tAdmins\tuuid-a\ttrue\n" +
	"Reviewers\tuuid-v\t\tAdmins\tuuid-a\ttrue\n"

// complete runs Cobra's hidden __complete command and returns the offered values.
func (e *env) complete(t *testing.T, args ...string) []string {
	t.Helper()
	res := e.run(t, append([]string{"__complete"}, args...)...)
	if res.err != nil {
		t.Fatalf("__complete %v: %v", args, res.err)
	}
	lines := strings.Split(strings.TrimSpace(res.stdout), "\n")
	// The last line is Cobra's directive, e.g. ":4".
	return lines[:len(lines)-1]
}

func TestCompleteFromServerThenCache(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(groupsForCompletion, "ls-groups", "--verbose")

	want := []string{"Release Team\tPeople who cut releases", "Reviewers"}
	if got := e.complete(t, "group", "members", "--host", "review", "Re"); !slices.Equal(got, want) {
		t.Fatalf("cold completion = %q, want %q", got, want)
	}
	if got := e.complete(t, "group", "members", "--host", "review", "rel"); !slices.Equal(got, want[:1]) {
		t.Fatalf("warm completion = %q, want %q", got, want[:1])
	}
	if n := len(e.fake.Calls()); n != 1 {
		t.Fatalf("server calls = %d, want 1 (the second completion should use the cache)", n)
	}
	if got := e.complete(t, "group", "members", "Release Team", "--host", "review", ""); len(got) != 0 {
		t.Fatalf("second argument completion = %q, want nothing", got)
	}
}

func TestCachedCompletionIsFast(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(groupsForCompletion, "ls-groups", "--verbose")
	e.complete(t, "group", "members", "--host", "review", "")

	start := time.Now()
	got := e.complete(t, "group", "members", "--host", "review", "")
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("cached completion took %v, want under 100ms", elapsed)
	}
	if len(got) != 2 || len(e.fake.Calls()) != 1 {
		t.Fatalf("cached completion = %q with %d server calls, want 2 values and no new call", got, len(e.fake.Calls()))
	}
}

func TestStaleCompletionRefreshesInBackground(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(groupsForCompletion, "ls-groups", "--verbose")
	e.complete(t, "group", "members", "--host", "review", "--user", "alice", "")

	e.now = e.now.Add(25 * time.Hour)
	if got := e.complete(t, "group", "members", "--host", "review", "--user", "alice", ""); len(got) != 2 {
		t.Fatalf("stale completion = %q, want the cached values", got)
	}
	want := [][]string{{"--host", "review", "--port", "29418", "--user", "alice", "cache", "refresh", "groups"}}
	if !slices.EqualFunc(e.refreshes, want, slices.Equal) {
		t.Fatalf("background refreshes = %q, want %q", e.refreshes, want)
	}
}

func TestCompleteFlags(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(`{"tools/cli": {"state": "ACTIVE"}, "web": {"state": "ACTIVE"}}`, "ls-projects", "--format", "JSON").
		Reply(`{"number":101,"subject":"Add a progress bar"}`+"\n",
			"query", "--format=JSON", "--", "status:open", "(owner:self OR reviewer:self)", "limit:100").
		ReplyBranches("tools/cli", "main", "stable").
		ReplyBranches("web", "master")
	h := []string{"--host", "review.example.com"}

	tests := []struct {
		args []string
		want []string
	}{
		{[]string{"change", "list", "--project", "t"}, []string{"tools/cli"}},
		{[]string{"group", "list", "--project", ""}, []string{"tools/cli", "web"}},
		{[]string{"change", "list", "--project", "web", "--branch", ""}, []string{"master"}},
		{[]string{"change", "list", "--owner", ""}, []string{"self\tyou"}}, // people are fetched in the background
		{[]string{"group", "list", "--member", "s"}, []string{"self\tyou"}},
		{[]string{"change", "view", ""}, []string{"101\tAdd a progress bar"}},
		{[]string{"change", "list", "--status", ""}, []string{"open", "merged", "abandoned", "closed", "all"}},
		{[]string{"completion", ""}, []string{"bash", "zsh", "fish"}},
		{[]string{"cache", "refresh", "--project", "w"}, []string{"web"}},
	}
	for _, tt := range tests {
		if got := e.complete(t, append(slices.Clone(h), tt.args...)...); !slices.Equal(got, tt.want) {
			t.Errorf("complete %q = %q, want %q", tt.args, got, tt.want)
		}
	}

	// Branches default to the current repository's project; outside one there are none.
	if got := e.complete(t, "change", "list", "--host", "review.example.com", "--branch", ""); len(got) != 0 {
		t.Errorf("branch completion outside a repo = %q, want nothing", got)
	}
	e.remote = "ssh://review.example.com:29418/tools/cli"
	if got := e.complete(t, "change", "list", "--host", "review.example.com", "--branch", ""); !slices.Equal(got, []string{"main", "stable"}) {
		t.Errorf("branch completion in a repo = %q, want main, stable", got)
	}
}

func TestCompleteProjectPrefix(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(`{"tools/cli": {"state": "ACTIVE"}, "tools/web": {"state": "ACTIVE"}, "web": {"state": "ACTIVE"}}`,
		"ls-projects", "--format", "JSON")
	h := []string{"--host", "review.example.com"}

	// Folders come one level at a time, and the shell adds no space after them.
	res := e.run(t, append(append([]string{"__complete"}, h...), "project", "list", "--prefix", "")...)
	if want := "tools/\nweb\n:6\n"; !strings.HasPrefix(res.stdout, want) {
		t.Fatalf("--prefix completion = %q, want %q", res.stdout, want)
	}
	if got := e.complete(t, append(h, "project", "list", "--prefix", "tools/")...); !slices.Equal(got, []string{"tools/cli", "tools/web"}) {
		t.Fatalf("--prefix tools/ completion = %q", got)
	}
}

func TestCompletePrefetchesRepoBranches(t *testing.T) {
	e := newEnv(t)
	e.remote = "ssh://review.example.com:29418/tools/cli"
	for range 2 {
		e.complete(t, "change", "list", "--host", "review.example.com", "--owner", "")
	}
	want := [][]string{
		{"--host", "review.example.com", "--port", "29418", "cache", "refresh", "branches", "--project", "tools/cli"},
		{"--host", "review.example.com", "--port", "29418", "cache", "refresh", "accounts"},
	}
	if !slices.EqualFunc(e.refreshes, want, slices.Equal) {
		t.Fatalf("background refreshes = %q, want %q", e.refreshes, want)
	}
}

func TestCompleteWithoutHost(t *testing.T) {
	e := newEnv(t)
	if got := e.complete(t, "group", "members", ""); len(got) != 0 {
		t.Fatalf("completion without a host = %q, want nothing", got)
	}
	if got := e.complete(t, "group", "members", "--host", "review", ""); len(got) != 0 {
		t.Fatalf("completion with a failing server = %q, want nothing", got)
	}
}

func TestCompletionScripts(t *testing.T) {
	e := newEnv(t)
	// Each script completes grr, the short name, as well as gerrit.
	for shell, want := range map[string]string{
		"bash": "-F __start_gerrit gerrit grr\n",
		"zsh":  "#compdef gerrit grr\n",
		"fish": "complete -c grr --wraps gerrit\n",
	} {
		res := e.mustRun(t, "", "completion", shell)
		if !strings.Contains(res.stdout, want) {
			t.Errorf("completion %s output lacks %q", shell, want)
		}
	}
	if res := e.run(t, "completion", "powershell"); res.err == nil {
		t.Error("completion powershell error = nil, want an error")
	}
}

func TestCacheRefresh(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(`{"tools/cli": {"state": "ACTIVE"}}`, "ls-projects", "--format", "JSON").
		Reply(groupsForCompletion, "ls-groups", "--verbose").
		Reply(`{"owner":{"username":"alice"}}`+"\n",
			"query", "--format=JSON", "--all-reviewers", "--start", "0", "--", "-age:180d", "limit:500").
		Reply(`{"type":"stats","rowCount":0}`+"\n",
			"query", "--format=JSON", "--", "status:open", "(owner:self OR reviewer:self)", "limit:100").
		ReplyBranches("tools/cli", "main")

	res := e.mustRun(t, "", "cache", "refresh", "--host", "review")
	if want := "projects: 1\ngroups: 2\naccounts: 2\nchanges: 0\n"; res.stdout != want {
		t.Fatalf("cache refresh = %q, want %q", res.stdout, want)
	}
	e.remote = "ssh://review:29418/tools/cli"
	res = e.mustRun(t, "", "cache", "refresh", "branches", "accounts", "--host", "review")
	if want := "branches of tools/cli: 1\naccounts: 2\n"; res.stdout != want {
		t.Fatalf("cache refresh branches accounts = %q, want %q", res.stdout, want)
	}

	// Cached people now complete without a background fetch.
	if got := e.complete(t, "change", "list", "--host", "review", "--owner", "a"); !slices.Equal(got, []string{"alice"}) {
		t.Fatalf("owner completion after refresh = %q, want alice", got)
	}
}

func TestCacheRefreshErrors(t *testing.T) {
	e := newEnv(t)
	for _, args := range [][]string{
		{"cache", "refresh", "people", "--host", "review"},
		{"cache", "refresh", "branches", "--host", "review"},
		{"cache", "refresh", "groups", "--host", "review"},
		{"cache", "refresh"},
	} {
		if res := e.run(t, args...); res.err == nil {
			t.Errorf("%q error = nil", args)
		}
	}
}

func TestCacheClear(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply(groupsForCompletion, "ls-groups", "--verbose")
	e.mustRun(t, "", "cache", "refresh", "groups", "--host", "review")
	res := e.mustRun(t, "", "cache", "clear")
	if res.stdout != "Cleared "+e.cacheDir+"\n" {
		t.Fatalf("cache clear = %q", res.stdout)
	}
	e.complete(t, "group", "members", "--host", "review", "")
	if n := len(e.fake.Calls()); n != 2 {
		t.Fatalf("server calls = %d, want 2 (the cache was cleared)", n)
	}
}

// TestNoFileNameCompletion checks that no argument or flag value falls back to the shell's
// file names, which none of gerrit's commands take: each is either completed or offers
// nothing.
func TestNoFileNameCompletion(t *testing.T) {
	var walk func(*cobra.Command)
	walk = func(cmd *cobra.Command) {
		for _, sub := range cmd.Commands() {
			walk(sub)
		}
		if cmd.Hidden || cmd.Name() == "help" {
			return
		}
		path := strings.Fields(cmd.CommandPath())[1:]
		t.Run(cmd.CommandPath(), func(t *testing.T) {
			if d := completionDirective(t, append(path, "")...); d&cobra.ShellCompDirectiveNoFileComp == 0 {
				t.Errorf("arguments: directive %d offers file names", d)
			}
			check := func(f *pflag.Flag) {
				if f.Value.Type() == "bool" {
					return
				}
				if d := completionDirective(t, append(path, "--"+f.Name, "")...); d&cobra.ShellCompDirectiveNoFileComp == 0 {
					t.Errorf("--%s: directive %d offers file names", f.Name, d)
				}
			}
			cmd.LocalFlags().VisitAll(check)
			cmd.InheritedFlags().VisitAll(check)
		})
	}
	walk(cli.NewRootCmd(cli.DefaultDeps()))
}

// completionDirective runs a completion request and returns Cobra's directive for it.
func completionDirective(t *testing.T, args ...string) cobra.ShellCompDirective {
	t.Helper()
	res := newEnv(t).run(t, append([]string{"__complete"}, args...)...)
	lines := strings.Split(strings.TrimSpace(res.stdout), "\n")
	d, err := strconv.Atoi(strings.TrimPrefix(lines[len(lines)-1], ":"))
	if err != nil {
		t.Fatalf("__complete %q: no directive in %q", args, res.stdout)
	}
	return cobra.ShellCompDirective(d)
}
