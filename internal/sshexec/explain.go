package sshexec

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// problem is a recognised ssh failure: what went wrong, in plain words, and what to do.
type problem struct {
	what string
	todo string
}

// sshFailure is an error from ssh itself (not from the Gerrit command) that we recognised.
// Its message says what happened and what to do next, then shows ssh's own words.
type sshFailure struct {
	action string // e.g. "gerrit version on review.example.com"
	problem
	raw string // what ssh printed
	err error
}

func (f *sshFailure) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s.\n  %s", f.action, f.what, f.todo)
	if f.raw != "" {
		fmt.Fprintf(&b, "\n  (ssh said: %s)", f.raw)
	}
	return b.String()
}

func (f *sshFailure) Unwrap() error { return f.err }

// failure wraps a failed ssh or git run: a recognised ssh problem becomes an sshFailure,
// anything else keeps the message the command printed. ssh exits with 255 for its own
// failures, so from ssh only those are matched; git doesn't pass that on, so viaGit
// matches on the message alone.
func (c *Client) failure(action, stderr string, err error, viaGit bool) error {
	msg := strings.TrimSpace(stderr)
	if p, ok := c.explain(msg, err, viaGit || exitCode(err) == 255); ok {
		return &sshFailure{action: action, problem: p, raw: lastLine(msg), err: err}
	}
	if msg != "" {
		return fmt.Errorf("%s: %s: %w", action, msg, err)
	}
	return fmt.Errorf("%s: %w", action, err)
}

// explain recognises the ssh failures people commonly run into. fromSSH says the message
// may be ssh's own, rather than the Gerrit command's.
func (c *Client) explain(stderr string, err error, fromSSH bool) (problem, bool) {
	if c.Command == "" && errors.Is(err, exec.ErrNotFound) {
		return problem{
			"ssh isn't installed, or isn't on your PATH",
			"Install the OpenSSH client, or point ssh_command (GERRIT_SSH_COMMAND) at your ssh.",
		}, true
	}
	if c.Command != "" && exitCode(err) == 127 {
		return problem{
			fmt.Sprintf("the ssh command %q couldn't be run", c.Command),
			"Check ssh_command in your config file, or GERRIT_SSH_COMMAND (gerrit config show).",
		}, true
	}
	if !fromSSH {
		return problem{}, false
	}
	lower := strings.ToLower(stderr)
	has := func(phrases ...string) bool {
		for _, p := range phrases {
			if strings.Contains(lower, p) {
				return true
			}
		}
		return false
	}
	switch {
	case has("remote host identification has changed"):
		return problem{
			"the server's host key has changed since you last connected",
			"Ask your Gerrit admins whether they expected that. Only if they did, remove the old key " +
				"with `" + c.forgetHostKey() + "` and connect once by hand: `" + c.connectByHand() + "`.",
		}, true
	case has("host key verification failed"):
		return problem{
			"this server's host key isn't in your known_hosts yet, and gerrit never asks",
			"Connect once by hand, check the key and accept it: `" + c.connectByHand() + "`.",
		}, true
	case has("too many authentication failures"):
		return problem{
			"your ssh agent offered too many keys and the server gave up",
			"Name the right key for this host in ~/.ssh/config: IdentityFile <your key> and IdentitiesOnly yes.",
		}, true
	case has("permission denied"):
		return problem{
			"the server didn't accept your SSH key" + c.asUser(),
			"Check that your public key is added in Gerrit (Settings > SSH Keys), that ssh can use it " +
				"without asking for a passphrase (ssh-add -l lists your agent's keys), and that the user " +
				"name is right (--user, GERRIT_USER or User in ~/.ssh/config).",
		}, true
	case has("could not resolve hostname", "name or service not known", "temporary failure in name resolution"):
		return problem{
			fmt.Sprintf("the host %q wasn't found", c.Host),
			"Check the host name (gerrit config show lists where it came from), and your network or VPN.",
		}, true
	case has("connection refused"):
		return problem{
			"nothing accepted the connection" + c.onPort(),
			"Check the port (--port, GERRIT_PORT or the config file; Gerrit's SSH port is usually 29418) " +
				"and that the server is up.",
		}, true
	case has("timed out", "no route to host", "network is unreachable"):
		return problem{
			fmt.Sprintf("couldn't reach %s", c.Host),
			"Check your network connection, VPN and firewall.",
		}, true
	case has("kex_exchange_identification", "connection closed by", "connection reset by"):
		return problem{
			"the server closed the connection before logging in" + c.onPort(),
			"That is often the wrong port, one that isn't Gerrit's SSH port (usually 29418); check --port.",
		}, true
	case strings.TrimSpace(stderr) == "" && exitCode(err) == 255:
		return problem{
			"ssh failed without saying why (your ssh config may set LogLevel QUIET or ERROR)",
			"Run it by hand with -v to see what happens: `" + c.connectByHand("-v") + "`.",
		}, true
	}
	return problem{}, false
}

// connectByHand is the ssh command that connects the way Run does, but may ask questions.
func (c *Client) connectByHand(options ...string) string {
	command := c.command()
	words := append([]string{command}, options...)
	if c.Port != 0 {
		words = append(words, "-p", strconv.Itoa(c.Port))
	}
	if c.User != "" {
		words = append(words, "-l", shellQuote(c.User))
	}
	return strings.Join(append(words, shellQuote(c.Host), "gerrit", "version"), " ")
}

// forgetHostKey is the ssh-keygen command that removes the host's key from known_hosts.
func (c *Client) forgetHostKey() string {
	name := c.Host
	if c.Port != 0 && c.Port != 22 {
		name = "[" + c.Host + "]:" + strconv.Itoa(c.Port)
	}
	return "ssh-keygen -R " + shellQuote(name)
}

func (c *Client) asUser() string {
	if c.User == "" {
		return ""
	}
	return " for user " + c.User
}

func (c *Client) onPort() string {
	if c.Port == 0 {
		return " on the port your ssh config gives"
	}
	return " on port " + strconv.Itoa(c.Port)
}

func exitCode(err error) int {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	return 0
}

// lastLine is the last non-empty line of s: ssh's error, after any warnings before it.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		// git adds its own lines after ssh's error.
		if line != "" && !strings.HasPrefix(line, "fatal: Could not read from remote repository") &&
			!strings.HasPrefix(line, "Please make sure you have the correct access rights") &&
			!strings.HasPrefix(line, "and the repository exists") {
			return line
		}
	}
	return ""
}
