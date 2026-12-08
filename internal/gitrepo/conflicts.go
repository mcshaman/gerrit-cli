package gitrepo

import (
	"context"
	"fmt"
	"io"
	"slices"
)

// MergeCheck is whether Gerrit could submit a patch set onto its branch as it is.
type MergeCheck struct {
	BranchCommit string   // the branch's commit it was checked against
	Conflicts    []string // files that conflict; none when it merges cleanly
	// NeedsRebase is set when the branch only takes fast-forwards and has moved past the
	// patch set's base, so it needs a rebase even without conflicts.
	NeedsRebase bool
}

// Mergeable reports whether Gerrit could submit the patch set as it is.
func (m MergeCheck) Mergeable() bool {
	return len(m.Conflicts) == 0 && !m.NeedsRebase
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
// merges them in memory under the project's submit rules, as Gerrit does to tell whether a
// change can be submitted. Nothing in the working tree or the user's branches changes.
// git's own messages go to progress.
func CheckMerge(ctx context.Context, g Git, progress io.Writer, ps PatchSetRef, rules SubmitRules) (MergeCheck, error) {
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
	check := MergeCheck{BranchCommit: base, Conflicts: conflicts}
	if !rules.ContentMerge {
		// Without content merges, Gerrit can't merge a file both sides changed differently.
		both, err := changedOnBothSides(ctx, g, base, ps.Revision)
		if err != nil {
			return MergeCheck{}, fmt.Errorf("merge change %d into %s: %w", ps.Change, ps.Branch, err)
		}
		for _, f := range both {
			if !slices.Contains(check.Conflicts, f) {
				check.Conflicts = append(check.Conflicts, f)
			}
		}
		slices.Sort(check.Conflicts)
	}
	if rules.Action == FastForwardOnly {
		onTop, err := g.IsAncestor(ctx, base, ps.Revision)
		if err != nil {
			return MergeCheck{}, fmt.Errorf("check change %d is on top of %s: %w", ps.Change, ps.Branch, err)
		}
		check.NeedsRebase = !onTop
	}
	return check, nil
}

// changedOnBothSides lists the files that tip and commit both changed since their common
// ancestor, and that still differ between them.
func changedOnBothSides(ctx context.Context, g Git, tip, commit string) ([]string, error) {
	base, err := g.MergeBase(ctx, tip, commit)
	if err != nil {
		return nil, err
	}
	ours, err := g.ChangedFiles(ctx, base, tip)
	if err != nil {
		return nil, err
	}
	theirs, err := g.ChangedFiles(ctx, base, commit)
	if err != nil {
		return nil, err
	}
	differ, err := g.ChangedFiles(ctx, tip, commit)
	if err != nil {
		return nil, err
	}
	var both []string
	for _, f := range theirs {
		if slices.Contains(ours, f) && slices.Contains(differ, f) {
			both = append(both, f)
		}
	}
	return both, nil
}
