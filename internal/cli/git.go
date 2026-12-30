package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"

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
			"for each new commit. Gerrit's reply, with the change's address, is printed as git\n" +
			"shows it.\n\n" +
			"Without --branch, it pushes to the branch the current branch tracks. When that\n" +
			"isn't one on the remote, it asks Gerrit: if HEAD, or a commit it's built on,\n" +
			"belongs to a change, it pushes to that change's branch; failing that, to the\n" +
			"remote's default branch. It says which branch it chose, and why.",
		Example: "  gerrit change push\n" +
			"  gerrit change push --branch stable --topic login-fix -r alice -r bob\n" +
			"  gerrit change push --wip --hashtag ux --dry-run",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			git := st.deps.Git
			if branch == "" {
				target, why, err := st.pushTarget(cmd, remote)
				if err != nil {
					return err
				}
				branch = target
				if why != "" {
					fmt.Fprintf(cmd.ErrOrStderr(), "Pushing to %s (%s); pass --branch to choose another.\n", branch, why)
				}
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
	f.StringVar(&remote, "remote", defaultRemote, "git remote of the Gerrit server")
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
			"target branch, which is fetched too so that it's up to date, and `gerrit push`\n" +
			"from it uploads a new patch set. If the branch already exists and still holds\n" +
			"the patch set, it just switches to it; if you have committed there since, it\n" +
			"stops unless --force resets the branch.\n\n" +
			"Without a change, it takes the one HEAD belongs to (the Change-Id in its commit\n" +
			"message) and fetches its latest patch set, unless HEAD already is that.",
		Example: "  gerrit change checkout\n" +
			"  gerrit change checkout 12345\n" +
			"  gerrit change checkout 12345 --patch-set 2\n" +
			"  gerrit change checkout 12345 --force --dry-run",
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
			return st.checkout(cmd, ch, checkoutOptions{patchSet: patchSet, remote: remote, force: force, dryRun: dryRun})
		},
	}
	f := cmd.Flags()
	f.IntVarP(&patchSet, "patch-set", "s", 0, "patch set to check out (default: the current one)")
	f.StringVar(&remote, "remote", defaultRemote, "git remote of the Gerrit server")
	f.BoolVar(&force, "force", false, "reset the patch set's branch even if you committed there")
	f.BoolVar(&dryRun, "dry-run", false, "print the git commands instead of running them")
	return cmd
}

// defaultRemote is the git remote of the Gerrit server when none is given.
const defaultRemote = "origin"

// checkoutOptions say how to check out a change.
type checkoutOptions struct {
	patchSet int // 0 means the current one
	remote   string
	force    bool // reset the patch set's branch even if it has moved
	dryRun   bool // print the git commands instead of running them
}

// checkout fetches a patch set of ch, which needs its patch sets
// (gerrit.ResolveChangeWithPatchSets), and switches to it in a local branch.
func (st *state) checkout(cmd *cobra.Command, ch gerrit.Change, o checkoutOptions) error {
	git := st.deps.Git
	if err := checkRemoteProject(cmd, git, o.remote, ch); err != nil {
		return err
	}
	co, err := checkoutOf(ch, o.patchSet)
	if err != nil {
		return err
	}
	co.Remote, co.Force = o.remote, o.force
	if co.Tip, err = git.BranchTip(cmd.Context(), gitrepo.ChangeBranch(co.Change, co.PatchSet)); err != nil {
		return err
	}
	commands, err := gitrepo.CheckoutArgs(co)
	if err != nil {
		return err
	}
	for _, gitArgs := range commands {
		if o.dryRun {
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
}

func newOpenCmd(st *state) *cobra.Command {
	var printOnly bool
	cmd := &cobra.Command{
		Use:               "open [<number|Change-Id>]",
		Short:             "Open a change in the web browser",
		Long:              "Opens the change in the web browser; without one, the change HEAD belongs to.",
		Example:           "  gerrit change open\n  gerrit change open 12345\n  gerrit change open 12345 --print",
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
// would otherwise fail to fetch with a less helpful message.
func checkRemoteProject(cmd *cobra.Command, git gitrepo.Git, remote string, ch gerrit.Change) error {
	raw, err := git.RemoteURL(cmd.Context(), remote)
	if err != nil {
		return fmt.Errorf("check out change %d: run it inside a clone of %s: %w", ch.Number, ch.Project, err)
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

// pushAncestors is how many commits, HEAD included, push looks at for a change to take the
// branch from.
const pushAncestors = 20

// pushTarget picks the branch push uploads to when none was given: the one the current
// branch tracks on remote; else the branch of the change HEAD, or the nearest commit under
// it, belongs to; else the remote's default branch. why says how it was chosen; it is ""
// for the tracked branch, the obvious choice.
func (st *state) pushTarget(cmd *cobra.Command, remote string) (branch, why string, err error) {
	ctx := cmd.Context()
	git := st.deps.Git
	up, err := git.Upstream(ctx)
	switch {
	case err == nil && up.Remote == remote:
		return up.Branch, "", nil
	case err != nil && !errors.Is(err, gitrepo.ErrNoUpstream):
		return "", "", err
	}
	if branch, why, err := st.branchOfChanges(cmd, remote); branch != "" || err != nil {
		return branch, why, err
	}
	branch, err = git.DefaultBranch(ctx, remote)
	if err != nil {
		return "", "", err
	}
	if branch != "" {
		return branch, remote + "'s default branch", nil
	}
	return "", "", fmt.Errorf("can't tell which branch to push to: the current branch doesn't track one on %s, "+
		"HEAD isn't built on a change on Gerrit, and %s's default branch isn't known "+
		"(git remote set-head %s --auto sets it): pass --branch", remote, remote, remote)
}

// branchOfChanges returns the branch of the change that HEAD, or the nearest commit under it,
// belongs to; "" when none does, or there's no Gerrit server or project to ask.
func (st *state) branchOfChanges(cmd *cobra.Command, remote string) (branch, why string, err error) {
	ctx := cmd.Context()
	git := st.deps.Git
	c, err := st.client()
	if err != nil {
		return "", "", nil //nolint:nilerr // without a server to ask, fall back to the default branch
	}
	raw, err := git.RemoteURL(ctx, remote)
	if err != nil {
		return "", "", nil //nolint:nilerr // git push reports a missing remote better
	}
	r, ok := gitrepo.ParseRemoteURL(raw)
	if !ok {
		return "", "", nil
	}
	commits, err := git.Log(ctx, pushAncestors)
	if err != nil {
		return "", "", nil //nolint:nilerr // git push reports a missing commit better
	}
	var ids []string
	for _, h := range commits {
		if h.ChangeID != "" && !slices.Contains(ids, h.ChangeID) {
			ids = append(ids, h.ChangeID)
		}
	}
	changes, err := gerrit.FindByChangeIDs(ctx, c, r.Project, ids)
	if err != nil {
		return "", "", fmt.Errorf("find the branch to push to (or pass --branch): %w", err)
	}
	for i, h := range commits {
		var match []gerrit.Change
		var branches []string
		for _, ch := range changes {
			if h.ChangeID != "" && ch.ID == h.ChangeID {
				match = append(match, ch)
				if !slices.Contains(branches, ch.Branch) {
					branches = append(branches, ch.Branch)
				}
			}
		}
		switch {
		case len(match) == 0:
			continue
		case len(branches) > 1:
			slices.Sort(branches)
			return "", "", fmt.Errorf("can't tell which branch to push to: Change-Id %s is on branches %s: pass --branch",
				h.ChangeID, strings.Join(branches, ", "))
		case i == 0:
			return branches[0], fmt.Sprintf("HEAD is a patch set of change %d", match[0].Number), nil
		default:
			return branches[0], fmt.Sprintf("HEAD is built on change %d", match[0].Number), nil
		}
	}
	return "", "", nil
}
