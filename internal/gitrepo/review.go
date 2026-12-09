package gitrepo

import (
	"errors"
	"fmt"
	"strings"
)

// PushOptions are Gerrit's push options for a change upload.
type PushOptions struct {
	Topic     string
	Reviewers []string
	CC        []string
	Hashtags  []string
	WIP       bool // mark the change work in progress
	Ready     bool // mark the change ready for review
}

// PushArgs returns the git arguments that push HEAD to Gerrit for review on branch, e.g.
// push -o topic=x -- origin HEAD:refs/for/main.
func PushArgs(remote, branch string, o PushOptions) ([]string, error) {
	if err := checkName("remote", remote); err != nil {
		return nil, err
	}
	if err := checkName("branch", branch); err != nil {
		return nil, err
	}
	if o.WIP && o.Ready {
		return nil, errors.New("choose --wip or --ready, not both")
	}
	args := []string{"push"}
	add := func(key, value string) error {
		if value == "" || strings.ContainsAny(value, "\n\r") {
			return fmt.Errorf("%s %q: give a value on one line", key, value)
		}
		args = append(args, "-o", key+"="+value)
		return nil
	}
	if o.Topic != "" {
		if err := add("topic", o.Topic); err != nil {
			return nil, err
		}
	}
	for _, opt := range []struct {
		key    string
		values []string
	}{{"r", o.Reviewers}, {"cc", o.CC}, {"hashtag", o.Hashtags}} {
		for _, v := range opt.values {
			if err := add(opt.key, v); err != nil {
				return nil, err
			}
		}
	}
	if o.WIP {
		args = append(args, "-o", "wip")
	}
	if o.Ready {
		args = append(args, "-o", "ready")
	}
	return append(args, "--", remote, "HEAD:refs/for/"+branch), nil
}

// ChangeRef is where Gerrit keeps a patch set, e.g. refs/changes/45/12345/3.
func ChangeRef(change, patchSet int) string {
	return fmt.Sprintf("refs/changes/%02d/%d/%d", change%100, change, patchSet)
}

// ChangeBranch is the local branch a patch set is checked out to, e.g. change/12345/3.
func ChangeBranch(change, patchSet int) string {
	return fmt.Sprintf("change/%d/%d", change, patchSet)
}

// Checkout is a patch set to check out and the state of its local branch.
type Checkout struct {
	Remote   string
	Change   int
	PatchSet int
	Revision string // the patch set's commit
	Target   string // the change's branch, e.g. main
	Tip      string // commit of the local branch ChangeBranch(Change, PatchSet); "" if none
	Force    bool   // reset the local branch even if it has moved
}

// CheckoutArgs returns the git commands that check out a patch set. A branch that already
// points at the patch set is switched to; a missing one is fetched, with the change's branch
// so its remote-tracking branch is current, and created with that branch as its upstream, so
// a later push uploads a new patch set; a branch that has moved is left alone unless Force
// says to reset it.
func CheckoutArgs(c Checkout) ([][]string, error) {
	if err := checkName("remote", c.Remote); err != nil {
		return nil, err
	}
	branch := ChangeBranch(c.Change, c.PatchSet)
	if c.Tip != "" && c.Tip == c.Revision {
		return [][]string{{"switch", "--", branch}}, nil
	}
	if err := checkName("branch", c.Target); err != nil {
		return nil, err
	}
	create := "--create"
	if c.Tip != "" {
		if !c.Force {
			return nil, fmt.Errorf("%s has commits that aren't patch set %d: switch to it with "+
				"`git switch %s`, or pass --force to reset it to the patch set", branch, c.PatchSet, branch)
		}
		create = "--force-create"
	}
	return [][]string{
		// The change's branch comes along so git updates the remote-tracking branch the new
		// branch tracks; the patch set comes first, so it is what FETCH_HEAD names.
		{"fetch", "--", c.Remote, ChangeRef(c.Change, c.PatchSet), "refs/heads/" + c.Target},
		{"switch", create, branch, "FETCH_HEAD"},
		{"config", "branch." + branch + ".remote", c.Remote},
		{"config", "branch." + branch + ".merge", "refs/heads/" + c.Target},
	}, nil
}

// ConflictFetchArgs returns the git command that fetches a branch and a patch set, for a
// conflict check. The branch comes first, so it is what FETCH_HEAD names afterwards.
func ConflictFetchArgs(remote, branch string, change, patchSet int) ([]string, error) {
	if err := checkName("remote", remote); err != nil {
		return nil, err
	}
	if err := checkName("branch", branch); err != nil {
		return nil, err
	}
	return []string{
		"fetch", "--quiet", "--no-tags", "--", remote, "refs/heads/" + branch, ChangeRef(change, patchSet),
	}, nil
}

func checkName(what, name string) error {
	if name == "" || strings.HasPrefix(name, "-") || strings.ContainsAny(name, " \t\n") {
		return fmt.Errorf("%q is not a %s name", name, what)
	}
	return nil
}
