package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/mcshaman/gerrit-cli/internal/completion"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"

	"github.com/spf13/cobra"
)

// writeCmd is what every write command shares: the client, the change it works on and
// whether to only print the command.
type writeCmd struct {
	st     *state
	dryRun bool
	yes    bool
}

func (w *writeCmd) addDryRunFlag(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&w.dryRun, "dry-run", false, "print the ssh command instead of running it")
}

func (w *writeCmd) addYesFlag(cmd *cobra.Command) {
	cmd.Flags().BoolVarP(&w.yes, "yes", "y", false, "don't ask for confirmation")
}

// change connects and looks up the change the command works on.
func (w *writeCmd) change(cmd *cobra.Command, id string) (gerrit.Client, gerrit.Change, error) {
	c, err := w.st.client()
	if err != nil {
		return nil, gerrit.Change{}, err
	}
	ch, err := gerrit.ResolveChange(cmd.Context(), c, id)
	if err != nil {
		return nil, gerrit.Change{}, err
	}
	return c, ch, nil
}

// run runs a write command and prints done, or with --dry-run only prints the command.
func (w *writeCmd) run(cmd *cobra.Command, c gerrit.Client, what string, args []string, done string) error {
	out := cmd.OutOrStdout()
	if w.dryRun {
		_, err := fmt.Fprintln(out, c.CommandLine(args...))
		return err
	}
	if err := gerrit.RunWrite(cmd.Context(), c, what, args); err != nil {
		return err
	}
	_, err := fmt.Fprintln(out, done)
	return err
}

// confirm asks question on stderr and reads the answer from stdin. It returns an error
// unless the answer is yes; --yes and --dry-run skip the question.
func (w *writeCmd) confirm(cmd *cobra.Command, question string) error {
	if w.yes || w.dryRun {
		return nil
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "%s [y/N] ", question)
	answer, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read the answer: %w", err)
	}
	if answer == "" {
		fmt.Fprint(cmd.ErrOrStderr(), "\n")
		return errors.New("no answer: run it in a terminal, or pass --yes")
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return nil
	}
	return errors.New("cancelled")
}

// describe names a change for prompts and results, e.g. `12 "Add a progress bar"`.
func describe(ch gerrit.Change) string {
	return fmt.Sprintf("%d %q", ch.Number, ch.Subject)
}

// completeChangeThen completes a change for the first argument and kind for the rest.
func (st *state) completeChangeThen(kind completion.Kind) cobra.CompletionFunc {
	changes := st.complete(completion.Changes, nil)
	rest := st.complete(kind, nil)
	return func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return changes(cmd, args, toComplete)
		}
		return rest(cmd, args, toComplete)
	}
}
