package cli_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/cli"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/gerrit/gerrittest"
)

// run executes the command tree against fake and returns stdout and the error. It also
// returns the options the client was built with, so tests can check flag and env handling.
func run(t *testing.T, fake *gerrittest.Fake, args ...string) (string, *cli.Options, error) {
	t.Helper()
	var used *cli.Options
	deps := cli.Deps{NewClient: func(o cli.Options) gerrit.Client {
		used = &o
		return fake
	}}
	root := cli.NewRootCmd(deps)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	err := root.ExecuteContext(t.Context())
	return out.String(), used, err
}

func TestVersionClientOnly(t *testing.T) {
	fake := gerrittest.New()
	out, _, err := run(t, fake, "version", "--client", "--host", "review")
	if err != nil {
		t.Fatalf("version --client error = %v", err)
	}
	if !strings.HasPrefix(out, "gerrit-cli ") || strings.Contains(out, "server:") {
		t.Fatalf("version --client output = %q, want only the CLI version", out)
	}
	if len(fake.Calls()) != 0 {
		t.Fatalf("version --client contacted the server: %q", fake.Calls())
	}
}

func TestVersionWithoutHost(t *testing.T) {
	t.Setenv("GERRIT_HOST", "")
	out, _, err := run(t, gerrittest.New(), "version")
	if err != nil {
		t.Fatalf("version error = %v", err)
	}
	if !strings.Contains(out, "server: not configured") {
		t.Fatalf("version output = %q, want it to say the server is not configured", out)
	}
}

func TestVersionWithServer(t *testing.T) {
	fake := gerrittest.New().Reply("gerrit version 3.14.6\n", "version")
	out, opts, err := run(t, fake, "version", "--host", "review", "--user", "alice", "--port", "2222")
	if err != nil {
		t.Fatalf("version error = %v", err)
	}
	if !strings.Contains(out, "server: Gerrit 3.14.6 at review\n") {
		t.Fatalf("version output = %q, want the server version", out)
	}
	want := cli.Options{Host: "review", User: "alice", Port: 2222}
	if *opts != want {
		t.Fatalf("client options = %+v, want %+v", *opts, want)
	}
}

func TestVersionServerError(t *testing.T) {
	fake := gerrittest.New().Fail(errors.New("Permission denied (publickey)"), "version")
	if _, _, err := run(t, fake, "version", "--host", "review"); err == nil {
		t.Fatal("version error = nil, want the server error")
	}
}

func TestEnvironment(t *testing.T) {
	t.Setenv("GERRIT_HOST", "env-host")
	t.Setenv("GERRIT_USER", "env-user")
	t.Setenv("GERRIT_PORT", "0")
	fake := gerrittest.New().Reply("gerrit version 3.14.6", "version")

	_, opts, err := run(t, fake, "version")
	if err != nil {
		t.Fatalf("version error = %v", err)
	}
	if want := (cli.Options{Host: "env-host", User: "env-user", Port: 0}); *opts != want {
		t.Fatalf("client options = %+v, want %+v", *opts, want)
	}

	_, opts, err = run(t, fake, "version", "--host", "flag-host", "--user", "flag-user", "--port", "29418")
	if err != nil {
		t.Fatalf("version error = %v", err)
	}
	if want := (cli.Options{Host: "flag-host", User: "flag-user", Port: cli.DefaultPort}); *opts != want {
		t.Fatalf("flags should beat env: options = %+v, want %+v", *opts, want)
	}
}

func TestBadPortEnvironment(t *testing.T) {
	t.Setenv("GERRIT_PORT", "ssh")
	if _, _, err := run(t, gerrittest.New(), "version"); err == nil || !strings.Contains(err.Error(), "GERRIT_PORT") {
		t.Fatalf("version error = %v, want one about GERRIT_PORT", err)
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
