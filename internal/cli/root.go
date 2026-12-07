// Package cli defines the gerrit command tree. Commands stay thin: they parse flags, call
// into other internal packages and print the result.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/sshexec"

	"github.com/spf13/cobra"
)

// DefaultPort is Gerrit's standard SSH port.
const DefaultPort = 29418

// Options are the connection settings shared by every command.
type Options struct {
	Host string
	Port int
	User string
}

// Deps holds what commands need from the outside world, so tests can replace it.
type Deps struct {
	NewClient func(Options) gerrit.Client
}

// DefaultDeps connects to Gerrit through the system ssh binary.
func DefaultDeps() Deps {
	return Deps{
		NewClient: func(o Options) gerrit.Client {
			return &sshexec.Client{Host: o.Host, Port: o.Port, User: o.User}
		},
	}
}

// Execute runs the CLI with args (without the program name) and returns the exit code.
func Execute(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	root := NewRootCmd(DefaultDeps())
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if err := root.ExecuteContext(ctx); err != nil {
		fmt.Fprintf(stderr, "gerrit: %v\n", err)
		return 1
	}
	return 0
}

// NewRootCmd builds the full command tree.
func NewRootCmd(deps Deps) *cobra.Command {
	opts := &Options{}
	root := &cobra.Command{
		Use:   "gerrit",
		Short: "Work with Gerrit code review from the command line",
		Long: "gerrit wraps Gerrit's SSH commands in friendly subcommands.\n\n" +
			"It connects with your own ssh setup (keys, agent, ~/.ssh/config), so anything\n" +
			"that works with `ssh -p 29418 <host> gerrit …` works here.",
		SilenceUsage:      true,
		SilenceErrors:     true,
		DisableAutoGenTag: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			return applyEnv(cmd, opts)
		},
	}

	f := root.PersistentFlags()
	f.StringVar(&opts.Host, "host", "", "Gerrit SSH host or ~/.ssh/config alias (env GERRIT_HOST)")
	f.IntVar(&opts.Port, "port", DefaultPort, "Gerrit SSH port; 0 leaves it to your ssh config (env GERRIT_PORT)")
	f.StringVar(&opts.User, "user", "", "Gerrit user name; empty leaves it to your ssh config (env GERRIT_USER)")

	root.AddCommand(newVersionCmd(opts, deps))
	return root
}

// applyEnv fills options from GERRIT_* environment variables where no flag was given.
// Defaults stay out of the flag definitions so help text and generated docs never depend
// on the environment they were produced in.
func applyEnv(cmd *cobra.Command, opts *Options) error {
	flags := cmd.Flags()
	if v, ok := os.LookupEnv("GERRIT_HOST"); ok && !flags.Changed("host") {
		opts.Host = v
	}
	if v, ok := os.LookupEnv("GERRIT_USER"); ok && !flags.Changed("user") {
		opts.User = v
	}
	if v, ok := os.LookupEnv("GERRIT_PORT"); ok && !flags.Changed("port") {
		port, err := strconv.Atoi(v)
		if err != nil || port < 0 || port > 65535 {
			return fmt.Errorf("GERRIT_PORT=%q is not a port number", v)
		}
		opts.Port = port
	}
	return nil
}
