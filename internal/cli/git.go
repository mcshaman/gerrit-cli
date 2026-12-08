package cli

import (
	"errors"
	"fmt"

	"github.com/mcshaman/gerrit-cli/internal/completion"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/gitrepo"

	"github.com/spf13/cobra"
)

func newPushCmd(st *state) *cobra.Command {
	var (
		o      gitrepo.PushOptions
		remote string
		branch string
		dryRun bool
	)
	cmd := &cobra.Command{
		Use:   "push",
		Short: "Push the current commit to Gerrit for review",
		Long: "Pushes HEAD to refs/for/<branch> on the remote, creating or updating a change\n" +
			"for each new commit. The branch defaults to the one the current branch tracks.\n" +
			"Gerrit's reply, with the change's address, is printed as git shows it.",
		Example: "  gerrit push\n" +
			"  gerrit push --branch stable --topic login-fix -r alice -r bob\n" +
			"  gerrit push --wip --hashtag ux --dry-run",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			git := st.deps.Git
			if branch == "" {
				up, err := git.Upstream(cmd.Context())
				if errors.Is(err, gitrepo.ErrNoUpstream) || err == nil && up.Remote != remote {
					return fmt.Errorf("the current branch doesn't track a branch on %s: pass --branch", remote)
				}
				if err != nil {
					return err
				}
				branch = up.Branch
			}
			args, err := gitrepo.PushArgs(remote, branch, o)
			if err != nil {
				return err
			}
			if dryRun {
				_, err := fmt.Fprintln(cmd.OutOrStdout(), git.CommandLine(args...))
				return err
			}
			return git.Run(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), args...)
		},
	}
	f := cmd.Flags()
	f.StringVarP(&branch, "branch", "b", "", "target branch (default: the branch the current branch tracks)")
	f.StringVar(&remote, "remote", "origin", "git remote of the Gerrit server")
	f.StringVarP(&o.Topic, "topic", "t", "", "set the changes' topic")
	f.StringArrayVarP(&o.Reviewers, "reviewer", "r", nil, "add a reviewer (repeatable)")
	f.StringArrayVar(&o.CC, "cc", nil, "CC someone (repeatable)")
	f.StringArrayVar(&o.Hashtags, "hashtag", nil, "add a hashtag (repeatable)")
	f.BoolVar(&o.WIP, "wip", false, "mark the changes work in progress")
	f.BoolVar(&o.Ready, "ready", false, "mark the changes ready for review")
	f.BoolVar(&dryRun, "dry-run", false, "print the git command instead of running it")
	_ = cmd.RegisterFlagCompletionFunc("branch", st.complete(completion.Branches, st.projectFlagOrRepo))
	_ = cmd.RegisterFlagCompletionFunc("reviewer", st.complete(completion.Accounts, nil))
	_ = cmd.RegisterFlagCompletionFunc("cc", st.complete(completion.Accounts, nil))
	return cmd
}

func newCheckoutCmd(st *state) *cobra.Command {
	var (
		patchSet int
		remote   string
		force    bool
		dryRun   bool
	)
	cmd := &cobra.Command{
		Use:   "checkout [<number|Change-Id>]",
		Short: "Fetch a change and switch to it in a local branch",
		Long: "Fetches the change's current patch set (or --patch-set) into a branch named\n" +
			"change/<number>/<patch set> and switches to it. The branch tracks the change's\n" +
			"target branch, so `gerrit push` from it uploads a new patch set. If the branch\n" +
			"already exists and still holds the patch set, it just switches to it; if you\n" +
			"have committed there since, it stops unless --force resets the branch.\n\n" +
			"Without a change, it takes the one HEAD belongs to (the Change-Id in its commit\n" +
			"message) and fetches its latest patch set, unless HEAD already is that.",
		Example: "  gerrit checkout\n" +
			"  gerrit checkout 12345\n" +
			"  gerrit checkout 12345 --patch-set 2\n" +
			"  gerrit checkout 12345 --force --dry-run",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: st.completeFirstArg(completion.Changes),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := st.client()
			if err != nil {
				return err
			}
			ch, head, err := st.changeFromArgs(cmd, c, args, gerrit.ResolveChangeWithPatchSets)
			if err != nil {
				return err
			}
			if latest := ch.CurrentPatchSet; patchSet == 0 && latest != nil &&
				head.Commit != "" && head.Commit == latest.Revision {
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "Already on patch set %d of change %d, the latest.\n",
					latest.Number, ch.Number)
				return err
			}
			git := st.deps.Git
			if err := checkRemoteProject(cmd, git, remote, ch, "check out"); err != nil {
				return err
			}
			co, err := checkoutOf(ch, patchSet)
			if err != nil {
				return err
			}
			co.Remote, co.Force = remote, force
			if co.Tip, err = git.BranchTip(cmd.Context(), gitrepo.ChangeBranch(co.Change, co.PatchSet)); err != nil {
				return err
			}
			commands, err := gitrepo.CheckoutArgs(co)
			if err != nil {
				return err
			}
			for _, gitArgs := range commands {
				if dryRun {
					if _, err := fmt.Fprintln(cmd.OutOrStdout(), git.CommandLine(gitArgs...)); err != nil {
						return err
					}
					continue
				}
				if err := git.Run(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), gitArgs...); err != nil {
					return fmt.Errorf("check out change %d: %w", ch.Number, err)
				}
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.IntVarP(&patchSet, "patch-set", "s", 0, "patch set to check out (default: the current one)")
	f.StringVar(&remote, "remote", "origin", "git remote of the Gerrit server")
	f.BoolVar(&force, "force", false, "reset the patch set's branch even if you committed there")
	f.BoolVar(&dryRun, "dry-run", false, "print the git commands instead of running them")
	return cmd
}

func newOpenCmd(st *state) *cobra.Command {
	var printOnly bool
	cmd := &cobra.Command{
		Use:               "open [<number|Change-Id>]",
		Short:             "Open a change in the web browser",
		Long:              "Opens the change in the web browser; without one, the change HEAD belongs to.",
		Example:           "  gerrit open\n  gerrit open 12345\n  gerrit open 12345 --print",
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
			if ch.URL == "" {
				return fmt.Errorf("change %d: the server has no web address (canonicalWebUrl isn't set)", ch.Number)
			}
			if printOnly {
				_, err := fmt.Fprintln(cmd.OutOrStdout(), ch.URL)
				return err
			}
			return st.deps.OpenURL(cmd.Context(), ch.URL)
		},
	}
	cmd.Flags().BoolVar(&printOnly, "print", false, "print the address instead of opening it")
	return cmd
}

// checkRemoteProject refuses a change from another project than the remote's, which git
// would otherwise fail to fetch with a less helpful message. verb says what the command
// does with the change, e.g. "check out".
func checkRemoteProject(cmd *cobra.Command, git gitrepo.Git, remote string, ch gerrit.Change, verb string) error {
	raw, err := git.RemoteURL(cmd.Context(), remote)
	if err != nil {
		return fmt.Errorf("%s change %d: run it inside a clone of %s: %w", verb, ch.Number, ch.Project, err)
	}
	r, ok := gitrepo.ParseRemoteURL(raw)
	if ok && r.Project != ch.Project {
		return fmt.Errorf("change %d is in project %s, but remote %s is %s", ch.Number, ch.Project, remote, r.Project)
	}
	return nil
}

// checkoutOf returns the patch set to check out: want, or the current one when want is 0.
func checkoutOf(ch gerrit.Change, want int) (gitrepo.Checkout, error) {
	if ch.CurrentPatchSet == nil {
		return gitrepo.Checkout{}, fmt.Errorf("change %d: the server didn't say which patch set is current", ch.Number)
	}
	if want == 0 {
		want = ch.CurrentPatchSet.Number
	}
	revision, ok := ch.Revision(want)
	if !ok {
		return gitrepo.Checkout{}, fmt.Errorf("change %d has no patch set %d (the current one is %d)",
			ch.Number, want, ch.CurrentPatchSet.Number)
	}
	return gitrepo.Checkout{Change: ch.Number, PatchSet: want, Revision: revision, Target: ch.Branch}, nil
}
