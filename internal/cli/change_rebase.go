package cli

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/mcshaman/gerrit-cli/internal/completion"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"

	"github.com/spf13/cobra"
)

func newChangeRebaseCmd(st *state) *cobra.Command {
	w := &writeCmd{st: st}
	var chain bool
	cmd := &cobra.Command{
		Use:   "rebase [<number|Change-Id>]",
		Short: "Rebase a change, or its whole chain, onto the latest commit of its branch",
		Long: "Rebases the change on the server, as the Rebase button in the web UI does: its\n" +
			"current patch set goes on top of the latest commit of its target branch (or of\n" +
			"the change it depends on), as a new patch set. Gerrit refuses when that would\n" +
			"conflict, and it says how to rebase it locally.\n" +
			"Your clone isn't changed: `gerrit checkout` fetches the new patch set.\n\n" +
			"--chain is the web UI's \"Rebase all ancestors\": it rebases every open change this\n" +
			"one is built on too, from the bottom of the chain up, whoever owns them. Changes\n" +
			"built on this one stay as they are, so name the top one to rebase a whole chain.\n" +
			"When one of them conflicts, the ones below it stay rebased; with an HTTP access\n" +
			"token (see `gerrit --help`), Gerrit rebases all of them or none.\n\n" +
			"Without a change, it rebases the one HEAD belongs to (the Change-Id in its\n" +
			"commit message).",
		Example: "  gerrit change rebase\n" +
			"  gerrit change rebase 12345\n" +
			"  gerrit change rebase 12345 --chain\n" +
			"  gerrit change rebase 12345 --dry-run",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: st.completeFirstArg(completion.Changes),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := st.client()
			if err != nil {
				return err
			}
			if chain {
				return w.rebaseChain(cmd, c, args)
			}
			ch, _, err := st.changeFromArgs(cmd, c, args, gerrit.ResolveChange)
			if err != nil {
				return err
			}
			if _, err := w.rebase(cmd, c, ch); err != nil {
				return rebaseFailed(ch, err)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&chain, "chain", false, "also rebase every open change it is built on")
	cmd.Flags().BoolVar(&w.dryRun, "dry-run", false, "print the ssh or curl commands instead of running them")
	return cmd
}

// rebase rebases ch over SSH and prints how it went, or with --dry-run only prints the
// command. It reports whether ch got a new patch set.
func (w *writeCmd) rebase(cmd *cobra.Command, c gerrit.Client, ch gerrit.Change) (bool, error) {
	args, err := gerrit.ReviewArgs(ch, gerrit.Review{Action: gerrit.Rebase})
	if err != nil {
		return false, err
	}
	out := cmd.OutOrStdout()
	if w.dryRun {
		_, err := fmt.Fprintln(out, c.CommandLine(args...))
		return false, err
	}
	if err := gerrit.RunWrite(cmd.Context(), c, "rebase change "+strconv.Itoa(ch.Number), args); err != nil {
		if upToDate(err) {
			return false, printUpToDate(out, ch)
		}
		return false, err
	}
	// Name the new patch set; the rebase itself worked even if this lookup doesn't.
	patchSet := 0
	if after, err := gerrit.ResolveChange(cmd.Context(), c, strconv.Itoa(ch.Number)); err == nil &&
		after.CurrentPatchSet != nil {
		patchSet = after.CurrentPatchSet.Number
	}
	return true, printRebased(out, ch, patchSet)
}

// rebaseChain rebases the change args name and every open change it is built on.
func (w *writeCmd) rebaseChain(cmd *cobra.Command, c gerrit.Client, args []string) error {
	ctx := cmd.Context()
	ch, _, err := w.st.changeFromArgs(cmd, c, args, gerrit.GetChangeWithDependencies)
	if err != nil {
		return err
	}
	if !ch.Open {
		return fmt.Errorf("change %d is %s: only an open change can be rebased", ch.Number, strings.ToLower(ch.Status))
	}
	line, err := gerrit.OpenLine(ctx, c, ch)
	if err != nil {
		var abandoned *gerrit.AbandonedParentError
		if errors.As(err, &abandoned) {
			return fmt.Errorf("rebase the chain of change %d: %w, and Gerrit won't rebase that: "+
				"run `gerrit change chain %d` to see the chain", ch.Number, err, ch.Number)
		}
		return err
	}
	rest, err := w.st.rest(ctx, ch)
	if err != nil {
		return err
	}
	if rest != nil {
		return w.rebaseChainREST(cmd, rest, ch, line)
	}
	rebased := 0
	for _, l := range line {
		moved, err := w.rebase(cmd, c, l)
		if err != nil {
			return chainRebaseFailed(ch, l.Number, rebased, err)
		}
		if moved {
			rebased++
		}
	}
	return nil
}

// rebaseChainREST rebases line, ch and the open changes it is built on, in one request.
func (w *writeCmd) rebaseChainREST(cmd *cobra.Command, rest gerrit.REST, ch gerrit.Change, line []gerrit.Change) error {
	out := cmd.OutOrStdout()
	if w.dryRun {
		command, err := rest.PostCommand(gerrit.RebaseChainPath(ch.Number))
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, command)
		return err
	}
	patchSets, err := gerrit.RebaseChain(cmd.Context(), rest, ch.Number)
	if err != nil && !upToDate(err) {
		return chainRebaseFailed(ch, refusedChange(err), 0, err)
	}
	for _, l := range line {
		after, ok := patchSets[l.Number]
		if !ok || (l.CurrentPatchSet != nil && l.CurrentPatchSet.Number == after) {
			err = printUpToDate(out, l)
		} else {
			err = printRebased(out, l, after)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func printUpToDate(out io.Writer, ch gerrit.Change) error {
	_, err := fmt.Fprintf(out, "Change %s is already up to date; nothing to rebase.\n", describe(ch))
	return err
}

// printRebased says ch was rebased, and that it is now at patchSet unless that is 0.
func printRebased(out io.Writer, ch gerrit.Change, patchSet int) error {
	done := "Rebased change " + describe(ch)
	if patchSet != 0 {
		done += fmt.Sprintf(": it is now patch set %d", patchSet)
	}
	_, err := fmt.Fprintln(out, done+".")
	return err
}

// upToDate reports whether Gerrit refused a rebase because there was nothing to do: the
// change is on the latest commit of its branch, or on the latest patch set of its parent.
func upToDate(err error) bool {
	return strings.Contains(err.Error(), "already up to date") ||
		strings.Contains(err.Error(), "already based on the latest patch set")
}

// wouldConflict reports whether Gerrit refused a rebase because of a conflict.
func wouldConflict(err error) bool {
	return strings.Contains(err.Error(), "conflict during merge")
}

// rebaseFailed explains Gerrit's refusal to rebase. Its message on a conflict is long and
// doesn't say what to do.
func rebaseFailed(ch gerrit.Change, err error) error {
	if strings.Contains(err.Error(), "abandoned parent") {
		return fmt.Errorf("rebase change %d: Gerrit won't rebase a change built on an abandoned one: "+
			"run `gerrit change chain %d` for what to do", ch.Number, ch.Number)
	}
	if wouldConflict(err) {
		return fmt.Errorf("change %d can't be rebased on the server because it would conflict. "+
			"Rebase it locally instead:\n%s", ch.Number, localRebaseSteps(ch.Number))
	}
	return err
}

// refused is how Gerrit names the change that kept a chain from being rebased.
var refused = regexp.MustCompile(`Change (\d+) could not be rebased`)

// refusedChange is the change err says couldn't be rebased, or 0 when it doesn't say.
func refusedChange(err error) int {
	m := refused.FindStringSubmatch(err.Error())
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// chainRebaseFailed explains why the chain of top wasn't rebased, or only its bottom
// rebased changes: at is the change Gerrit refused, 0 when unknown.
func chainRebaseFailed(top gerrit.Change, at, rebased int, err error) error {
	kept := "nothing was rebased"
	if rebased > 0 {
		kept = plural(rebased, "change") + " below it stayed rebased"
	}
	if !wouldConflict(err) {
		if rebased > 0 {
			return fmt.Errorf("%w\n%s", err, kept)
		}
		return err
	}
	which := "a change in the chain"
	if at != 0 {
		which = fmt.Sprintf("change %d", at)
	}
	return fmt.Errorf("%s can't be rebased on the server because it would conflict; %s. "+
		"Rebase the chain locally instead:\n%s", which, kept, localRebaseSteps(top.Number))
}

// localRebaseSteps are the commands that rebase a change, and what it is built on, in the
// user's clone and upload the result.
func localRebaseSteps(number int) string {
	return fmt.Sprintf("  gerrit checkout %d\n"+
		"  git rebase @{upstream}      # fix the conflicts, git add, git rebase --continue\n"+
		"  gerrit push", number)
}

// plural is n and noun, with an s unless n is 1: "1 file", "2 files".
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
