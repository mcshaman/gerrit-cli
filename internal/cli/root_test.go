package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mcshaman/gerrit-cli/internal/cli"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/gerrit/gerrittest"
	"github.com/mcshaman/gerrit-cli/internal/gitrepo/gittest"
	"github.com/mcshaman/gerrit-cli/internal/golden"
	"github.com/mcshaman/gerrit-cli/internal/interactive"
)

// env is a sandbox for running the command tree: a fake server, a config file in a temp
// directory, a fake git remote and no GERRIT_* variables from the real environment.
type env struct {
	fake       *gerrittest.Fake
	configPath string
	remote     string // origin URL of the "current repository"; empty means not in a repo
	git        *gittest.Fake
	opened     []string // URLs opened in the browser
	stdin      string
	cacheDir   string
	now        time.Time
	refreshes  [][]string         // background refreshes started, by their arguments
	color      bool               // whether stdout takes colour
	terminal   bool               // whether stdin and stdout are a terminal
	pages      []interactive.Page // what the interactive view showed
	pick       int                // the item picked in the interactive view
	showErr    error              // what the interactive view returns
	rest       []string           // the url, user and token of each REST client made
	// tokenOut and tokenErr answer http_token_command; tokenRuns records each command run.
	tokenOut  string
	tokenErr  error
	tokenRuns []string
}

type result struct {
	stdout, stderr string
	opts           *cli.Options // nil when no client was built
	err            error
}

func newEnv(t *testing.T) *env {
	t.Helper()
	for _, name := range []string{
		"GERRIT_HOST", "GERRIT_PORT", "GERRIT_USER", "GERRIT_SSH_COMMAND",
		"GERRIT_HTTP_URL", "GERRIT_HTTP_USER", "GERRIT_HTTP_TOKEN", "GERRIT_HTTP_TOKEN_COMMAND",
		"GERRIT_INTERACTIVE",
	} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	return &env{
		fake:       gerrittest.New(),
		git:        gittest.New(),
		configPath: filepath.Join(dir, "config.yaml"),
		cacheDir:   filepath.Join(dir, "cache"),
		pick:       interactive.None,
		now:        time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC),
	}
}

func (e *env) writeConfig(t *testing.T, content string) {
	t.Helper()
	if err := os.WriteFile(e.configPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (e *env) run(t *testing.T, args ...string) result {
	t.Helper()
	var res result
	deps := cli.Deps{
		NewClient: func(o cli.Options) gerrit.Client {
			res.opts = &o
			return e.fake
		},
		NewREST: func(url, user, token string) gerrit.REST {
			e.rest = append(e.rest, url, user, token)
			return e.fake
		},
		RunTokenCommand: func(_ context.Context, command string) (string, error) {
			e.tokenRuns = append(e.tokenRuns, command)
			return e.tokenOut, e.tokenErr
		},
		ConfigPath: func() (string, error) { return e.configPath, nil },
		Git:        e.git,
		OpenURL: func(_ context.Context, url string) error {
			e.opened = append(e.opened, url)
			return nil
		},
		Location: time.UTC,
		CacheDir: func() (string, error) { return e.cacheDir, nil },
		Now:      func() time.Time { return e.now },
		StartRefresh: func(args []string) error {
			e.refreshes = append(e.refreshes, args)
			return nil
		},
		// Only the command's stdout takes colour, so output for the interactive view has it
		// only when the terminal it shows on does.
		Color:    func(w io.Writer) bool { _, ok := w.(*bytes.Buffer); return e.color && ok },
		Terminal: func(io.Reader, io.Writer) bool { return e.terminal },
		Show: func(_ context.Context, _ io.Reader, _ io.Writer, page interactive.Page) (int, error) {
			e.pages = append(e.pages, page)
			return e.pick, e.showErr
		},
	}
	if e.remote != "" {
		e.git.Remotes["origin"] = e.remote
	}
	root := cli.NewRootCmd(deps)
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetIn(strings.NewReader(e.stdin))
	res.err = cli.Run(t.Context(), root, args)
	res.stdout, res.stderr = stdout.String(), stderr.String()
	return res
}

// mustRun runs args, fails the test on an error and compares stdout with a golden file.
func (e *env) mustRun(t *testing.T, goldenName string, args ...string) result {
	t.Helper()
	res := e.run(t, args...)
	if res.err != nil {
		t.Fatalf("%s: error = %v (stderr %q)", strings.Join(args, " "), res.err, res.stderr)
	}
	if goldenName != "" {
		golden.Assert(t, goldenName, []byte(res.stdout))
	}
	return res
}

// fixture returns a Gerrit reply recorded from the Docker Gerrit by
// scripts/record_fixtures.sh (testdata/gerrit/name).
func fixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "gerrit", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestVersionClientOnly(t *testing.T) {
	e := newEnv(t)
	res := e.mustRun(t, "", "version", "--client", "--host", "review")
	if !strings.HasPrefix(res.stdout, "gerrit-cli ") || strings.Contains(res.stdout, "server:") {
		t.Fatalf("version --client output = %q, want only the CLI version", res.stdout)
	}
	if len(e.fake.Calls()) != 0 {
		t.Fatalf("version --client contacted the server: %q", e.fake.Calls())
	}
}

func TestVersionClientOnlyIgnoresBadConfig(t *testing.T) {
	e := newEnv(t)
	e.writeConfig(t, "hots: typo\n")
	e.mustRun(t, "", "version", "--client")
}

func TestVersionWithoutHost(t *testing.T) {
	e := newEnv(t)
	res := e.mustRun(t, "", "version")
	if !strings.Contains(res.stdout, "server: not configured") {
		t.Fatalf("version output = %q, want it to say the server is not configured", res.stdout)
	}
}

func TestVersionWithServer(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply("gerrit version 3.14.6\n", "version")
	res := e.mustRun(t, "", "version", "--host", "review", "--user", "alice", "--port", "2222")
	if !strings.Contains(res.stdout, "server: Gerrit 3.14.6 at review\n") {
		t.Fatalf("version output = %q, want the server version", res.stdout)
	}
	if want := (cli.Options{Host: "review", User: "alice", Port: 2222}); *res.opts != want {
		t.Fatalf("client options = %+v, want %+v", *res.opts, want)
	}
}

func TestVersionServerError(t *testing.T) {
	e := newEnv(t)
	e.fake.Fail(errors.New("Permission denied (publickey)"), "version")
	if res := e.run(t, "version", "--host", "review"); res.err == nil {
		t.Fatal("version error = nil, want the server error")
	}
}

func TestSettingsPrecedence(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply("gerrit version 3.14.6", "version")
	e.writeConfig(t, "host: file-host\nport: 2222\nuser: file-user\n")

	res := e.mustRun(t, "", "version")
	if want := (cli.Options{Host: "file-host", User: "file-user", Port: 2222}); *res.opts != want {
		t.Fatalf("config file: options = %+v, want %+v", *res.opts, want)
	}

	t.Setenv("GERRIT_HOST", "env-host")
	t.Setenv("GERRIT_USER", "env-user")
	t.Setenv("GERRIT_PORT", "0")
	res = e.mustRun(t, "", "version")
	if want := (cli.Options{Host: "env-host", User: "env-user", Port: 0}); *res.opts != want {
		t.Fatalf("env should beat the config file: options = %+v, want %+v", *res.opts, want)
	}

	res = e.mustRun(t, "", "version", "--host", "flag-host", "--user", "flag-user", "--port", "29418")
	if want := (cli.Options{Host: "flag-host", User: "flag-user", Port: cli.DefaultPort}); *res.opts != want {
		t.Fatalf("flags should beat env: options = %+v, want %+v", *res.opts, want)
	}
}

func TestBadPortEnvironment(t *testing.T) {
	e := newEnv(t)
	t.Setenv("GERRIT_PORT", "ssh")
	if res := e.run(t, "version"); res.err == nil || !strings.Contains(res.err.Error(), "GERRIT_PORT") {
		t.Fatalf("version error = %v, want one about GERRIT_PORT", res.err)
	}
}

func TestBadConfigFile(t *testing.T) {
	e := newEnv(t)
	e.writeConfig(t, "hots: typo\n")
	res := e.run(t, "project", "list")
	if res.err == nil || !strings.Contains(res.err.Error(), e.configPath) {
		t.Fatalf("project list error = %v, want one naming the config file", res.err)
	}
}

func TestNoHost(t *testing.T) {
	e := newEnv(t)
	res := e.run(t, "project", "list")
	if res.err == nil || !strings.Contains(res.err.Error(), "gerrit config init") {
		t.Fatalf("project list error = %v, want a hint to run gerrit config init", res.err)
	}
}

func TestExecuteExitCodes(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := cli.Execute(t.Context(), []string{"version", "--client"}, &stdout, &stderr); code != 0 {
		t.Fatalf("Execute(version --client) = %d, want 0 (stderr %q)", code, stderr.String())
	}

	stderr.Reset()
	if code := cli.Execute(t.Context(), []string{"no-such-command"}, &stdout, &stderr); code != 1 {
		t.Fatalf("Execute(no-such-command) = %d, want 1", code)
	}
	if !strings.HasPrefix(stderr.String(), "gerrit: ") {
		t.Fatalf("stderr = %q, want a \"gerrit: \" error line", stderr.String())
	}
}

func TestVersionJSON(t *testing.T) {
	e := newEnv(t)
	e.fake.Reply("gerrit version 3.14.6\n", "version")
	res := e.mustRun(t, "", "version", "--json", "--host", "review.example.com")
	var got struct {
		Client struct {
			Version string `json:"version"`
		} `json:"client"`
		Server *struct {
			Host    string `json:"host"`
			Version string `json:"version"`
		} `json:"server"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &got); err != nil {
		t.Fatalf("version --json output %q: %v", res.stdout, err)
	}
	if got.Client.Version == "" || got.Server == nil || *got.Server != (struct {
		Host    string `json:"host"`
		Version string `json:"version"`
	}{"review.example.com", "3.14.6"}) {
		t.Fatalf("version --json = %s, want client and server versions", res.stdout)
	}

	for _, args := range [][]string{{"version", "--json"}, {"version", "--json", "--client", "--host", "review"}} {
		res := e.mustRun(t, "", args...)
		if !strings.Contains(res.stdout, `"server": null`) {
			t.Errorf("%v = %s, want a null server", args, res.stdout)
		}
	}
}

func TestShortcuts(t *testing.T) {
	// Each shortcut is the gerrit change command of the same name.
	e := demoClone(t)
	e.fake.Reply(fixture(t, "change_current.json"), "query", "--format=JSON", "--current-patch-set", "--", "change:1")
	e.fake.Reply(fixture(t, "change_patch_sets.json"), patchSetArgs...)
	for _, args := range [][]string{
		{"push", "--dry-run"},
		{"checkout", "1", "--dry-run"},
		{"review", "1", "-l", "Code-Review=+1", "--dry-run"},
		{"open", "1", "--print"},
	} {
		short := e.mustRun(t, "", append(args, "--host", "review.example.com")...)
		long := e.mustRun(t, "", append(append([]string{"change"}, args...), "--host", "review.example.com")...)
		if short.stdout != long.stdout || short.stdout == "" {
			t.Errorf("gerrit %s printed %q, gerrit change %s %q; want the same", args[0], short.stdout, args[0], long.stdout)
		}
	}

	res := e.mustRun(t, "", "--help")
	for _, want := range []string{"Shortcuts for the change commands you use most:\n", "  checkout    ", "(gerrit change checkout)"} {
		if !strings.Contains(res.stdout, want) {
			t.Errorf("gerrit --help = %q, want %q", res.stdout, want)
		}
	}
	if strings.Contains(res.stdout, "\n  reviewer ") {
		t.Errorf("gerrit --help lists reviewer, which moved to gerrit change reviewer: %q", res.stdout)
	}
}
