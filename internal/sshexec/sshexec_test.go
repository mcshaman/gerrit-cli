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

func TestRunExplainsSSHErrors(t *testing.T) {
	tests := []struct {
		name   string
		stderr string
		want   []string
	}{
		{
			name:   "key not accepted",
			stderr: "alice@review.example.com: Permission denied (publickey).",
			want:   []string{"didn't accept your SSH key for user alice", "Settings > SSH Keys", "ssh-add -l"},
		},
		{
			name:   "too many keys",
			stderr: "Received disconnect from 192.0.2.1 port 29418:2: Too many authentication failures",
			want:   []string{"offered too many keys", "IdentitiesOnly yes"},
		},
		{
			name:   "unknown host key",
			stderr: "No ED25519 host key is known for [review.example.com]:29418 and you have requested strict checking.\nHost key verification failed.",
			want:   []string{"isn't in your known_hosts yet", "`ssh -p 29418 -l alice review.example.com gerrit version`"},
		},
		{
			name: "changed host key",
			stderr: "@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@\n" +
				"@    WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!     @\n" +
				"Host key verification failed.",
			want: []string{"host key has changed", "Ask your Gerrit admins", "`ssh-keygen -R \"[review.example.com]:29418\"`"},
		},
		{
			name:   "unknown host",
			stderr: "ssh: Could not resolve hostname review.example.com: Name or service not known",
			want:   []string{`the host "review.example.com" wasn't found`, "gerrit config show"},
		},
		{
			name:   "refused",
			stderr: "ssh: connect to host review.example.com port 29418: Connection refused",
			want:   []string{"nothing accepted the connection on port 29418", "usually 29418"},
		},
		{
			name:   "timed out",
			stderr: "ssh: connect to host review.example.com port 29418: Connection timed out",
			want:   []string{"couldn't reach review.example.com", "VPN"},
		},
		{
			name:   "wrong port",
			stderr: "kex_exchange_identification: Connection closed by remote host\nConnection closed by 192.0.2.1 port 29418",
			want:   []string{"closed the connection before logging in on port 29418", "wrong port"},
		},
		{
			name:   "silent",
			stderr: "",
			want:   []string{"failed without saying why", "`ssh -v -p 29418 -l alice review.example.com gerrit version`"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			script := fakeSSH(t, `printf '%b\n' "$MESSAGE" >&2; exit 255`)
			if tt.stderr == "" {
				script = fakeSSH(t, "exit 255")
			}
			t.Setenv("MESSAGE", tt.stderr)
			c := sshexec.Client{Host: "review.example.com", Port: 29418, User: "alice"}
			// Run as if it were ssh: the hints then name plain ssh.
			_, err := runAs(t, c, script)
			if err == nil {
				t.Fatal("Run() error = nil, want an error")
			}
			msg := err.Error()
			if !strings.HasPrefix(msg, "gerrit version on review.example.com: ") {
				t.Errorf("error = %q, want it to start with what was attempted", msg)
			}
			for _, want := range tt.want {
				if !strings.Contains(msg, want) {
					t.Errorf("error = %q, want it to contain %q", msg, want)
				}
			}
			if lines := strings.Split(tt.stderr, "\n"); tt.stderr != "" && !strings.Contains(msg, "(ssh said: "+lines[len(lines)-1]+")") {
				t.Errorf("error = %q, want ssh's last line quoted", msg)
			}
		})
	}
}

// runAs runs `gerrit version` through c, with script standing in for ssh on PATH.
func runAs(t *testing.T, c sshexec.Client, script string) ([]byte, error) {
	t.Helper()
	dir := filepath.Dir(script)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return c.Run(t.Context(), "version")
}

func TestRunKeepsGerritErrors(t *testing.T) {
	// Gerrit's own errors exit 1; even when they mention a permission, they aren't ssh's.
	c := sshexec.Client{Host: "review", Command: fakeSSH(t, `echo 'fatal: Permission denied: not a member of Release Team' >&2; exit 1`)}
	_, err := c.Run(t.Context(), "ls-members", "Release Team")
	want := "gerrit ls-members on review: fatal: Permission denied: not a member of Release Team: exit status 1"
	if err == nil || err.Error() != want {
		t.Fatalf("Run() error = %v, want %q", err, want)
	}
}

func TestRunWithBrokenCommand(t *testing.T) {
	c := sshexec.Client{Host: "review", Command: "no-such-ssh-binary -F x"}
	_, err := c.Run(t.Context(), "version")
	if err == nil || !strings.Contains(err.Error(), `the ssh command "no-such-ssh-binary -F x" couldn't be run`) {
		t.Fatalf("Run() error = %v, want it to blame the ssh command", err)
	}
}

func TestRunWithoutSSH(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	c := sshexec.Client{Host: "review"}
	_, err := c.Run(t.Context(), "version")
	if err == nil || !strings.Contains(err.Error(), "ssh isn't installed") {
		t.Fatalf("Run() error = %v, want it to say ssh is missing", err)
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
