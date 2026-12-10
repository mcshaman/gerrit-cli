package gerrit

import (
	"context"
	"slices"
	"strconv"
	"sync"
)

// ListChanges returns the changes terms match, with their current patch set and its votes,
// and marks the ones that can be submitted. Over SSH, Gerrit's submit records ignore submit
// requirements, so that comes from searching the same terms with is:submittable, alongside
// the main query. (A limit: among the terms applies to the whole query, so that search still
// covers every change listed.)
func ListChanges(ctx context.Context, c Client, terms []string) ([]Change, error) {
	var (
		wg             sync.WaitGroup
		submittable    []Change
		submittableErr error
	)
	// The terms go in parentheses so that an OR among them can't take in is:submittable.
	wg.Go(func() {
		query := append(append(append([]string{"("}, terms...), ")"), "is:submittable")
		submittable, submittableErr = queryChanges(ctx, c, query, nil)
	})
	changes, err := queryChanges(ctx, c, terms, []string{currentPatchSet})
	wg.Wait()
	if err != nil {
		return nil, err
	}
	if submittableErr != nil {
		return nil, submittableErr
	}
	ready := make(map[int]bool, len(submittable))
	for _, ch := range submittable {
		ready[ch.Number] = true
	}
	for i := range changes {
		changes[i].Submittable = ready[changes[i].Number]
	}
	return changes, nil
}

// State says where the change stands: Merged, Abandoned, WIP, Ready (it can be submitted)
// or Not ready. Ready is known only for changes from ListChanges.
func (ch Change) State() string {
	switch {
	case ch.Status == "MERGED":
		return "Merged"
	case ch.Status == "ABANDONED":
		return "Abandoned"
	case ch.WIP:
		return "WIP"
	case ch.Submittable:
		return "Ready"
	default:
		return "Not ready"
	}
}

// Vote is the votes on one label, highest first.
type Vote struct {
	Label  string
	Values []int
}

// Votes are the patch set's non-zero votes, by label in the order Gerrit lists them.
func (ps *PatchSet) Votes() []Vote {
	var votes []Vote
	for _, a := range ps.Approvals {
		v, err := strconv.Atoi(a.Value)
		// SUBM records who submitted the change; it isn't a label.
		if err != nil || v == 0 || a.Type == "SUBM" {
			continue
		}
		i := slices.IndexFunc(votes, func(vote Vote) bool { return vote.Label == a.Type })
		if i < 0 {
			votes = append(votes, Vote{Label: a.Type})
			i = len(votes) - 1
		}
		votes[i].Values = append(votes[i].Values, v)
	}
	for i := range votes {
		slices.SortFunc(votes[i].Values, func(a, b int) int { return b - a })
	}
	return votes
}
