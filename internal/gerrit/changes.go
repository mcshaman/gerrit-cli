package gerrit

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// ErrNotFound is returned when a change or other object doesn't exist or isn't visible.
var ErrNotFound = errors.New("not found")

// Account identifies a person as Gerrit's query output describes them.
type Account struct {
	Name     string `json:"name,omitempty"`
	Email    string `json:"email,omitempty"`
	Username string `json:"username,omitempty"`
}

// Display returns the best name to show for the account.
func (a Account) Display() string {
	switch {
	case a.Name != "":
		return a.Name
	case a.Username != "":
		return a.Username
	default:
		return a.Email
	}
}

// Same reports whether a and b are the same account: by username, else email, else name.
func (a Account) Same(b Account) bool {
	switch {
	case a.Username != "" || b.Username != "":
		return a.Username == b.Username
	case a.Email != "" || b.Email != "":
		return a.Email == b.Email
	default:
		return a.Name == b.Name
	}
}

// Approval is a vote on a label.
type Approval struct {
	Type      string  `json:"type"`
	Value     string  `json:"value"`
	By        Account `json:"by"`
	GrantedOn int64   `json:"grantedOn,omitempty"`
}

// FileChange is one file touched by a patch set.
type FileChange struct {
	File       string `json:"file"`
	Type       string `json:"type"`
	Insertions int    `json:"insertions"`
	Deletions  int    `json:"deletions"`
}

// PatchSet is a revision of a change.
type PatchSet struct {
	Number         int          `json:"number"`
	Revision       string       `json:"revision"`
	Ref            string       `json:"ref"`
	Uploader       Account      `json:"uploader"`
	Author         Account      `json:"author"`
	CreatedOn      int64        `json:"createdOn"`
	Parents        []string     `json:"parents,omitempty"`
	Kind           string       `json:"kind,omitempty"`
	Approvals      []Approval   `json:"approvals,omitempty"`
	Files          []FileChange `json:"files,omitempty"`
	SizeInsertions int          `json:"sizeInsertions"`
	SizeDeletions  int          `json:"sizeDeletions"`
}

// ChangedFiles are the patch set's files without Gerrit's special entries for the commit
// message, merge list and patch-set-level comments, whose names start with a slash.
func (ps *PatchSet) ChangedFiles() []FileChange {
	var files []FileChange
	for _, f := range ps.Files {
		if !strings.HasPrefix(f.File, "/") {
			files = append(files, f)
		}
	}
	return files
}

// tidy sorts the approvals by label, keeping Gerrit's order within one, so output doesn't
// change from one query to the next (Gerrit stores vote times to the second and lists
// votes cast in the same second in any order), and fixes the size.
func (ps *PatchSet) tidy() {
	slices.SortStableFunc(ps.Approvals, func(a, b Approval) int { return strings.Compare(a.Type, b.Type) })
	ps.countSize()
}

// countSize sets the patch set's totals from its files, when the query asked for them
// (--files), leaving out the commit message.
//
// compat: Gerrit < 3.15 counts the commit message in sizeInsertions; 3.15 doesn't. When
// every supported Gerrit is 3.15 or newer, Gerrit's own totals are right and this can go.
func (ps *PatchSet) countSize() {
	if len(ps.Files) == 0 {
		return
	}
	ps.SizeInsertions, ps.SizeDeletions = 0, 0
	for _, f := range ps.ChangedFiles() {
		ps.SizeInsertions += f.Insertions
		ps.SizeDeletions += f.Deletions
	}
}

// Comment is a message on a change.
type Comment struct {
	Timestamp int64   `json:"timestamp"`
	Reviewer  Account `json:"reviewer"`
	Message   string  `json:"message"`
}

// Change is a change as returned by the query command. Field names follow Gerrit's.
type Change struct {
	Number          int        `json:"number"`
	ID              string     `json:"id"`
	Project         string     `json:"project"`
	Branch          string     `json:"branch"`
	Topic           string     `json:"topic,omitempty"`
	Hashtags        []string   `json:"hashtags,omitempty"`
	Subject         string     `json:"subject"`
	Owner           Account    `json:"owner"`
	URL             string     `json:"url"`
	CommitMessage   string     `json:"commitMessage,omitempty"`
	Status          string     `json:"status"`
	Open            bool       `json:"open"`
	WIP             bool       `json:"wip,omitempty"`
	CreatedOn       int64      `json:"createdOn"`
	LastUpdated     int64      `json:"lastUpdated"`
	CurrentPatchSet *PatchSet  `json:"currentPatchSet,omitempty"`
	PatchSets       []PatchSet `json:"patchSets,omitempty"`
	Comments        []Comment  `json:"comments,omitempty"`
	AllReviewers    []Account  `json:"allReviewers,omitempty"`
	// DependsOn is the change the current patch set is built on (several for a merge
	// commit); NeededBy are the changes built on the current patch set.
	DependsOn []Dependency `json:"dependsOn,omitempty"`
	NeededBy  []Dependency `json:"neededBy,omitempty"`
	// Submittable is filled in by ListChanges and RelationChain only.
	Submittable bool `json:"submittable,omitempty"`
	// Mergeable is filled in by GetChange, for open changes only: false when the change
	// conflicts with its branch. It stays nil when the server doesn't compute mergeability
	// (change.mergeabilityComputationBehavior, NEVER by default).
	Mergeable *bool `json:"mergeable,omitempty"`
}

// Dependency is a patch set a change is built on, or that is built on it.
type Dependency struct {
	ID       string `json:"id"`
	Number   int    `json:"number"`
	Revision string `json:"revision"`
	Ref      string `json:"ref"`
	// IsCurrentPatchSet is false when a change is built on a patch set its parent has
	// since replaced: the web UI's "Not current". Only set in DependsOn.
	IsCurrentPatchSet bool `json:"isCurrentPatchSet,omitempty"`
}

// PatchSet is the dependency's patch set number, from its ref; 0 when the ref doesn't say.
func (d Dependency) PatchSet() int {
	i := strings.LastIndex(d.Ref, "/")
	n, err := strconv.Atoi(d.Ref[i+1:])
	if err != nil {
		return 0
	}
	return n
}

// QueryChanges runs a change query. terms are Gerrit search operators such as
// "status:open" or Term("owner", "Alice Example"). With details, each change includes its
// current patch set, files, approvals, comments, reviewers and commit message.
func QueryChanges(ctx context.Context, c Client, terms []string, details bool) ([]Change, error) {
	var options []string
	if details {
		options = detailOptions
	}
	return queryChanges(ctx, c, terms, options)
}

// currentPatchSet is the query option that includes each change's current patch set.
const currentPatchSet = "--current-patch-set"

// detailOptions are the query options that fill in a change's details.
var detailOptions = []string{
	currentPatchSet, "--files", "--comments", "--all-reviewers", "--commit-message", "--dependencies",
}

func queryChanges(ctx context.Context, c Client, terms, options []string) ([]Change, error) {
	if len(terms) == 0 {
		return nil, errors.New("query changes: no search terms")
	}
	args := append([]string{"query", "--format=JSON"}, options...)
	// "--" ends the options, so a negated term such as "-is:wip" isn't taken for one.
	args = append(args, "--")
	args = append(args, terms...)
	out, err := c.Run(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("query changes: %w", err)
	}
	return parseQuery(out)
}

// QueryError is an error Gerrit reports in a query's reply, such as a search operator the
// server doesn't support.
type QueryError struct {
	Message string
}

func (e *QueryError) Error() string {
	return "query changes: " + e.Message
}

func parseQuery(out []byte) ([]Change, error) {
	changes := []Change{}
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var kind struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(line, &kind); err != nil {
			return nil, fmt.Errorf("query changes: unexpected reply: %w", err)
		}
		switch kind.Type {
		case "stats":
			continue
		case "error":
			return nil, &QueryError{Message: kind.Message}
		}
		var ch Change
		if err := json.Unmarshal(line, &ch); err != nil {
			return nil, fmt.Errorf("query changes: unexpected reply: %w", err)
		}
		if ch.CurrentPatchSet != nil {
			ch.CurrentPatchSet.tidy()
		}
		for i := range ch.PatchSets {
			ch.PatchSets[i].tidy()
		}
		changes = append(changes, ch)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("query changes: %w", err)
	}
	return changes, nil
}

// GetChange returns one change with details. id is a change number or a Change-Id. An open
// change's Mergeable comes from an is:mergeable search alongside the main query, when the
// server supports that operator.
func GetChange(ctx context.Context, c Client, id string) (Change, error) {
	if err := checkID(id); err != nil {
		return Change{}, err
	}
	var (
		wg           sync.WaitGroup
		mergeable    []Change
		mergeableErr error
	)
	wg.Go(func() {
		mergeable, mergeableErr = queryChanges(ctx, c, []string{"change:" + id, "is:mergeable"}, nil)
	})
	ch, err := findChange(ctx, c, id, detailOptions)
	wg.Wait()
	var ambiguous *AmbiguousError
	switch {
	case errors.As(err, &ambiguous):
		// The caller may still pick one of them.
		if err := markMergeable(ambiguous.Changes, mergeable, mergeableErr); err != nil {
			return Change{}, err
		}
		return Change{}, err
	case err != nil:
		return Change{}, err
	}
	changes := []Change{ch}
	if err := markMergeable(changes, mergeable, mergeableErr); err != nil {
		return Change{}, err
	}
	return changes[0], nil
}

// markMergeable sets Mergeable on each open change in changes: true when it is among
// mergeable, the changes an is:mergeable search found. searchErr is that search's error;
// when it says the server doesn't support the operator, Mergeable stays unknown.
func markMergeable(changes, mergeable []Change, searchErr error) error {
	var queryErr *QueryError
	if errors.As(searchErr, &queryErr) && strings.Contains(queryErr.Message, "is:mergeable") {
		return nil
	}
	for i := range changes {
		ch := &changes[i]
		if !ch.Open {
			continue
		}
		if searchErr != nil {
			return fmt.Errorf("check whether change %d merges: %w", ch.Number, searchErr)
		}
		ok := slices.ContainsFunc(mergeable, func(m Change) bool { return m.Number == ch.Number })
		ch.Mergeable = &ok
	}
	return nil
}

// Statuses are the change's statuses as the web UI's change view shows them: Merged or
// Abandoned for a closed change; for an open one Merge Conflict and Work in Progress, as
// they apply, or else Active. Merge Conflict needs Mergeable, which GetChange fills in.
func (ch Change) Statuses() []string {
	switch ch.Status {
	case statusMerged:
		return []string{"Merged"}
	case statusAbandoned:
		return []string{"Abandoned"}
	}
	var statuses []string
	if ch.Mergeable != nil && !*ch.Mergeable {
		statuses = append(statuses, "Merge Conflict")
	}
	if ch.WIP {
		statuses = append(statuses, "Work in Progress")
	}
	if len(statuses) == 0 {
		statuses = append(statuses, "Active")
	}
	return statuses
}

// Values of Change.Status for closed changes.
const (
	statusMerged    = "MERGED"
	statusAbandoned = "ABANDONED"
)

// AmbiguousError is returned when a Change-Id names several changes: one change can be
// cherry-picked to other branches, or even projects, keeping its Change-Id.
type AmbiguousError struct {
	ID      string
	Changes []Change // queried with the options asked for
}

func (e *AmbiguousError) Error() string {
	numbers := make([]string, len(e.Changes))
	for i, ch := range e.Changes {
		numbers[i] = fmt.Sprintf("%d (%s, %s)", ch.Number, ch.Project, ch.Branch)
	}
	return fmt.Sprintf("change %s matches %d changes: %s; use a change number",
		e.ID, len(e.Changes), strings.Join(numbers, ", "))
}

// Narrow keeps the changes in project, then, if that leaves several, those on branch.
// An empty project or branch doesn't narrow.
func Narrow(changes []Change, project, branch string) []Change {
	keep := func(in []Change, ok func(Change) bool) []Change {
		var out []Change
		for _, ch := range in {
			if ok(ch) {
				out = append(out, ch)
			}
		}
		return out
	}
	if project != "" {
		changes = keep(changes, func(ch Change) bool { return ch.Project == project })
	}
	if branch != "" && len(changes) > 1 {
		changes = keep(changes, func(ch Change) bool { return ch.Branch == branch })
	}
	return changes
}

// findChange returns the one change id names, queried with options.
func findChange(ctx context.Context, c Client, id string, options []string) (Change, error) {
	if err := checkID(id); err != nil {
		return Change{}, err
	}
	changes, err := queryChanges(ctx, c, []string{"change:" + id}, options)
	if err != nil {
		return Change{}, err
	}
	switch len(changes) {
	case 0:
		return Change{}, fmt.Errorf("change %s: %w", id, ErrNotFound)
	case 1:
		return changes[0], nil
	default:
		return Change{}, &AmbiguousError{ID: id, Changes: changes}
	}
}

// checkID returns an error when id can't be a change number or Change-Id, so it can't add
// search terms of its own.
func checkID(id string) error {
	if id == "" || strings.ContainsAny(id, " \t\"") {
		return fmt.Errorf("%q is not a change number or Change-Id", id)
	}
	return nil
}

// Term builds a search operator, quoting the value when it holds spaces, quotes or
// brackets, e.g. Term("owner", "Alice Example") is `owner:"Alice Example"`.
func Term(operator, value string) string {
	if value != "" && !strings.ContainsAny(value, " \t\"'(){}") {
		return operator + ":" + value
	}
	return operator + `:"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value) + `"`
}

// ChangeFilter describes a change search in terms of common fields.
type ChangeFilter struct {
	Owner    string
	Reviewer string
	Project  string
	Branch   string
	Topic    string
	Status   string   // open, merged, abandoned, closed or all; empty means open
	Limit    int      // 0 means the server's limit
	Extra    []string // raw search operators, added as given
}

// Terms turns the filter into search operators for QueryChanges.
func (f ChangeFilter) Terms() ([]string, error) {
	var terms []string
	switch f.Status {
	case "", "open":
		terms = append(terms, "status:open")
	case "merged", "abandoned", "closed":
		terms = append(terms, "status:"+f.Status)
	case "all":
	default:
		return nil, fmt.Errorf("unknown status %q: use open, merged, abandoned, closed or all", f.Status)
	}
	for _, t := range []struct{ op, value string }{
		{"owner", f.Owner}, {"reviewer", f.Reviewer}, {"project", f.Project},
		{"branch", f.Branch}, {"topic", f.Topic},
	} {
		if t.value != "" {
			terms = append(terms, Term(t.op, t.value))
		}
	}
	terms = append(terms, f.Extra...)
	if len(terms) == 0 {
		// "all" with nothing else: Gerrit needs at least one search operator.
		terms = append(terms, "(status:open OR status:closed)")
	}
	if f.Limit < 0 {
		return nil, fmt.Errorf("limit %d is negative", f.Limit)
	}
	if f.Limit > 0 {
		terms = append(terms, "limit:"+strconv.Itoa(f.Limit))
	}
	return terms, nil
}

// FindByChangeIDs returns the changes in project with any of the Change-Ids, in one query.
func FindByChangeIDs(ctx context.Context, c Client, project string, ids []string) ([]Change, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	alternatives := make([]string, len(ids))
	for i, id := range ids {
		if id == "" || strings.ContainsAny(id, " \t\"()") {
			return nil, fmt.Errorf("%q is not a Change-Id", id)
		}
		alternatives[i] = "change:" + id
	}
	terms := []string{"(" + strings.Join(alternatives, " OR ") + ")"}
	if project != "" {
		terms = append([]string{Term("project", project)}, terms...)
	}
	return queryChanges(ctx, c, terms, nil)
}
