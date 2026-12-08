package gerrit

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Action is what a review does to the change besides voting and commenting.
type Action string

// Actions a review can take.
const (
	NoAction Action = ""
	Abandon  Action = "abandon"
	Restore  Action = "restore"
	Submit   Action = "submit"
	// Rebase rebases the change onto the tip of its branch, as the web UI's Rebase button
	// does, creating a new patch set. Gerrit refuses when that would conflict.
	Rebase Action = "rebase"
)

// Review is a vote, comment or action on a change's current patch set.
type Review struct {
	Labels  []string // votes such as "Code-Review=+2"
	Message string
	Action  Action
}

// labelVote is a label name, "=", and a whole number with an optional sign.
var labelVote = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*=[+-]?[0-9]+$`)

// ResolveChange looks up a change by number or Change-Id, with its current patch set, so a
// write command can name exactly what it changes.
func ResolveChange(ctx context.Context, c Client, id string) (Change, error) {
	return findChange(ctx, c, id, []string{"--current-patch-set"})
}

// ResolveChangeWithPatchSets is ResolveChange plus every patch set, for commands that
// work with a patch set other than the current one.
func ResolveChangeWithPatchSets(ctx context.Context, c Client, id string) (Change, error) {
	return findChange(ctx, c, id, []string{"--current-patch-set", "--patch-sets"})
}

// Revision returns the commit of patch set number, or false when the change has none.
func (ch Change) Revision(number int) (string, bool) {
	for _, ps := range ch.PatchSets {
		if ps.Number == number {
			return ps.Revision, ps.Revision != ""
		}
	}
	return "", false
}

// ReviewArgs returns the review command for the change's current patch set.
func ReviewArgs(ch Change, r Review) ([]string, error) {
	if len(r.Labels) == 0 && r.Message == "" && r.Action == NoAction {
		return nil, fmt.Errorf("review change %d: nothing to do: give a --label or a --message", ch.Number)
	}
	revision, err := patchSetRef(ch)
	if err != nil {
		return nil, err
	}
	args := []string{"review"}
	// Gerrit 3.15 deprecates a bare change number without the project.
	if ch.Project != "" {
		args = append(args, "--project", ch.Project)
	}
	if r.Message != "" {
		args = append(args, "--message", r.Message)
	}
	for _, label := range r.Labels {
		if !labelVote.MatchString(label) {
			return nil, fmt.Errorf("label %q: use Name=value, e.g. Code-Review=+2", label)
		}
		args = append(args, "--label", label)
	}
	switch r.Action {
	case NoAction:
	case Abandon, Restore, Submit, Rebase:
		args = append(args, "--"+string(r.Action))
	default:
		return nil, fmt.Errorf("review change %d: unknown action %q", ch.Number, r.Action)
	}
	return append(args, revision), nil
}

// IgnoredVotes returns the votes in labels that the change doesn't show from you. Gerrit's
// review command silently skips a label the change doesn't have, so a review should be
// checked with this after it ran.
func IgnoredVotes(ctx context.Context, c Client, ch Change, labels []string) ([]string, error) {
	var ignored []string
	for _, label := range labels {
		terms := []string{
			"change:" + strconv.Itoa(ch.Number),
			"label:" + label + ",user=self",
		}
		changes, err := queryChanges(ctx, c, terms, nil)
		if err != nil {
			return nil, fmt.Errorf("check the vote %s: %w", label, err)
		}
		if len(changes) == 0 {
			ignored = append(ignored, label)
		}
	}
	return ignored, nil
}

// ReviewersArgs returns the set-reviewers command that adds and removes reviewers.
// Reviewers are account names, user names, email addresses or group names.
func ReviewersArgs(ch Change, add, remove []string) ([]string, error) {
	if len(add) == 0 && len(remove) == 0 {
		return nil, fmt.Errorf("change %d: no reviewers given", ch.Number)
	}
	args := []string{"set-reviewers"}
	for _, a := range add {
		if err := checkReviewer(a); err != nil {
			return nil, err
		}
		args = append(args, "--add", a)
	}
	for _, r := range remove {
		if err := checkReviewer(r); err != nil {
			return nil, err
		}
		args = append(args, "--remove", r)
	}
	return append(args, strconv.Itoa(ch.Number)), nil
}

// TopicArgs returns the set-topic command; an empty topic removes the change's topic.
func TopicArgs(ch Change, topic string) []string {
	args := []string{"set-topic", strconv.Itoa(ch.Number)}
	if topic == "" {
		return args
	}
	return append(args, "--topic", topic)
}

// RunWrite runs a write command built by one of the *Args functions. what describes it
// for the error message, e.g. "submit change 12".
func RunWrite(ctx context.Context, c Client, what string, args []string) error {
	if _, err := c.Run(ctx, args...); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

func checkReviewer(name string) error {
	if strings.TrimSpace(name) == "" || strings.HasPrefix(name, "-") {
		return fmt.Errorf("%q is not a reviewer: use an account or group name", name)
	}
	return nil
}

// patchSetRef is "<change>,<patch set>", how the review command names a revision.
func patchSetRef(ch Change) (string, error) {
	if ch.CurrentPatchSet == nil || ch.CurrentPatchSet.Number == 0 {
		return "", fmt.Errorf("change %d: the server didn't say which patch set is current", ch.Number)
	}
	return fmt.Sprintf("%d,%d", ch.Number, ch.CurrentPatchSet.Number), nil
}
