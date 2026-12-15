package gerrit

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"sync"
)

// REST reads Gerrit's REST API, for what its SSH commands don't show. It is optional:
// commands use it only when the user has set up an HTTP access token.
type REST interface {
	// Get fetches path, relative to the authenticated API root (e.g. "changes/1"), and
	// returns the JSON body without Gerrit's ")]}'" prefix.
	Get(ctx context.Context, path string) ([]byte, error)
}

// Requirement is a submit requirement and how the change stands with it.
type Requirement struct {
	Name string
	// Status is Gerrit's: SATISFIED, UNSATISFIED, OVERRIDDEN, FORCED or ERROR.
	// Requirements that don't apply to the change are left out.
	Status string
	// Labels are the labels its expressions use, in the order they first appear.
	Labels []string
}

// Satisfied reports whether the requirement lets the change be submitted.
func (r Requirement) Satisfied() bool {
	return r.Status == "SATISFIED" || r.Status == "OVERRIDDEN" || r.Status == "FORCED"
}

// SubmitStatus is what the web UI's change page shows under Submit Requirements and
// Trigger Votes.
type SubmitStatus struct {
	Requirements []Requirement
	// Votes are every label's non-zero votes on the current patch set, by label name.
	Votes map[string][]Voter
	// Triggers are the labels no requirement uses, applicable or not, sorted: votes that start automation
	// rather than gate submitting.
	Triggers []string
	// Mergeable is false when an open change conflicts with its branch; nil for a closed
	// change.
	Mergeable *bool
}

type restAccount struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Username string `json:"username"`
}

type restExpression struct {
	Expression string `json:"expression"`
}

type restChange struct {
	Status string `json:"status"`
	Labels map[string]struct {
		All []struct {
			restAccount
			Value int `json:"value"`
		} `json:"all"`
	} `json:"labels"`
	SubmitRequirements []struct {
		Name           string          `json:"name"`
		Status         string          `json:"status"`
		Submittability restExpression  `json:"submittability_expression_result"`
		Override       *restExpression `json:"override_expression_result"`
	} `json:"submit_requirements"`
}

// labelOperator finds the labels a submit requirement's expression uses, as the web UI
// does: label:Code-Review=MAX, label1:Verified=+1, label:"Code-Review"=+2.
var labelOperator = regexp.MustCompile(`label\d*:"?([\w-]+)`)

// GetSubmitStatus reads change's submit requirements, label votes and mergeability.
func GetSubmitStatus(ctx context.Context, r REST, change int) (SubmitStatus, error) {
	var (
		wg           sync.WaitGroup
		mergeable    []byte
		mergeableErr error
	)
	id := strconv.Itoa(change)
	wg.Go(func() {
		mergeable, mergeableErr = r.Get(ctx, "changes/"+id+"/revisions/current/mergeable")
	})
	body, err := r.Get(ctx, "changes/"+id+"?o=SUBMIT_REQUIREMENTS&o=DETAILED_LABELS&o=DETAILED_ACCOUNTS")
	wg.Wait()
	if err != nil {
		return SubmitStatus{}, fmt.Errorf("get the submit requirements of change %d: %w", change, err)
	}
	var ch restChange
	if err := json.Unmarshal(body, &ch); err != nil {
		return SubmitStatus{}, fmt.Errorf("get the submit requirements of change %d: unexpected reply: %w", change, err)
	}

	status := SubmitStatus{Votes: map[string][]Voter{}}
	used := map[string]bool{}
	for _, sr := range ch.SubmitRequirements {
		req := Requirement{Name: sr.Name, Status: sr.Status}
		expressions := []string{sr.Submittability.Expression}
		if sr.Override != nil {
			expressions = append(expressions, sr.Override.Expression)
		}
		for _, e := range expressions {
			for _, m := range labelOperator.FindAllStringSubmatch(e, -1) {
				if !slices.Contains(req.Labels, m[1]) {
					req.Labels = append(req.Labels, m[1])
				}
			}
		}
		// A label a requirement uses isn't a trigger even where the requirement doesn't apply.
		for _, l := range req.Labels {
			used[l] = true
		}
		if sr.Status != "NOT_APPLICABLE" {
			status.Requirements = append(status.Requirements, req)
		}
	}
	for label, info := range ch.Labels {
		if !used[label] {
			status.Triggers = append(status.Triggers, label)
		}
		for _, a := range info.All {
			if a.Value != 0 {
				account := Account{Name: a.Name, Email: a.Email, Username: a.Username}
				status.Votes[label] = append(status.Votes[label], Voter{Account: account, Value: a.Value})
			}
		}
		slices.SortStableFunc(status.Votes[label], func(a, b Voter) int { return b.Value - a.Value })
	}
	slices.Sort(status.Triggers)

	if ch.Status == "NEW" {
		if mergeableErr != nil {
			return SubmitStatus{}, fmt.Errorf("check whether change %d merges: %w", change, mergeableErr)
		}
		var m struct {
			Mergeable bool `json:"mergeable"`
		}
		if err := json.Unmarshal(mergeable, &m); err != nil {
			return SubmitStatus{}, fmt.Errorf("check whether change %d merges: unexpected reply: %w", change, err)
		}
		status.Mergeable = &m.Mergeable
	}
	return status, nil
}
