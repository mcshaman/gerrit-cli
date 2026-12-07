package cli

import (
	"errors"
	"fmt"

	"github.com/mcshaman/gerrit-cli/internal/completion"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"

	"github.com/spf13/cobra"
)

func newChangeTopicCmd(st *state) *cobra.Command {
	w := &writeCmd{st: st}
	var clearTopic bool
	cmd := &cobra.Command{
		Use:   "topic <number|Change-Id> [topic]",
		Short: "Set or remove a change's topic",
		Example: "  gerrit change topic 12345 progress-bar\n" +
			"  gerrit change topic 12345 --clear",
		Args:              cobra.RangeArgs(1, 2),
		ValidArgsFunction: st.completeFirstArg(completion.Changes),
		RunE: func(cmd *cobra.Command, args []string) error {
			topic := ""
			if len(args) == 2 {
				topic = args[1]
			}
			if (topic == "") != clearTopic {
				return errors.New("give a topic, or --clear to remove it")
			}
			c, ch, err := w.change(cmd, args[0])
			if err != nil {
				return err
			}
			done := fmt.Sprintf("Set the topic of change %s to %q", describe(ch), topic)
			if clearTopic {
				done = fmt.Sprintf("Removed the topic of change %s", describe(ch))
			}
			return w.run(cmd, c, "set the topic of change "+args[0], gerrit.TopicArgs(ch, topic), done)
		},
	}
	cmd.Flags().BoolVar(&clearTopic, "clear", false, "remove the topic")
	w.addDryRunFlag(cmd)
	return cmd
}

// changeAction describes one of the commands that act on a whole change.
type changeAction struct {
	action  gerrit.Action
	use     string
	short   string
	ask     string // the question's verb, e.g. "Abandon"
	done    string // past tense, e.g. "Abandoned"
	confirm bool   // ask first, unless --yes
	message bool   // takes --message
	example string
}

var changeActions = []changeAction{
	{
		gerrit.Abandon, "abandon", "Abandon a change", "Abandon", "Abandoned", true, true,
		"  gerrit change abandon 12345\n" +
			"  gerrit change abandon 12345 -m \"Replaced by 12346\" --yes\n" +
			"  gerrit change abandon 12345 --dry-run",
	},
	{
		gerrit.Restore, "restore", "Restore an abandoned change", "Restore", "Restored", false, true,
		"  gerrit change restore 12345\n" +
			"  gerrit change restore 12345 -m \"Still needed after all\" --dry-run",
	},
	{
		gerrit.Submit, "submit", "Submit a change so it merges", "Submit", "Submitted", true, false,
		"  gerrit change submit 12345\n" +
			"  gerrit change submit 12345 --yes\n" +
			"  gerrit change submit 12345 --dry-run",
	},
}

func newChangeActionCmd(st *state, a changeAction) *cobra.Command {
	w := &writeCmd{st: st}
	r := gerrit.Review{Action: a.action}
	cmd := &cobra.Command{
		Use:               a.use + " <number|Change-Id>",
		Short:             a.short,
		Example:           a.example,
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
			if a.confirm {
				question := fmt.Sprintf("%s change %s in %s (%s)?", a.ask, describe(ch), ch.Project, ch.Branch)
				if err := w.confirm(cmd, question); err != nil {
					return fmt.Errorf("%s change %s: %w", a.use, args[0], err)
				}
			}
			done := fmt.Sprintf("%s change %s", a.done, describe(ch))
			return w.run(cmd, c, a.use+" change "+args[0], gerritArgs, done)
		},
	}
	if a.message {
		cmd.Flags().StringVarP(&r.Message, "message", "m", "", "comment to post on the change")
	}
	if a.confirm {
		w.addYesFlag(cmd)
	}
	w.addDryRunFlag(cmd)
	return cmd
}
