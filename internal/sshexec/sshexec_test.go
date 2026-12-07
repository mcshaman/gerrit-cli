package sshexec_test

import (
	"errors"
	"os"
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
	c := sshexec.Client{Host: "review", Binary: fakeSSH(t, `printf '%s\n' "$@"`)}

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
		Host:   "review",
		Binary: fakeSSH(t, `echo 'Permission denied (publickey).' >&2; exit 255`),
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
	c := sshexec.Client{Host: "review", Binary: fakeSSH(t, "exit 3")}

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
