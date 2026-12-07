// Package sshexec runs Gerrit commands through the system ssh binary, so the user's
// ~/.ssh/config, agent, keys and known_hosts apply unchanged and the CLI never handles a
// secret itself.
package sshexec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

// ErrNoHost is returned when no Gerrit host has been configured.
var ErrNoHost = errors.New("no Gerrit host configured: pass --host or set GERRIT_HOST")

// Client is a gerrit.Client that runs `ssh <host> gerrit <args…>`.
type Client struct {
	Host string // SSH host or ~/.ssh/config alias
	Port int    // 0 leaves the port to ssh config
	User string // empty leaves the user to ssh config
	// Command replaces "ssh", e.g. "ssh -F ~/.ssh/gerrit_config". It is run by sh, like git's
	// GIT_SSH_COMMAND, so it may hold options and quoted paths.
	Command string
}

// Run implements gerrit.Client.
func (c *Client) Run(ctx context.Context, args ...string) ([]byte, error) {
	if c.Host == "" {
		return nil, ErrNoHost
	}
	// The command and arguments come from the user's own settings; Quote keeps each
	// Gerrit argument a single word on the server.
	name, argv := "ssh", c.Args(args)
	if c.Command != "" {
		// sh runs the user's command with our arguments appended, as "$@".
		name, argv = "sh", append([]string{"-c", c.Command + ` "$@"`, "gerrit-ssh"}, argv...)
	}
	cmd := exec.CommandContext(ctx, name, argv...) //nolint:gosec // see above
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		name := "gerrit"
		if len(args) > 0 {
			name += " " + args[0]
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("%s on %s: %s: %w", name, c.Host, msg, err)
		}
		return nil, fmt.Errorf("%s on %s: %w", name, c.Host, err)
	}
	return stdout.Bytes(), nil
}

// Branches implements gerrit.Client with `git ls-remote --heads`, which reaches Gerrit
// through the same ssh settings.
func (c *Client) Branches(ctx context.Context, project string) ([]string, error) {
	if c.Host == "" {
		return nil, ErrNoHost
	}
	// The URL is one argument after "--", so git can't read it as an option.
	cmd := exec.CommandContext(ctx, "git", "ls-remote", "--heads", "--", c.RepoURL(project)) //nolint:gosec // see comment
	cmd.Env = append(os.Environ(), "GIT_SSH_COMMAND="+c.sshCommand(), "GIT_TERMINAL_PROMPT=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("list branches of %s on %s: %s: %w", project, c.Host, msg, err)
		}
		return nil, fmt.Errorf("list branches of %s on %s: %w", project, c.Host, err)
	}
	return ParseHeads(stdout.Bytes()), nil
}

// RepoURL is the ssh:// URL of a project, e.g. ssh://alice@review.example.com:29418/tools/cli.
func (c *Client) RepoURL(project string) string {
	u := url.URL{Scheme: "ssh", Host: c.Host, Path: "/" + project}
	if c.Port != 0 {
		u.Host = net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	}
	if c.User != "" {
		u.User = url.User(c.User)
	}
	return u.String()
}

// sshCommand is the ssh git runs: the same command and options as Run.
func (c *Client) sshCommand() string {
	command := c.Command
	if command == "" {
		command = "ssh"
	}
	return command + " -o BatchMode=yes -o ConnectTimeout=10"
}

// ParseHeads reads `git ls-remote --heads` output and returns the branch names, sorted.
func ParseHeads(out []byte) []string {
	names := []string{}
	for line := range strings.Lines(string(out)) {
		_, ref, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if name, isHead := strings.CutPrefix(ref, "refs/heads/"); ok && isHead {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// Args returns the ssh arguments that run `gerrit <args…>` on the host.
func (c *Client) Args(gerritArgs []string) []string {
	args := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=10"}
	if c.Port != 0 {
		args = append(args, "-p", strconv.Itoa(c.Port))
	}
	if c.User != "" {
		args = append(args, "-l", c.User)
	}
	args = append(args, "--", c.Host, "gerrit")
	for _, a := range gerritArgs {
		args = append(args, Quote(a))
	}
	return args
}

// CommandLine implements gerrit.Client: the command a user could paste into a shell to run
// `gerrit <args…>` the way Run does, e.g.
//
//	ssh -o BatchMode=yes -o ConnectTimeout=10 -p 29418 -- review.example.com "gerrit review --message 'Looks good' 12,3"
func (c *Client) CommandLine(args ...string) string {
	all := c.Args(args)
	// Args ends with the host, "gerrit" and the Gerrit arguments; ssh joins those
	// arguments with spaces, so they're shown as one word.
	local := all[:len(all)-len(args)-1]
	remote := strings.Join(all[len(local):], " ")
	command := c.Command
	if command == "" {
		command = "ssh"
	}
	words := []string{command}
	for _, a := range local {
		words = append(words, shellQuote(a))
	}
	return strings.Join(append(words, shellQuote(remote)), " ")
}

// shellQuote makes s a single word for a POSIX shell, preferring double quotes when they
// need no escapes because they read better around Gerrit's single-quoted words.
func shellQuote(s string) string {
	if s != "" && strings.IndexFunc(s, unsafe) < 0 {
		return s
	}
	if !strings.ContainsAny(s, "\"$`\\!") {
		return `"` + s + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Quote makes s a single word for Gerrit's SSH command parser, which splits on spaces and
// understands POSIX single quotes. Words made only of safe characters are left as they are.
func Quote(s string) string {
	if s != "" && strings.IndexFunc(s, unsafe) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func unsafe(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return false
	case strings.ContainsRune("-_./:=@,+%", r):
		return false
	}
	return true
}
