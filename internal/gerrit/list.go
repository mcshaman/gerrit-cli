package gerrit

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// ListChanges returns the changes terms match, with their reviewers, current patch set and its
// votes, and marks the ones that can be submitted. Over SSH, Gerrit's submit records ignore submit
// requirements, so that comes from searching the same terms with is:submittable, alongside
// the main query. (A limit: among the terms applies to the whole query, so that search still
// covers every change listed.)
func ListChanges(ctx context.Context, c Client, terms []string) ([]Change, error) {
	var (
		wg             sync.WaitGroup
		submittable    []Change
		submittableErr error
	)
	// The terms go in parentheses so that an OR among them can't take in the rest. Only open
	// changes can be submitted, and Gerrit works out is:submittable change by change: without
	// status:open, a search for merged changes would go through every one on the server.
	wg.Go(func() {
		query := append(append(append([]string{"("}, terms...), ")"), "status:open", "is:submittable")
		submittable, submittableErr = queryChanges(ctx, c, query, nil)
	})
	// The files are only for the patch set's size (countSize).
	changes, err := queryChanges(ctx, c, terms, []string{currentPatchSet, "--files", "--all-reviewers"})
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
		if ps := changes[i].CurrentPatchSet; ps != nil {
			ps.Files = nil
		}
	}
	return changes, nil
}

// State says where the change stands: Merged, Abandoned, WIP, Ready (it can be submitted)
// or Not ready. Ready is known only for changes from ListChanges.
func (ch Change) State() string {
	switch {
	case ch.Status == statusMerged:
		return "Merged"
	case ch.Status == statusAbandoned:
		return "Abandoned"
	case ch.WIP:
		return "WIP"
	case ch.Submittable:
		return "Ready"
	default:
		return "Not ready"
	}
}

// Size is the patch set's size as the web UI names it, from the lines it adds and removes:
// XS (under 10), S (under 50), M (under 250), L (under 1000) or XL. Gerrit gives
// SizeDeletions as a negative number.
func (ps *PatchSet) Size() string {
	switch lines := ps.SizeInsertions - ps.SizeDeletions; {
	case lines < 10:
		return "XS"
	case lines < 50:
		return "S"
	case lines < 250:
		return "M"
	case lines < 1000:
		return "L"
	default:
		return "XL"
	}
}

// Voter is one account's vote on a label.
type Voter struct {
	Account Account
	Value   int
}

// LabelVoters are the votes on one label, highest first.
type LabelVoters struct {
	Label  string
	Voters []Voter
}

// Voters are the patch set's non-zero votes with who cast them, by label name as the web UI
// sorts them (Gerrit's own order differs between versions).
func (ps *PatchSet) Voters() []LabelVoters {
	var labels []LabelVoters
	for _, a := range ps.Approvals {
		v, err := strconv.Atoi(a.Value)
		// SUBM records who submitted the change; it isn't a label.
		if err != nil || v == 0 || a.Type == "SUBM" {
			continue
		}
		i := slices.IndexFunc(labels, func(l LabelVoters) bool { return l.Label == a.Type })
		if i < 0 {
			labels = append(labels, LabelVoters{Label: a.Type})
			i = len(labels) - 1
		}
		labels[i].Voters = append(labels[i].Voters, Voter{Account: a.By, Value: v})
	}
	for i := range labels {
		slices.SortStableFunc(labels[i].Voters, func(a, b Voter) int { return b.Value - a.Value })
	}
	slices.SortFunc(labels, func(a, b LabelVoters) int { return strings.Compare(a.Label, b.Label) })
	return labels
}

// Vote is account's vote on label in the patch set; 0 when it hasn't voted.
func (ps *PatchSet) Vote(label string, account Account) int {
	if ps == nil {
		return 0
	}
	for _, a := range ps.Approvals {
		if a.Type == label && a.By.Same(account) {
			if v, err := strconv.Atoi(a.Value); err == nil {
				return v
			}
		}
	}
	return 0
}
