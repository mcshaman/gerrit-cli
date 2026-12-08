package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

// ErrNoUpstream is returned when the current branch doesn't track a remote branch.
var ErrNoUpstream = errors.New("the current branch has no upstream branch")

// ErrOldGit is returned by MergeTree when git is older than 2.38, which added
// merge-tree --write-tree.
var ErrOldGit = errors.New("checking for conflicts needs git 2.38 or later: update git")

// Git runs git in the user's repository. Commands use it, never exec, so tests can fake it.
type Git interface {
	// RemoteURL returns the URL of the named remote.
	RemoteURL(ctx context.Context, name string) (string, error)
	// Upstream returns the remote and branch the current branch tracks, or ErrNoUpstream.
	Upstream(ctx context.Context) (Upstream, error)
	// BranchTip returns the commit the local branch points at, or "" when it doesn't exist.
	BranchTip(ctx context.Context, name string) (string, error)
	// Head returns HEAD's commit and the Change-Id in its message.
	Head(ctx context.Context) (Head, error)
	// Log returns HEAD and its first-parent ancestors, nearest first, at most n of them.
	Log(ctx context.Context, n int) ([]Head, error)
	// DefaultBranch returns the remote's default branch, as its HEAD names it (set by
	// git clone, or git remote set-head), e.g. "master"; "" when it isn't known.
	DefaultBranch(ctx context.Context, remote string) (string, error)
	// Commit returns the commit rev names, e.g. FETCH_HEAD.
	Commit(ctx context.Context, rev string) (string, error)
	// MergeTree merges commit into base in memory, touching neither the working tree nor
	// any branch, and returns the files that conflict: none when it merges cleanly.
	MergeTree(ctx context.Context, base, commit string) ([]string, error)
	// IsAncestor reports whether commit a is an ancestor of commit b, or b itself.
	IsAncestor(ctx context.Context, a, b string) (bool, error)
	// MergeBase returns the best common ancestor of commits a and b.
	MergeBase(ctx context.Context, a, b string) (string, error)
	// ChangedFiles lists the files that differ between commits from and to.
	ChangedFiles(ctx context.Context, from, to string) ([]string, error)
	// ProjectConfig fetches Gerrit's project.config from refs/meta/config of the
	// repository at source, a remote name or URL.
	ProjectConfig(ctx context.Context, source string) (string, error)
	// Run runs git with args, passing its output through, for commands the user watches
	// (push, fetch, switch).
	Run(ctx context.Context, stdout, stderr io.Writer, args ...string) error
	// CommandLine returns git with args as a user could paste it into a shell.
	CommandLine(args ...string) string
}

// Upstream is the remote branch a local branch tracks.
type Upstream struct {
	Remote string // remote name, e.g. "origin"
	Branch string // branch on the remote, without "refs/heads/", e.g. "main"
}

// Head is a commit: the one checked out, or one of its ancestors (Log).
type Head struct {
	Commit   string
	ChangeID string // the Change-Id trailer Gerrit adds to commit messages; "" when there is none
}

// Local is Git for the repository in Dir, or the current directory when Dir is empty.
type Local struct {
	Dir string
}

// RemoteURL implements Git.
func (l Local) RemoteURL(ctx context.Context, name string) (string, error) {
	out, err := l.output(ctx, "remote", "get-url", "--", name)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// Upstream implements Git.
func (l Local) Upstream(ctx context.Context) (Upstream, error) {
	head, err := l.output(ctx, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		// A detached HEAD has no branch, so no upstream either.
		return Upstream{}, ErrNoUpstream
	}
	out, err := l.output(ctx,
		"for-each-ref",
		"--format=%(upstream:remotename)%00%(upstream:remoteref)",
		"--",
		strings.TrimSpace(head),
	)
	if err != nil {
		return Upstream{}, err
	}
	remote, ref, _ := strings.Cut(strings.TrimSpace(out), "\x00")
	branch, isBranch := strings.CutPrefix(ref, "refs/heads/")
	if remote == "" || !isBranch || branch == "" {
		return Upstream{}, ErrNoUpstream
	}
	return Upstream{Remote: remote, Branch: branch}, nil
}

// BranchTip implements Git.
func (l Local) BranchTip(ctx context.Context, name string) (string, error) {
	out, err := l.output(ctx, "for-each-ref", "--format=%(objectname)", "--", "refs/heads/"+name)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// Head implements Git.
func (l Local) Head(ctx context.Context) (Head, error) {
	commits, err := l.Log(ctx, 1)
	if err != nil {
		return Head{}, err
	}
	return commits[0], nil
}

// Log implements Git.
func (l Local) Log(ctx context.Context, n int) ([]Head, error) {
	out, err := l.output(ctx,
		"log",
		"--first-parent",
		"--max-count="+strconv.Itoa(max(n, 1)),
		"--format=%H%x00%(trailers:key=Change-Id,valueonly)%x1e",
		"HEAD",
		"--",
	)
	if err != nil {
		return nil, err
	}
	var commits []Head
	for record := range strings.SplitSeq(out, "\x1e") {
		commit, trailers, _ := strings.Cut(strings.TrimSpace(record), "\x00")
		if commit != "" {
			commits = append(commits, Head{Commit: commit, ChangeID: lastChangeID(trailers)})
		}
	}
	if len(commits) == 0 {
		return nil, errors.New("git log: no commits")
	}
	return commits, nil
}

// DefaultBranch implements Git.
func (l Local) DefaultBranch(ctx context.Context, remote string) (string, error) {
	if err := checkName("remote", remote); err != nil {
		return "", err
	}
	out, err := l.output(ctx, "symbolic-ref", "--quiet", "--", "refs/remotes/"+remote+"/HEAD")
	if err != nil {
		// Not set, which git reports with exit status 1 and no message.
		return "", nil //nolint:nilerr // an unknown default branch isn't an error
	}
	branch, _ := strings.CutPrefix(strings.TrimSpace(out), "refs/remotes/"+remote+"/")
	return branch, nil
}

// Commit implements Git.
func (l Local) Commit(ctx context.Context, rev string) (string, error) {
	out, err := l.output(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("find commit %s: %w", rev, err)
	}
	return strings.TrimSpace(out), nil
}

// MergeTree implements Git.
func (l Local) MergeTree(ctx context.Context, base, commit string) ([]string, error) {
	cmd := l.command(ctx, []string{
		"merge-tree", "--write-tree", "-z", "--name-only", "--no-messages", "--end-of-options", base, commit,
	})
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return parseMergeTree(stdout.String(), stderr.String(), err)
}

// IsAncestor implements Git.
func (l Local) IsAncestor(ctx context.Context, a, b string) (bool, error) {
	cmd := l.command(ctx, []string{"merge-base", "--is-ancestor", "--end-of-options", a, b})
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return true, nil
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return false, nil
	case strings.TrimSpace(stderr.String()) != "":
		return false, fmt.Errorf("git merge-base: %s: %w", strings.TrimSpace(stderr.String()), err)
	default:
		return false, fmt.Errorf("git merge-base: %w", err)
	}
}

// MergeBase implements Git.
func (l Local) MergeBase(ctx context.Context, a, b string) (string, error) {
	out, err := l.output(ctx, "merge-base", "--end-of-options", a, b)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// ChangedFiles implements Git.
func (l Local) ChangedFiles(ctx context.Context, from, to string) ([]string, error) {
	out, err := l.output(ctx, "diff", "--name-only", "-z", "--no-renames", "--end-of-options", from, to, "--")
	if err != nil {
		return nil, err
	}
	var files []string
	for f := range strings.SplitSeq(out, "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

// ProjectConfig implements Git.
func (l Local) ProjectConfig(ctx context.Context, source string) (string, error) {
	if _, err := l.output(ctx, "fetch", "--quiet", "--no-tags", "--", source, "refs/meta/config"); err != nil {
		return "", err
	}
	return l.output(ctx, "cat-file", "blob", "FETCH_HEAD:project.config")
}

// parseMergeTree reads merge-tree -z --name-only --no-messages: the merged tree, then the
// conflicting files, each ending in NUL. It exits 1 on conflicts but also on some errors,
// which print nothing on stdout.
func parseMergeTree(stdout, stderr string, err error) ([]string, error) {
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil, nil
	case errors.As(err, &exit) && exit.ExitCode() == 1 && stdout != "":
	case strings.Contains(stderr, "write-tree"):
		// Before 2.38: "error: unknown option `write-tree'".
		return nil, ErrOldGit
	default:
		if msg := strings.TrimSpace(stderr); msg != "" {
			return nil, fmt.Errorf("git merge-tree: %s: %w", msg, err)
		}
		return nil, fmt.Errorf("git merge-tree: %w", err)
	}
	fields := strings.Split(stdout, "\x00")
	var files []string
	for _, f := range fields[1:] {
		if f != "" && !slices.Contains(files, f) {
			files = append(files, f)
		}
	}
	return files, nil
}

// lastChangeID is the last Change-Id among a commit's trailers, the one Gerrit uses.
func lastChangeID(trailers string) string {
	id := ""
	for line := range strings.Lines(trailers) {
		if v := strings.TrimSpace(line); v != "" {
			id = v
		}
	}
	return id
}

// Run implements Git.
func (l Local) Run(ctx context.Context, stdout, stderr io.Writer, args ...string) error {
	cmd := l.command(ctx, args)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git %s: %w", firstWord(args), err)
	}
	return nil
}

// CommandLine implements Git.
func (Local) CommandLine(args ...string) string {
	words := []string{"git"}
	for _, a := range args {
		words = append(words, shellQuote(a))
	}
	return strings.Join(words, " ")
}

func (l Local) output(ctx context.Context, args ...string) (string, error) {
	cmd := l.command(ctx, args)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return "", fmt.Errorf("git %s: %s: %w", firstWord(args), msg, err)
		}
		return "", fmt.Errorf("git %s: %w", firstWord(args), err)
	}
	return stdout.String(), nil
}

func (l Local) command(ctx context.Context, args []string) *exec.Cmd {
	// git and the argument list are fixed by this package; values come after "--" or
	// as option values, so they can't become options.
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // see above
	cmd.Dir = l.Dir
	return cmd
}

func firstWord(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

// shellQuote makes s a single word for a POSIX shell.
func shellQuote(s string) string {
	if s != "" && strings.IndexFunc(s, needsQuoting) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func needsQuoting(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return false
	}
	return !strings.ContainsRune("-_./:=@,+%^", r)
}
