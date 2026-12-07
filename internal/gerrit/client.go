// Package gerrit is the transport-neutral view of a Gerrit server that commands use.
// Commands depend on Client, never on SSH directly, so tests can use gerrittest.Fake and a
// REST transport can be added later without touching them.
package gerrit

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Client talks to one Gerrit server.
type Client interface {
	// Run runs one Gerrit command and returns its standard output. args are the words
	// after "gerrit", e.g. []string{"ls-projects", "--format", "JSON"}; each is passed as a
	// single argument however many spaces or quotes it holds.
	Run(ctx context.Context, args ...string) ([]byte, error)
	// Branches returns the names of a project's branches, without "refs/heads/". Gerrit's
	// SSH commands can't list branches, so this is separate from Run.
	Branches(ctx context.Context, project string) ([]string, error)
	// CommandLine returns the command Run would run for args, as a user could paste it
	// into a shell. Write commands print it for --dry-run.
	CommandLine(args ...string) string
}

// ServerVersion returns the server's version, e.g. "3.14.6".
func ServerVersion(ctx context.Context, c Client) (string, error) {
	out, err := c.Run(ctx, "version")
	if err != nil {
		return "", fmt.Errorf("get server version: %w", err)
	}
	v := strings.TrimPrefix(strings.TrimSpace(string(out)), "gerrit version ")
	if v == "" {
		return "", errors.New("get server version: the server sent an empty reply")
	}
	return v, nil
}
