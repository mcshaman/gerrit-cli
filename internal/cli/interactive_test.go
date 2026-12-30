package cli_test

import (
	"errors"
	"strings"
	"testing"
)

func (e *env) replyProjects(t *testing.T) {
	t.Helper()
	e.fake.Reply(fixture(t, "projects.json"), "ls-projects", "--format", "JSON")
}

func TestInteractiveShowsListsOnATerminal(t *testing.T) {
	e := newEnv(t)
	e.replyProjects(t)
	plain := e.mustRun(t, "", "project", "list", "--host", "review")
	if len(e.pages) != 0 || plain.stdout == "" {
		t.Fatalf("without a terminal: %d views, stdout %q, want the output printed", len(e.pages), plain.stdout)
	}
	e.terminal = true
	res := e.mustRun(t, "", "project", "list", "--host", "review")
	if len(e.pages) != 1 || e.pages[0].Text != plain.stdout || len(e.pages[0].Items) != 0 || res.stdout != "" {
		t.Fatalf("on a terminal: views %+v, stdout %q, want the output in one view", e.pages, res.stdout)
	}
}

func TestInteractiveSettings(t *testing.T) {
	tests := []struct {
		name   string
		config string
		env    string
		args   []string
		want   bool
		source string
	}{
		{"default", "", "", nil, true, "default"},
		{"config", "interactive: false\n", "", nil, false, "config file"},
		{"env beats config", "interactive: false\n", "true", nil, true, "env GERRIT_INTERACTIVE"},
		{"env", "", "false", nil, false, "env GERRIT_INTERACTIVE"},
		{"-i beats env", "", "0", []string{"-i"}, true, "env GERRIT_INTERACTIVE"},
		{"-I", "", "", []string{"-I"}, false, "default"},
		{"--no-interactive beats config", "interactive: true\n", "", []string{"--no-interactive"}, false, "config file"},
		{"--json", "", "", []string{"--json", "--interactive"}, false, "default"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.terminal = true
			e.writeConfig(t, tt.config)
			if tt.env != "" {
				t.Setenv("GERRIT_INTERACTIVE", tt.env)
			}
			e.replyProjects(t)
			res := e.mustRun(t, "", append([]string{"project", "list", "--host", "review"}, tt.args...)...)
			if got := len(e.pages) == 1; got != tt.want || got == (res.stdout != "") {
				t.Fatalf("interactive = %v, stdout %q, want %v", got, res.stdout, tt.want)
			}
			for line := range strings.Lines(e.mustRun(t, "", "config", "show").stdout) {
				if strings.HasPrefix(line, "interactive ") && !strings.HasSuffix(line, "  "+tt.source+"\n") {
					t.Fatalf("config show = %q, want the source %q", line, tt.source)
				}
			}
		})
	}
}

func TestInteractiveBadSettings(t *testing.T) {
	e := newEnv(t)
	res := e.run(t, "project", "list", "-i", "-I", "--host", "review")
	if res.err == nil || !strings.Contains(res.err.Error(), "--interactive and --no-interactive") {
		t.Fatalf("error = %v, want one about the two flags", res.err)
	}
	t.Setenv("GERRIT_INTERACTIVE", "maybe")
	if res := e.run(t, "config", "show"); res.err == nil || !strings.Contains(res.err.Error(), "GERRIT_INTERACTIVE") {
		t.Fatalf("error = %v, want one about GERRIT_INTERACTIVE", res.err)
	}
}

func TestInteractiveKeepsColour(t *testing.T) {
	e := newEnv(t)
	e.terminal, e.color = true, true
	e.replyList(t, "status:open", "limit:25")
	e.mustRun(t, "", "change", "list", "--host", "review.example.com")
	if len(e.pages) != 1 || !strings.Contains(e.pages[0].Text, "\x1b[32m") {
		t.Fatalf("views = %+v, want one in colour", e.pages)
	}
}

func TestInteractiveErrors(t *testing.T) {
	// A command that fails shows its error without a view in the way.
	e := newEnv(t)
	e.terminal = true
	e.fake.Fail(errors.New("connection refused"), "ls-projects", "--format", "JSON")
	if res := e.run(t, "project", "list", "--host", "review"); res.err == nil || len(e.pages) != 0 {
		t.Fatalf("error = %v, views = %+v, want the error and no view", res.err, e.pages)
	}
	e = newEnv(t)
	e.terminal, e.showErr = true, errors.New("no such terminal")
	e.replyProjects(t)
	if res := e.run(t, "project", "list", "--host", "review"); !errors.Is(res.err, e.showErr) {
		t.Fatalf("error = %v, want the view's", res.err)
	}
}
