package cli

import (
	"fmt"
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
	cmd := &cobra.Command{
		Use:   "rebase [<number|Change-Id>]",
		Short: "Rebase a change onto the latest commit of its branch",
		Long: "Rebases the change on the server, as the Rebase button in the web UI does: its\n" +
			"current patch set goes on top of the latest commit of its target branch (or of\n" +
			"the change it depends on), as a new patch set. Gerrit refuses when that would\n" +
			"conflict; `gerrit change conflicts` shows where, and how to rebase it locally.\n" +
			"Your clone isn't changed: `gerrit checkout` fetches the new patch set.\n\n" +
			"Without a change, it rebases the one HEAD belongs to (the Change-Id in its\n" +
			"commit message).",
		Example: "  gerrit change rebase\n" +
			"  gerrit change rebase 12345\n" +
			"  gerrit change rebase 12345 --dry-run",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: st.completeFirstArg(completion.Changes),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := st.client()
			if err != nil {
				return err
			}
			ch, _, err := st.changeFromArgs(cmd, c, args, gerrit.ResolveChange)
			if err != nil {
				return err
			}
			gerritArgs, err := gerrit.ReviewArgs(ch, gerrit.Review{Action: gerrit.Rebase})
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if w.dryRun {
				_, err := fmt.Fprintln(out, c.CommandLine(gerritArgs...))
				return err
			}
			what := "rebase change " + strconv.Itoa(ch.Number)
			if err := gerrit.RunWrite(cmd.Context(), c, what, gerritArgs); err != nil {
				if upToDate(err) {
					_, err := fmt.Fprintf(out, "Change %s is already up to date; nothing to rebase.\n", describe(ch))
					return err
				}
				return rebaseFailed(ch, err)
			}
			done := "Rebased change " + describe(ch)
			// Name the new patch set; the rebase itself worked even if this lookup doesn't.
			if after, err := gerrit.ResolveChange(cmd.Context(), c, strconv.Itoa(ch.Number)); err == nil &&
				after.CurrentPatchSet != nil {
				done += fmt.Sprintf(": it is now patch set %d", after.CurrentPatchSet.Number)
			}
			_, err = fmt.Fprintln(out, done+".")
			return err
		},
	}
	w.addDryRunFlag(cmd)
	return cmd
}

// upToDate reports whether Gerrit refused a rebase because there was nothing to do: the
// change is on the latest commit of its branch, or on the latest patch set of its parent.
func upToDate(err error) bool {
	return strings.Contains(err.Error(), "already up to date") ||
		strings.Contains(err.Error(), "already based on the latest patch set")
}

// rebaseFailed explains Gerrit's refusal to rebase. Its message on a conflict is long and
// adds little to what gerrit change conflicts shows.
func rebaseFailed(ch gerrit.Change, err error) error {
	if strings.Contains(err.Error(), "abandoned parent") {
		return fmt.Errorf("rebase change %d: Gerrit won't rebase a change built on an abandoned one: "+
			"run `gerrit change chain %d` for what to do", ch.Number, ch.Number)
	}
	if strings.Contains(err.Error(), "conflict during merge") {
		return fmt.Errorf("change %d can't be rebased on the server because it would conflict: rebase it "+
			"locally instead (`gerrit change conflicts %d` shows the files and the steps)", ch.Number, ch.Number)
	}
	return err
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
