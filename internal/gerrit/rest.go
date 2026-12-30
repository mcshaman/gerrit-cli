package gerrit

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// REST is Gerrit's REST API, for what its SSH commands don't show or do. It is optional:
// commands use it only when the user has set up an HTTP access token.
type REST interface {
	// Get fetches path, relative to the authenticated API root (e.g. "changes/1"), and
	// returns the JSON body without Gerrit's ")]}'" prefix.
	Get(ctx context.Context, path string) ([]byte, error)
	// Post sends a request without a body to path, which changes something on the server,
	// and returns the reply as Get does.
	Post(ctx context.Context, path string) ([]byte, error)
	// PostCommand returns the curl command that does the same as Post(path), for the user to
	// read or run. It holds no token: curl asks for it.
	PostCommand(path string) (string, error)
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
	Number int    `json:"_number"`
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

// submitOptions are the options that include what submitStatus reads.
const submitOptions = "o=SUBMIT_REQUIREMENTS&o=DETAILED_LABELS&o=DETAILED_ACCOUNTS"

// GetSubmitStatus reads change's submit requirements, label votes and mergeability.
func GetSubmitStatus(ctx context.Context, r REST, change int) (SubmitStatus, error) {
	var (
		wg           sync.WaitGroup
		merges       bool
		mergeableErr error
	)
	wg.Go(func() {
		merges, mergeableErr = Mergeable(ctx, r, change)
	})
	body, err := r.Get(ctx, "changes/"+strconv.Itoa(change)+"?"+submitOptions)
	wg.Wait()
	if err != nil {
		return SubmitStatus{}, fmt.Errorf("get the submit requirements of change %d: %w", change, err)
	}
	var ch restChange
	if err := json.Unmarshal(body, &ch); err != nil {
		return SubmitStatus{}, fmt.Errorf("get the submit requirements of change %d: unexpected reply: %w", change, err)
	}

	status := ch.submitStatus()
	// Gerrit refuses to say for a closed change.
	if ch.Status == "NEW" {
		if mergeableErr != nil {
			return SubmitStatus{}, mergeableErr
		}
		status.Mergeable = &merges
	}
	return status, nil
}

// Mergeable reports whether the current patch set of change, an open one, merges into its
// branch without conflicts.
func Mergeable(ctx context.Context, r REST, change int) (bool, error) {
	body, err := r.Get(ctx, "changes/"+strconv.Itoa(change)+"/revisions/current/mergeable")
	if err != nil {
		return false, fmt.Errorf("check whether change %d merges: %w", change, err)
	}
	var m struct {
		Mergeable bool `json:"mergeable"`
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return false, fmt.Errorf("check whether change %d merges: unexpected reply: %w", change, err)
	}
	return m.Mergeable, nil
}

// maxPerRequest is how many changes GetSubmitStatuses asks for at once, which keeps the
// URL short enough for any server.
const maxPerRequest = 100

// GetSubmitStatuses reads the submit requirements and label votes of changes, by change
// number. Mergeable stays nil: it would take a request per change.
func GetSubmitStatuses(ctx context.Context, r REST, changes []int) (map[int]SubmitStatus, error) {
	statuses := make(map[int]SubmitStatus, len(changes))
	for batch := range slices.Chunk(changes, maxPerRequest) {
		terms := make([]string, len(batch))
		for i, n := range batch {
			terms[i] = "change:" + strconv.Itoa(n)
		}
		path := fmt.Sprintf("changes/?q=%s&n=%d&%s", strings.Join(terms, "+OR+"), len(batch), submitOptions)
		body, err := r.Get(ctx, path)
		if err != nil {
			return nil, fmt.Errorf("get the changes' submit requirements: %w", err)
		}
		var found []restChange
		if err := json.Unmarshal(body, &found); err != nil {
			return nil, fmt.Errorf("get the changes' submit requirements: unexpected reply: %w", err)
		}
		for _, ch := range found {
			statuses[ch.Number] = ch.submitStatus()
		}
	}
	return statuses, nil
}

// submitStatus is the change's submit requirements, votes and trigger labels.
func (ch restChange) submitStatus() SubmitStatus {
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
	return status
}
