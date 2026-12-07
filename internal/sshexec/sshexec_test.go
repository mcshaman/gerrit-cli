package sshexec_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/sshexec"
)

func TestQuote(t *testing.T) {
	tests := []struct{ in, want string }{
		{"ls-projects", "ls-projects"},
		{"--format=JSON", "--format=JSON"},
		{"status:open", "status:open"},
		{"user@example.com", "user@example.com"},
		{"", "''"},
		{"a b", "'a b'"},
		{`message:"two words"`, `'message:"two words"'`},
		{"it's", `'it'\''s'`},
		{"$(rm -rf /)", "'$(rm -rf /)'"},
	}
	for _, tt := range tests {
		if got := sshexec.Quote(tt.in); got != tt.want {
			t.Errorf("Quote(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestArgs(t *testing.T) {
	tests := []struct {
		name   string
		client sshexec.Client
		want   []string
	}{
		{
			name:   "port and user",
			client: sshexec.Client{Host: "review.example.com", Port: 29418, User: "alice"},
			want: []string{
				"-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-p", "29418", "-l", "alice",
				"--", "review.example.com", "gerrit", "query", "'owner:alice status:open'",
			},
		},
		{
			name:   "ssh config decides port and user",
			client: sshexec.Client{Host: "review"},
			want: []string{
				"-o", "BatchMode=yes", "-o", "ConnectTimeout=10",
				"--", "review", "gerrit", "query", "'owner:alice status:open'",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.client.Args([]string{"query", "owner:alice status:open"})
			if !slices.Equal(got, tt.want) {
				t.Fatalf("Args() = %q, want %q", got, tt.want)
			}
		})
	}
}

// fakeSSH writes a shell script standing in for ssh and returns its path.
func fakeSSH(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ssh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRun(t *testing.T) {
	c := sshexec.Client{Host: "review", Command: fakeSSH(t, `printf '%s\n' "$@"`)}

	out, err := c.Run(t.Context(), "version")
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	want := strings.Join(c.Args([]string{"version"}), "\n") + "\n"
	if string(out) != want {
		t.Fatalf("Run() output = %q, want %q", out, want)
	}
}

func TestRunReportsSSHErrors(t *testing.T) {
	c := sshexec.Client{
		Host:    "review",
		Command: fakeSSH(t, `echo 'Permission denied (publickey).' >&2; exit 255`),
	}

	_, err := c.Run(t.Context(), "version")
	if err == nil {
		t.Fatal("Run() error = nil, want an error")
	}
	for _, want := range []string{"gerrit version", "review", "Permission denied (publickey)."} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Run() error = %q, want it to contain %q", err, want)
		}
	}
}

func TestRunWithoutStderr(t *testing.T) {
	c := sshexec.Client{Host: "review", Command: fakeSSH(t, "exit 3")}

	if _, err := c.Run(t.Context(), "version"); err == nil || !strings.Contains(err.Error(), "exit status 3") {
		t.Fatalf("Run() error = %v, want one mentioning exit status 3", err)
	}
}

func TestRunWithoutHost(t *testing.T) {
	var c sshexec.Client
	if _, err := c.Run(t.Context(), "version"); !errors.Is(err, sshexec.ErrNoHost) {
		t.Fatalf("Run() error = %v, want %v", err, sshexec.ErrNoHost)
	}
}

func TestRepoURL(t *testing.T) {
	tests := []struct {
		client sshexec.Client
		want   string
	}{
		{sshexec.Client{Host: "review.example.com", Port: 29418, User: "alice"}, "ssh://alice@review.example.com:29418/tools/cli"},
		{sshexec.Client{Host: "review"}, "ssh://review/tools/cli"},
	}
	for _, tt := range tests {
		if got := tt.client.RepoURL("tools/cli"); got != tt.want {
			t.Errorf("RepoURL() = %q, want %q", got, tt.want)
		}
	}
}

func TestParseHeads(t *testing.T) {
	out := "abc\trefs/heads/stable\nabd\trefs/heads/main\nabe\trefs/tags/v1\n\n"
	if got := sshexec.ParseHeads([]byte(out)); !slices.Equal(got, []string{"main", "stable"}) {
		t.Fatalf("ParseHeads() = %q, want [main stable]", got)
	}
}

// TestBranches runs the real git ls-remote with an "ssh" that serves a local bare repository.
func TestBranches(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "tools", "cli")
	for _, args := range [][]string{
		{"init", "-q", "--bare", "-b", "main", repo},
		// An identity of its own: CI machines have none configured.
		{"-C", repo, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false",
			"commit-tree", "-m", "x", "4b825dc642cb6eb9a060e54bf8d69288fbee4904"},
	} {
		out, err := exec.CommandContext(t.Context(), "git", args...).Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		if args[0] == "-C" {
			commit := strings.TrimSpace(string(out))
			for _, b := range []string{"main", "release/1"} {
				if err := exec.CommandContext(t.Context(), "git", "-C", repo, "update-ref", "refs/heads/"+b, commit).Run(); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	// git runs: ssh [options] host "git-upload-pack '/tools/cli'". Serve it from root.
	ssh := fakeSSH(t, `for last; do :; done; eval "$(printf '%s' "$last" | sed "s|'/|'`+root+`/|")"`)
	c := sshexec.Client{Host: "review", Port: 29418, Command: ssh}

	got, err := c.Branches(t.Context(), "tools/cli")
	if err != nil {
		t.Fatalf("Branches() error = %v", err)
	}
	if !slices.Equal(got, []string{"main", "release/1"}) {
		t.Fatalf("Branches() = %q, want [main release/1]", got)
	}

	if _, err := c.Branches(t.Context(), "missing"); err == nil {
		t.Fatal("Branches(missing) error = nil")
	}
	var none sshexec.Client
	if _, err := none.Branches(t.Context(), "x"); !errors.Is(err, sshexec.ErrNoHost) {
		t.Fatalf("Branches() without host = %v, want %v", err, sshexec.ErrNoHost)
	}
}

func TestRunWithCommandOptions(t *testing.T) {
	// The command is run by sh, so it can carry options and quoted paths.
	script := fakeSSH(t, `printf '%s\n' "$@"`)
	c := sshexec.Client{Host: "review", Command: sshexec.Quote(script) + " -F '/tmp/my config'"}
	out, err := c.Run(t.Context(), "version")
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	want := strings.Join(append([]string{"-F", "/tmp/my config"}, c.Args([]string{"version"})...), "\n") + "\n"
	if string(out) != want {
		t.Fatalf("Run() output = %q, want %q", out, want)
	}
}

func TestCommandLine(t *testing.T) {
	c := sshexec.Client{Host: "review.example.com", Port: 29418, User: "alice"}
	got := c.CommandLine("review", "--message", "Looks good", "12,3")
	want := `ssh -o BatchMode=yes -o ConnectTimeout=10 -p 29418 -l alice -- review.example.com "gerrit review --message 'Looks good' 12,3"`
	if got != want {
		t.Fatalf("CommandLine() = %s\nwant              %s", got, want)
	}

	c = sshexec.Client{Host: "review", Command: "ssh -F ~/.ssh/gerrit_config"}
	got = c.CommandLine("set-topic", "12")
	want = `ssh -F ~/.ssh/gerrit_config -o BatchMode=yes -o ConnectTimeout=10 -- review "gerrit set-topic 12"`
	if got != want {
		t.Fatalf("CommandLine() with Command = %s\nwant                           %s", got, want)
	}
}

// TestCommandLineRuns checks that the printed command, pasted into a shell, sends ssh the
// same remote command as Run, whatever the arguments hold.
func TestCommandLineRuns(t *testing.T) {
	// NUL-separated, so arguments holding newlines survive.
	script := fakeSSH(t, `printf '%s\0' "$@"`)
	c := sshexec.Client{Host: "review", Command: sshexec.Quote(script)}
	for _, message := range []string{
		"Looks good",
		`it's "done" for $HOME and \n, isn't it!`,
		"two\nlines",
		"",
	} {
		args := []string{"review", "--message", message, "12,3"}
		ran, err := c.Run(t.Context(), args...)
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		pasted, err := exec.CommandContext(t.Context(), "sh", "-c", c.CommandLine(args...)).Output()
		if err != nil {
			t.Fatalf("sh -c CommandLine() error = %v", err)
		}
		// ssh joins the words after the host with spaces into one remote command.
		want := strings.Join(afterHost(ran), " ")
		if got := afterHost(pasted); len(got) != 1 || got[0] != want {
			t.Errorf("message %q: pasted command sends %q, Run sends %q", message, got, want)
		}
	}
}

// afterHost returns the NUL-separated ssh arguments that follow the host "review".
func afterHost(out []byte) []string {
	words := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	return words[slices.Index(words, "review")+1:]
}
