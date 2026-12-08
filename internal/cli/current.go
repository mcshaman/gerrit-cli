package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/gitrepo"

	"github.com/spf13/cobra"
)

// changeFinder looks a change up by number or Change-Id, e.g. gerrit.GetChange.
type changeFinder func(ctx context.Context, c gerrit.Client, id string) (gerrit.Change, error)

// changeFromArgs finds the change a command names: args[0] when given, otherwise the change
// HEAD belongs to, by the Change-Id in its message. head is HEAD in that second case, and
// empty when the change was named.
func (st *state) changeFromArgs(
	cmd *cobra.Command,
	c gerrit.Client,
	args []string,
	find changeFinder,
) (ch gerrit.Change, head gitrepo.Head, err error) {
	if len(args) > 0 {
		ch, err = find(cmd.Context(), c, args[0])
		return ch, gitrepo.Head{}, err
	}
	ctx := cmd.Context()
	project := st.repoProject(ctx)
	if project == "" {
		return ch, head, fmt.Errorf("no change given: pass a change number, "+
			"or run it inside a clone of a project on %s to use the change you're on", st.opts.Host)
	}
	head, err = st.deps.Git.Head(ctx)
	if err != nil {
		return ch, head, fmt.Errorf("no change given, and no commit to take it from: pass a change number: %w", err)
	}
	if head.ChangeID == "" {
		return ch, head, fmt.Errorf("no change given, and HEAD (%s) has no Change-Id line: pass a change number",
			shortCommit(head.Commit))
	}
	ch, err = find(ctx, c, head.ChangeID)
	var ambiguous *gerrit.AmbiguousError
	switch {
	case errors.As(err, &ambiguous):
		// The same Change-Id on other branches or projects: take the one for this clone.
		mine := gerrit.Narrow(ambiguous.Changes, project, st.repoBranch(ctx))
		if len(mine) != 1 {
			return ch, head, err
		}
		ch = mine[0]
	case errors.Is(err, gerrit.ErrNotFound):
		return ch, head, fmt.Errorf("HEAD's Change-Id %s isn't on %s yet: upload it with `gerrit push`, "+
			"or pass a change number", head.ChangeID, st.opts.Host)
	case err != nil:
		return ch, head, err
	case ch.Project != project:
		return ch, head, fmt.Errorf("HEAD's Change-Id %s is change %d in project %s, not %s: pass a change number",
			head.ChangeID, ch.Number, ch.Project, project)
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "Change %d (HEAD's Change-Id)\n", ch.Number)
	return ch, head, nil
}

func shortCommit(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}
