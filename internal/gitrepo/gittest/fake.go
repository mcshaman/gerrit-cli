// Package gittest provides a scripted gitrepo.Git for tests.
package gittest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/mcshaman/gerrit-cli/internal/gitrepo"
)

// Fake is a gitrepo.Git for a repository that exists only in memory. Run records every
// command and fails the ones it was told to, so a test sees exactly what would have run.
type Fake struct {
	mu       sync.Mutex
	Remotes  map[string]string // remote name to URL; none means not in a repository
	Tracking *gitrepo.Upstream // what the current branch tracks; nil means no upstream
	Branches map[string]string // local branch name to the commit it points at
	HEAD     gitrepo.Head      // the commit checked out; an empty Commit means none
	Parents  []gitrepo.Head    // HEAD's first-parent ancestors, nearest first
	// DefaultBranches are each remote's default branch (its HEAD); none means unknown.
	DefaultBranches map[string]string
	Revs            map[string]string // revision names such as FETCH_HEAD to the commit they name
	// Merges are the files merging a commit into a base conflict in, keyed by
	// MergeKey(base, commit); an empty list merges cleanly.
	Merges map[string][]string
	// Ancestors says, keyed by MergeKey(a, b), whether a is an ancestor of b; missing
	// means it isn't.
	Ancestors map[string]bool
	// MergeBases and Diffs are keyed by MergeKey(a, b): the common ancestor of a and b,
	// and the files that differ between them.
	MergeBases map[string]string
	Diffs      map[string][]string
	// Configs are project.config files by the remote name or URL they're fetched from;
	// a missing one fails, as a ref the user can't read does.
	Configs  map[string]string
	failures map[string]error
	calls    [][]string
}

// New returns a Fake that isn't in a repository.
func New() *Fake {
	return &Fake{
		Remotes:         map[string]string{},
		Branches:        map[string]string{},
		Revs:            map[string]string{},
		DefaultBranches: map[string]string{},
		Merges:          map[string][]string{},
		Ancestors:       map[string]bool{},
		MergeBases:      map[string]string{},
		Diffs:           map[string][]string{},
		Configs:         map[string]string{},
		failures:        map[string]error{},
	}
}

// Fail makes Run(args) return err.
func (f *Fake) Fail(err error, args ...string) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures[strings.Join(args, "\x00")] = err
	return f
}

// RemoteURL implements gitrepo.Git.
func (f *Fake) RemoteURL(_ context.Context, name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	url, ok := f.Remotes[name]
	if !ok {
		return "", fmt.Errorf("gittest: no remote %q", name)
	}
	return url, nil
}

// Upstream implements gitrepo.Git.
func (f *Fake) Upstream(context.Context) (gitrepo.Upstream, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Tracking == nil {
		return gitrepo.Upstream{}, gitrepo.ErrNoUpstream
	}
	return *f.Tracking, nil
}

// BranchTip implements gitrepo.Git.
func (f *Fake) BranchTip(_ context.Context, name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Branches[name], nil
}

// Head implements gitrepo.Git.
func (f *Fake) Head(context.Context) (gitrepo.Head, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.HEAD.Commit == "" {
		return gitrepo.Head{}, errors.New("gittest: no commit checked out")
	}
	return f.HEAD, nil
}

// Log implements gitrepo.Git.
func (f *Fake) Log(_ context.Context, n int) ([]gitrepo.Head, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.HEAD.Commit == "" {
		return nil, errors.New("gittest: no commit checked out")
	}
	commits := append([]gitrepo.Head{f.HEAD}, f.Parents...)
	return commits[:min(max(n, 1), len(commits))], nil
}

// DefaultBranch implements gitrepo.Git.
func (f *Fake) DefaultBranch(_ context.Context, remote string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.DefaultBranches[remote], nil
}

// Commit implements gitrepo.Git.
func (f *Fake) Commit(_ context.Context, rev string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	commit, ok := f.Revs[rev]
	if !ok {
		return "", fmt.Errorf("gittest: no commit %q", rev)
	}
	return commit, nil
}

// MergeKey is the Merges key for merging commit into base.
func MergeKey(base, commit string) string {
	return base + " " + commit
}

// MergeTree implements gitrepo.Git.
func (f *Fake) MergeTree(_ context.Context, base, commit string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	files, ok := f.Merges[MergeKey(base, commit)]
	if !ok {
		return nil, fmt.Errorf("gittest: no merge of %s into %s scripted", commit, base)
	}
	return slices.Clone(files), nil
}

// IsAncestor implements gitrepo.Git.
func (f *Fake) IsAncestor(_ context.Context, a, b string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return a == b || f.Ancestors[MergeKey(a, b)], nil
}

// MergeBase implements gitrepo.Git.
func (f *Fake) MergeBase(_ context.Context, a, b string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	base, ok := f.MergeBases[MergeKey(a, b)]
	if !ok {
		return "", fmt.Errorf("gittest: no merge base of %s and %s scripted", a, b)
	}
	return base, nil
}

// ChangedFiles implements gitrepo.Git.
func (f *Fake) ChangedFiles(_ context.Context, from, to string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	files, ok := f.Diffs[MergeKey(from, to)]
	if !ok {
		return nil, fmt.Errorf("gittest: no diff of %s and %s scripted", from, to)
	}
	return slices.Clone(files), nil
}

// ProjectConfig implements gitrepo.Git.
func (f *Fake) ProjectConfig(_ context.Context, source string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cfg, ok := f.Configs[source]
	if !ok {
		return "", fmt.Errorf("gittest: can't read refs/meta/config of %s", source)
	}
	return cfg, nil
}

// Run implements gitrepo.Git. It writes nothing; it only records the command.
func (f *Fake) Run(_ context.Context, _, _ io.Writer, args ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, slices.Clone(args))
	return f.failures[strings.Join(args, "\x00")]
}

// CommandLine implements gitrepo.Git.
func (*Fake) CommandLine(args ...string) string {
	return gitrepo.Local{}.CommandLine(args...)
}

// Calls returns the commands Run was given, in order.
func (f *Fake) Calls() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}
