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
	"github.com/mcshaman/gerrit-cli/internal/gitrepo"
	"github.com/mcshaman/gerrit-cli/internal/output"

	"github.com/spf13/cobra"
)

// Exit codes of gerrit change conflicts.
const (
	exitConflicts   = 1
	exitCheckFailed = 2
)

func newChangeConflictsCmd(st *state) *cobra.Command {
	var (
		remote string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "conflicts [<number|Change-Id>]",
		Short: "Check whether a change merges cleanly into its branch",
		Long: "Checks whether the change's current patch set merges cleanly into the latest\n" +
			"commit of its target branch, as Gerrit does before it lets you submit. It fetches\n" +
			"both into the clone you're in and merges them in memory with git (2.38 or later),\n" +
			"so your working tree and branches stay as they are.\n\n" +
			"It follows the project's submit settings, read from refs/meta/config: when the\n" +
			"branch only takes fast-forwards, a change not on top of it needs a rebase; when\n" +
			"content merges are off, a file changed on both sides conflicts. Settings it\n" +
			"can't read (a parent project's are often for administrators only) take Gerrit's\n" +
			"defaults, and it says so. Gerrit merges with its own code, so in rare cases its\n" +
			"answer still differs.\n\n" +
			"Without a change, it checks the one HEAD belongs to (the Change-Id in its commit\n" +
			"message).\n\n" +
			"Exit status: 0 when it merges cleanly or the change is closed, 1 when it\n" +
			"conflicts, 2 when the check couldn't be done.",
		Example: "  gerrit change conflicts\n" +
			"  gerrit change conflicts 12345\n" +
			"  gerrit change conflicts 12345 --json",
		Args:              withExitCode(exitCheckFailed, cobra.MaximumNArgs(1)),
		ValidArgsFunction: st.completeFirstArg(completion.Changes),
		RunE: func(cmd *cobra.Command, args []string) error {
			conflicted, err := st.checkConflicts(cmd, args, remote, asJSON)
			switch {
			case err != nil:
				return &exitError{code: exitCheckFailed, err: err}
			case conflicted:
				return &exitError{code: exitConflicts}
			}
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return &exitError{code: exitCheckFailed, err: err}
	})
	f := cmd.Flags()
	f.StringVar(&remote, "remote", "origin", "git remote of the Gerrit server")
	f.BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}

// conflictReport is gerrit change conflicts --json. Mergeable and Conflicts are null for a
// closed change, which isn't checked.
type conflictReport struct {
	Change       int      `json:"change"`
	PatchSet     int      `json:"patchSet"`
	Project      string   `json:"project"`
	Branch       string   `json:"branch"`
	Status       string   `json:"status"`
	BranchCommit string   `json:"branchCommit,omitempty"`
	Mergeable    *bool    `json:"mergeable"`
	Conflicts    []string `json:"conflicts"`
	// NeedsRebase: the branch only takes fast-forwards and has moved on.
	NeedsRebase  bool     `json:"needsRebase"`
	SubmitAction string   `json:"submitAction,omitempty"`
	ContentMerge *bool    `json:"contentMerge,omitempty"`
	Assumed      []string `json:"assumed,omitempty"` // settings that couldn't be read
}

// checkConflicts runs gerrit change conflicts and reports whether the change conflicts.
func (st *state) checkConflicts(cmd *cobra.Command, args []string, remote string, asJSON bool) (bool, error) {
	c, err := st.client()
	if err != nil {
		return false, err
	}
	ch, head, err := st.changeFromArgs(cmd, c, args, gerrit.ResolveChange)
	if err != nil {
		return false, err
	}
	ps := ch.CurrentPatchSet
	if ps == nil {
		return false, fmt.Errorf("change %d: the server didn't say which patch set is current", ch.Number)
	}
	report := conflictReport{
		Change:   ch.Number,
		PatchSet: ps.Number,
		Project:  ch.Project,
		Branch:   ch.Branch,
		Status:   strings.ToLower(ch.Status),
	}
	out := cmd.OutOrStdout()
	if !ch.Open {
		if asJSON {
			return false, output.JSON(out, report)
		}
		_, err := fmt.Fprintf(out, "Change %d is %s; nothing to check.\n", ch.Number, report.Status)
		return false, err
	}

	git := st.deps.Git
	ctx := cmd.Context()
	if err := checkRemoteProject(cmd, git, remote, ch, "check"); err != nil {
		return false, err
	}
	// Read the settings first: both read through FETCH_HEAD.
	rules, rulesErr := gitrepo.ReadSubmitRules(ctx, git, remote, ch.Project)
	if len(rules.Assumed) > 0 && !asJSON {
		fmt.Fprintf(cmd.ErrOrStderr(), "Assuming Gerrit's default %s: %v\n", strings.Join(rules.Assumed, " and "), rulesErr)
	}
	check, err := gitrepo.CheckMerge(ctx, git, cmd.ErrOrStderr(), gitrepo.PatchSetRef{
		Remote:   remote,
		Branch:   ch.Branch,
		Change:   ch.Number,
		PatchSet: ps.Number,
		Revision: ps.Revision,
	}, rules)
	if err != nil {
		return false, err
	}
	mergeable := check.Mergeable()
	report.BranchCommit, report.Mergeable, report.Conflicts = check.BranchCommit, &mergeable, check.Conflicts
	if report.Conflicts == nil {
		report.Conflicts = []string{}
	}
	report.NeedsRebase, report.SubmitAction, report.ContentMerge = check.NeedsRebase, rules.Action, &rules.ContentMerge
	report.Assumed = rules.Assumed
	if asJSON {
		return !mergeable, output.JSON(out, report)
	}

	target := fmt.Sprintf("%s (at %s)", ch.Branch, shortCommit(check.BranchCommit))
	if mergeable {
		_, err := fmt.Fprintf(out, "Change %d patch set %d merges cleanly into %s.\n", ch.Number, ps.Number, target)
		return false, err
	}
	var b strings.Builder
	if len(check.Conflicts) == 0 {
		// Fast forward only, and the branch has moved on: a rebase is all it takes.
		fmt.Fprintf(&b, "Change %d patch set %d isn't on top of %s, which only takes fast-forwards, "+
			"so it needs a rebase. Its files don't conflict.\n", ch.Number, ps.Number, target)
		if _, err := fmt.Fprint(out, b.String()); err != nil {
			return true, err
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "\nGerrit can rebase it for you:\n  gerrit change rebase %d\n", ch.Number)
		return true, nil
	}
	fmt.Fprintf(&b, "Change %d patch set %d conflicts with %s in %s:\n", ch.Number, ps.Number, target,
		plural(len(check.Conflicts), "file"))
	for _, f := range check.Conflicts {
		fmt.Fprintf(&b, "  %s\n", f)
	}
	if !rules.ContentMerge {
		b.WriteString("The project doesn't allow content merges, so a file changed on both sides conflicts.\n")
	}
	if _, err := fmt.Fprint(out, b.String()); err != nil {
		return true, err
	}

	// Without a change named, HEAD was looked at already; otherwise look now.
	if head.Commit == "" {
		head, _ = git.Head(ctx)
	}
	b.Reset()
	b.WriteString("\nTo fix it, rebase it locally and upload a new patch set:\n")
	if head.Commit != ps.Revision {
		fmt.Fprintf(&b, "  gerrit checkout %d\n", ch.Number)
	}
	b.WriteString("  git rebase @{upstream}      # fix the conflicts, git add, git rebase --continue\n")
	b.WriteString("  gerrit push\n")
	fmt.Fprint(cmd.ErrOrStderr(), b.String())
	return true, nil
}

func newChangeRebaseCmd(st *state) *cobra.Command {
	w := &writeCmd{st: st}
	var chain bool
	cmd := &cobra.Command{
		Use:   "rebase [<number|Change-Id>]",
		Short: "Rebase a change, or its whole chain, onto the latest commit of its branch",
		Long: "Rebases the change on the server, as the Rebase button in the web UI does: its\n" +
			"current patch set goes on top of the latest commit of its target branch (or of\n" +
			"the change it depends on), as a new patch set. Gerrit refuses when that would\n" +
			"conflict; `gerrit change conflicts` shows where, and how to rebase it locally.\n" +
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
// adds little to what gerrit change conflicts shows.
func rebaseFailed(ch gerrit.Change, err error) error {
	if strings.Contains(err.Error(), "abandoned parent") {
		return fmt.Errorf("rebase change %d: Gerrit won't rebase a change built on an abandoned one: "+
			"run `gerrit change chain %d` for what to do", ch.Number, ch.Number)
	}
	if wouldConflict(err) {
		return fmt.Errorf("change %d can't be rebased on the server because it would conflict: rebase it "+
			"locally instead (`gerrit change conflicts %d` shows the files and the steps)", ch.Number, ch.Number)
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
		"Rebase the chain locally instead:\n"+
		"  gerrit checkout %d\n"+
		"  git rebase @{upstream}      # fix the conflicts, git add, git rebase --continue\n"+
		"  gerrit push", which, kept, top.Number)
}

// withExitCode makes args' errors end the program with code.
func withExitCode(code int, args cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, a []string) error {
		if err := args(cmd, a); err != nil {
			return &exitError{code: code, err: err}
		}
		return nil
	}
}

// plural is n and noun, with an s unless n is 1: "1 file", "2 files".
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
