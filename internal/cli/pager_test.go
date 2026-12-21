package cli_test

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

// fakePager shows what it was given between markers naming the pager, once closed.
type fakePager struct {
	command string
	out     io.Writer
	text    strings.Builder
}

func (p *fakePager) Write(b []byte) (int, error) { return p.text.Write(b) }

func (p *fakePager) Close() error {
	_, err := fmt.Fprintf(p.out, "<%s>\n%s</%s>\n", p.command, p.text.String(), p.command)
	return err
}

func (e *env) replyProjects(t *testing.T) {
	t.Helper()
	e.fake.Reply(fixture(t, "projects.json"), "ls-projects", "--format", "JSON")
}

func TestPagerPagesListsOnATerminal(t *testing.T) {
	e := newEnv(t)
	e.terminal = true
	e.replyProjects(t)
	res := e.mustRun(t, "", "project", "list", "--host", "review")
	if !strings.HasPrefix(res.stdout, "<less>\n") || !strings.HasSuffix(res.stdout, "</less>\n") {
		t.Fatalf("project list stdout = %q, want it all through less", res.stdout)
	}
}

func TestPagerNotWithoutATerminal(t *testing.T) {
	e := newEnv(t)
	e.replyProjects(t)
	res := e.mustRun(t, "", "project", "list", "--host", "review", "--pager")
	if len(e.pagers) != 0 || strings.Contains(res.stdout, "<less>") {
		t.Fatalf("pagers started = %q, want none when stdout isn't a terminal", e.pagers)
	}
}

func TestPagerFlags(t *testing.T) {
	tests := []struct {
		args []string
		want []string
	}{
		{[]string{"project", "list", "--no-pager"}, nil},
		{[]string{"--no-pager", "project", "list"}, nil},
		{[]string{"version", "--client"}, nil},
		{[]string{"version", "--client", "--pager"}, []string{"less"}},
		{[]string{"--pager", "project", "list"}, []string{"less"}},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			e := newEnv(t)
			e.terminal = true
			e.replyProjects(t)
			e.mustRun(t, "", append(tt.args, "--host", "review")...)
			if !slices.Equal(e.pagers, tt.want) {
				t.Fatalf("pagers started = %q, want %q", e.pagers, tt.want)
			}
		})
	}
}

func TestPagerFlagsTogether(t *testing.T) {
	e := newEnv(t)
	e.terminal = true
	res := e.run(t, "version", "--client", "--pager", "--no-pager")
	if res.err == nil || !strings.Contains(res.err.Error(), "--pager and --no-pager") {
		t.Fatalf("error = %v, want one about the two flags", res.err)
	}
}

func TestPagerSettings(t *testing.T) {
	tests := []struct {
		name   string
		config string
		env    map[string]string
		want   []string
		source string
	}{
		{"default", "", nil, []string{"less"}, "default"},
		{"PAGER", "", map[string]string{"PAGER": "most"}, []string{"most"}, "env PAGER"},
		{"config beats PAGER", "pager: less -S\n", map[string]string{"PAGER": "most"}, []string{"less -S"}, "config file"},
		{"GERRIT_PAGER beats config", "pager: less -S\n", map[string]string{"GERRIT_PAGER": "lv"}, []string{"lv"}, "env GERRIT_PAGER"},
		{"config cat", "pager: cat\n", nil, nil, "config file"},
		{"config empty", "pager: \"\"\n", map[string]string{"PAGER": "most"}, nil, "config file"},
		{"GERRIT_PAGER empty", "pager: less\n", map[string]string{"GERRIT_PAGER": ""}, nil, "env GERRIT_PAGER"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.terminal = true
			e.writeConfig(t, tt.config)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			e.replyProjects(t)
			e.mustRun(t, "", "project", "list", "--host", "review")
			if !slices.Equal(e.pagers, tt.want) {
				t.Fatalf("pagers started = %q, want %q", e.pagers, tt.want)
			}
			res := e.mustRun(t, "", "config", "show")
			if !strings.Contains(res.stdout, tt.source+"\n") {
				t.Fatalf("config show = %q, want the pager's source %q", res.stdout, tt.source)
			}
		})
	}
}

func TestConfigShowPagerOff(t *testing.T) {
	e := newEnv(t)
	e.writeConfig(t, "pager: cat\n")
	if res := e.mustRun(t, "", "config", "show"); !strings.Contains(res.stdout, "cat (no paging)") {
		t.Fatalf("config show = %q, want it to say cat turns paging off", res.stdout)
	}
	t.Setenv("GERRIT_PAGER", "")
	if res := e.mustRun(t, "", "config", "show"); !strings.Contains(res.stdout, "(empty: no paging)") {
		t.Fatalf("config show = %q, want it to say an empty pager turns paging off", res.stdout)
	}
}

func TestPagerKeepsColour(t *testing.T) {
	e := newEnv(t)
	e.terminal, e.color = true, true
	e.replyList(t, "status:open", "limit:25")
	res := e.mustRun(t, "", "change", "list", "--host", "review.example.com")
	if !strings.HasPrefix(res.stdout, "<less>\n") || !strings.Contains(res.stdout, "\x1b[32m") {
		t.Fatalf("change list stdout = %q, want paged output in colour", res.stdout)
	}
}

func TestPagerNotBeforeOutput(t *testing.T) {
	// A command that fails before printing anything shows its error without a pager, and
	// one that prints nothing starts none.
	e := newEnv(t)
	e.terminal = true
	e.fake.Fail(errors.New("connection refused"), "ls-projects", "--format", "JSON")
	if res := e.run(t, "project", "list", "--host", "review"); res.err == nil || len(e.pagers) != 0 {
		t.Fatalf("error = %v, pagers started = %q, want the error and no pager", res.err, e.pagers)
	}
}

func TestPagerStartError(t *testing.T) {
	e := newEnv(t)
	e.terminal = true
	e.pagerErr = errors.New("start pager \"lesss\": not found")
	res := e.run(t, "version", "--client", "--pager")
	if res.err == nil || !strings.Contains(res.err.Error(), "lesss") {
		t.Fatalf("error = %v, want the pager's", res.err)
	}
}
