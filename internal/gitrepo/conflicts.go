package gitrepo

import (
	"context"
	"fmt"
	"io"
)

// MergeCheck is whether a patch set merges cleanly into its branch.
type MergeCheck struct {
	BranchCommit string   // the branch's commit it was checked against
	Conflicts    []string // files that conflict; none when it merges cleanly
}

// PatchSetRef names a patch set and the branch it targets, for CheckMerge.
type PatchSetRef struct {
	Remote   string // the clone's remote for the Gerrit server, e.g. origin
	Branch   string // the change's target branch, e.g. main
	Change   int
	PatchSet int
	Revision string // the patch set's commit
}

// CheckMerge fetches the branch's latest commit and the patch set from the remote, then
// merges them in memory, as Gerrit does to tell whether a change can be submitted. Nothing
// in the working tree or the user's branches changes. git's own messages go to progress.
func CheckMerge(ctx context.Context, g Git, progress io.Writer, ps PatchSetRef) (MergeCheck, error) {
	fetch, err := ConflictFetchArgs(ps.Remote, ps.Branch, ps.Change, ps.PatchSet)
	if err != nil {
		return MergeCheck{}, err
	}
	if err := g.Run(ctx, progress, progress, fetch...); err != nil {
		return MergeCheck{}, fmt.Errorf("fetch %s and change %d from %s: %w", ps.Branch, ps.Change, ps.Remote, err)
	}
	// FETCH_HEAD names the first ref fetched: the branch.
	base, err := g.Commit(ctx, "FETCH_HEAD")
	if err != nil {
		return MergeCheck{}, err
	}
	conflicts, err := g.MergeTree(ctx, base, ps.Revision)
	if err != nil {
		return MergeCheck{}, fmt.Errorf("merge change %d into %s: %w", ps.Change, ps.Branch, err)
	}
	return MergeCheck{BranchCommit: base, Conflicts: conflicts}, nil
}
