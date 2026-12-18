// Package pager runs a command's output through the user's pager, as git does.
package pager

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// Default is the pager used when neither the user's settings nor $PAGER name one.
const Default = "less"

// Off reports whether command turns paging off: an empty command or cat, as with git.
func Off(command string) bool {
	command = strings.TrimSpace(command)
	return command == "" || command == "cat"
}

// Env is environ with git's defaults for less and lv added where the user hasn't set them:
// LESS=FRX quits when the output fits on one screen, keeps colour and leaves the output on
// the screen; LV=-c keeps colour.
func Env(environ []string) []string {
	env := environ
	for _, def := range []string{"LESS=FRX", "LV=-c"} {
		name, _, _ := strings.Cut(def, "=")
		if !hasVar(environ, name) {
			env = append(env, def)
		}
	}
	return env
}

func hasVar(environ []string, name string) bool {
	for _, kv := range environ {
		if strings.HasPrefix(kv, name+"=") {
			return true
		}
	}
	return false
}

// Process is a running pager. What is written to it is paged; Close waits for the user to
// quit the pager.
type Process struct {
	command string
	cmd     *exec.Cmd
	in      io.WriteCloser
	gone    bool // the pager has quit, so further output is dropped
}

// Start runs command with sh, so it can hold options, with its output going to out and its
// errors to errOut.
func Start(command string, out, errOut io.Writer) (*Process, error) {
	cmd := exec.Command("sh", "-c", command) //nolint:gosec // the user's own pager
	cmd.Stdout, cmd.Stderr = out, errOut
	cmd.Env = Env(os.Environ())
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("start pager %q: %w", command, err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start pager %q: %w (use --no-pager, or set pager to cat)", command, err)
	}
	return &Process{command: command, cmd: cmd, in: in}, nil
}

// Write sends p to the pager. Once the user has quit the pager the rest of the output is
// dropped without an error, so the command finishes quietly.
func (p *Process) Write(b []byte) (int, error) {
	if p.gone {
		return len(b), nil
	}
	n, err := p.in.Write(b)
	if errors.Is(err, syscall.EPIPE) {
		p.gone = true
		return len(b), nil
	}
	return n, err
}

// Close ends the output and waits for the pager to quit.
func (p *Process) Close() error {
	_ = p.in.Close() // the pager may have quit already; Wait reports how it ended
	if err := p.cmd.Wait(); err != nil {
		return fmt.Errorf("pager %q: %w (use --no-pager, or set pager to cat)", p.command, err)
	}
	return nil
}
