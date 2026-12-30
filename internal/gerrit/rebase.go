package gerrit

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
)

// OpenLine returns the open changes ch is built on and ch itself, bottom up: the order to
// rebase them in. ch needs its dependencies (GetChangeWithDependencies) and must be open.
// It is an error when the line stands on an abandoned change, which Gerrit won't rebase.
func OpenLine(ctx context.Context, c Client, ch Change) ([]Change, error) {
	open, err := queryChanges(ctx, c,
		[]string{Term("project", ch.Project), Term("branch", ch.Branch), "status:open"}, chainOptions)
	if err != nil {
		return nil, fmt.Errorf("find the changes change %d is built on: %w", ch.Number, err)
	}
	byNumber := map[int]Change{ch.Number: ch}
	for _, o := range open {
		if o.Number != ch.Number {
			byNumber[o.Number] = o
		}
	}
	numbers, err := lineOf(ctx, c, ch, byNumber)
	if err != nil {
		return nil, fmt.Errorf("find the changes change %d is built on: %w", ch.Number, err)
	}
	var line []Change
	for _, n := range numbers {
		parent := byNumber[n]
		// Gerrit rebases a change built on one for another branch onto its own branch.
		if parent.Branch != ch.Branch {
			break
		}
		if parent.Status == statusAbandoned {
			return nil, &AbandonedParentError{Change: line[0].Number, Parent: n}
		}
		if !parent.Open {
			break
		}
		line = append([]Change{parent}, line...)
	}
	return line, nil
}

// AbandonedParentError is why a chain can't be rebased: Change is built on Parent, which is
// abandoned.
type AbandonedParentError struct {
	Change, Parent int
}

func (e *AbandonedParentError) Error() string {
	return fmt.Sprintf("change %d is built on change %d, which is abandoned", e.Change, e.Parent)
}

// RebaseChainPath is the REST request that rebases a change and every open change it is
// built on.
func RebaseChainPath(change int) string {
	return "changes/" + strconv.Itoa(change) + "/rebase:chain"
}

// RebaseChain rebases change and every open change it is built on, all of them or, when one
// is refused, none. It returns the current patch set of each change in the chain, by change
// number, including the ones that were up to date and stay as they were.
func RebaseChain(ctx context.Context, r REST, change int) (map[int]int, error) {
	what := fmt.Sprintf("rebase the chain of change %d", change)
	body, err := r.Post(ctx, RebaseChainPath(change))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	var reply struct {
		Changes []struct {
			Number   int `json:"_number"`
			PatchSet int `json:"current_revision_number"`
		} `json:"rebased_changes"`
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return nil, fmt.Errorf("%s: unexpected reply: %w", what, err)
	}
	patchSets := make(map[int]int, len(reply.Changes))
	for _, ch := range reply.Changes {
		patchSets[ch.Number] = ch.PatchSet
	}
	return patchSets, nil
}
