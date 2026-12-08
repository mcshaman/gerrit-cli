package cli

import (
	"fmt"
	"strings"

	"github.com/mcshaman/gerrit-cli/internal/completion"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"

	"github.com/spf13/cobra"
)

func newReviewCmd(st *state) *cobra.Command {
	w := &writeCmd{st: st}
	var r gerrit.Review
	cmd := &cobra.Command{
		Use:   "review <number|Change-Id>",
		Short: "Vote on and comment on a change's current patch set",
		Example: "  gerrit change review 12345 --label Code-Review=+2\n" +
			"  gerrit change review 12345 -l Code-Review=-1 -m \"Needs a test\"\n" +
			"  gerrit change review 12345 -l Code-Review=+1 -l Verified=+1 --dry-run",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: st.completeFirstArg(completion.Changes),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, ch, err := w.change(cmd, args[0])
			if err != nil {
				return err
			}
			gerritArgs, err := gerrit.ReviewArgs(ch, r)
			if err != nil {
				return err
			}
			done := fmt.Sprintf("Reviewed change %s, patch set %d", describe(ch), ch.CurrentPatchSet.Number)
			if len(r.Labels) > 0 {
				done += ": " + strings.Join(r.Labels, ", ")
			}
			if w.dryRun {
				return w.run(cmd, c, "review change "+args[0], gerritArgs, done)
			}
			if err := gerrit.RunWrite(cmd.Context(), c, "review change "+args[0], gerritArgs); err != nil {
				return err
			}
			ignored, err := gerrit.IgnoredVotes(cmd.Context(), c, ch, r.Labels)
			if err != nil {
				return err
			}
			if len(ignored) > 0 {
				return fmt.Errorf("review change %s: the server ignored %s: the change has no such label, or you can't vote that",
					args[0], strings.Join(ignored, ", "))
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), done)
			return err
		},
	}
	f := cmd.Flags()
	f.StringArrayVarP(&r.Labels, "label", "l", nil, "vote as Name=value, e.g. Code-Review=+2 (repeatable)")
	f.StringVarP(&r.Message, "message", "m", "", "comment to post on the change")
	w.addDryRunFlag(cmd)
	_ = cmd.RegisterFlagCompletionFunc("label", cobra.FixedCompletions([]string{
		"Code-Review=+2", "Code-Review=+1", "Code-Review=0", "Code-Review=-1", "Code-Review=-2",
		"Verified=+1", "Verified=0", "Verified=-1",
	}, cobra.ShellCompDirectiveNoFileComp))
	return cmd
}

func newReviewerCmd(st *state) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "reviewer",
		Short: "Add or remove a change's reviewers",
		Example: "  gerrit change reviewer add 12345 alice\n" +
			"  gerrit change reviewer remove 12345 bob",
	}
	cmd.AddCommand(newReviewerEditCmd(st, true), newReviewerEditCmd(st, false))
	return cmd
}

// newReviewerEditCmd builds `reviewer add` or, when add is false, `reviewer remove`.
func newReviewerEditCmd(st *state, add bool) *cobra.Command {
	w := &writeCmd{st: st}
	use, short, verb := "remove", "Remove reviewers from a change", "Removed reviewers from"
	example := "  gerrit change reviewer remove 12345 bob\n  gerrit change reviewer remove 12345 bob --dry-run"
	if add {
		use, short, verb = "add", "Add people or groups as reviewers of a change", "Added reviewers to"
		example = "  gerrit change reviewer add 12345 alice bob@example.com\n" +
			"  gerrit change reviewer add 12345 \"Release Team\" --dry-run"
	}
	cmd := &cobra.Command{
		Use:               use + " <number|Change-Id> <reviewer>...",
		Short:             short,
		Example:           example,
		Args:              cobra.MinimumNArgs(2),
		ValidArgsFunction: st.completeChangeThen(completion.Accounts),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, ch, err := w.change(cmd, args[0])
			if err != nil {
				return err
			}
			reviewers := args[1:]
			var toAdd, toRemove []string
			if add {
				toAdd = reviewers
			} else {
				toRemove = reviewers
			}
			gerritArgs, err := gerrit.ReviewersArgs(ch, toAdd, toRemove)
			if err != nil {
				return err
			}
			done := fmt.Sprintf("%s change %s: %s", verb, describe(ch), strings.Join(reviewers, ", "))
			return w.run(cmd, c, use+" reviewers on change "+args[0], gerritArgs, done)
		},
	}
	w.addDryRunFlag(cmd)
	return cmd
}
