package gitrepo_test

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gitrepo"
	"github.com/mcshaman/gerrit-cli/internal/gitrepo/gittest"
)

// The fake must keep matching the interface the CLI uses.
var _ gitrepo.Git = (*gittest.Fake)(nil)

// newRepo creates a repository with one commit on main, tracking origin/main.
func newRepo(t *testing.T) gitrepo.Local {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "--quiet", "--initial-branch", "main")
	git("-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false",
		"commit", "--quiet", "--allow-empty", "-m", "First")
	git("remote", "add", "origin", "ssh://review.example.com:29418/demo")
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	git("branch", "--set-upstream-to", "origin/main")
	return gitrepo.Local{Dir: dir}
}

func TestLocalRemoteURL(t *testing.T) {
	repo := newRepo(t)
	got, err := repo.RemoteURL(t.Context(), "origin")
	if err != nil || got != "ssh://review.example.com:29418/demo" {
		t.Fatalf("RemoteURL(origin) = %q, %v", got, err)
	}
	if _, err := repo.RemoteURL(t.Context(), "missing"); err == nil {
		t.Fatal("RemoteURL(missing) error = nil")
	}
}

func TestLocalUpstream(t *testing.T) {
	repo := newRepo(t)
	got, err := repo.Upstream(t.Context())
	if err != nil || got != (gitrepo.Upstream{Remote: "origin", Branch: "main"}) {
		t.Fatalf("Upstream() = %+v, %v; want origin main", got, err)
	}

	var discard bytes.Buffer
	if err := repo.Run(t.Context(), &discard, &discard, "switch", "--quiet", "--create", "topic", "--no-track"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Upstream(t.Context()); !errors.Is(err, gitrepo.ErrNoUpstream) {
		t.Fatalf("Upstream() on a branch without one: error = %v, want ErrNoUpstream", err)
	}
	if err := repo.Run(t.Context(), &discard, &discard, "switch", "--quiet", "--detach"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Upstream(t.Context()); !errors.Is(err, gitrepo.ErrNoUpstream) {
		t.Fatalf("Upstream() on a detached HEAD: error = %v, want ErrNoUpstream", err)
	}
}

func TestLocalBranchTip(t *testing.T) {
	repo := newRepo(t)
	tip, err := repo.BranchTip(t.Context(), "main")
	if err != nil || len(tip) != 40 {
		t.Fatalf("BranchTip(main) = %q, %v; want a commit", tip, err)
	}
	if tip, err := repo.BranchTip(t.Context(), "change/1/1"); err != nil || tip != "" {
		t.Fatalf("BranchTip(missing) = %q, %v; want none", tip, err)
	}
}

func TestLocalRun(t *testing.T) {
	repo := newRepo(t)
	var stdout, stderr bytes.Buffer
	if err := repo.Run(t.Context(), &stdout, &stderr, "rev-parse", "--abbrev-ref", "HEAD"); err != nil || stdout.String() != "main\n" {
		t.Fatalf("Run(rev-parse) = %q, %v", stdout.String(), err)
	}
	err := repo.Run(t.Context(), &stdout, &stderr, "switch", "no-such-branch")
	if err == nil || !strings.HasPrefix(err.Error(), "git switch: ") || stderr.Len() == 0 {
		t.Fatalf("Run(switch missing) error = %v, stderr %q; want git's own message passed through", err, stderr.String())
	}
}

func TestLocalCommandLine(t *testing.T) {
	got := gitrepo.Local{}.CommandLine("push", "-o", "topic=login fix", "-o", "r=O'Brien", "--", "origin", "HEAD:refs/for/main")
	want := `git push -o 'topic=login fix' -o 'r=O'\''Brien' -- origin HEAD:refs/for/main`
	if got != want {
		t.Fatalf("CommandLine() = %s, want %s", got, want)
	}
}

func TestLocalHead(t *testing.T) {
	repo := newRepo(t)
	head, err := repo.Head(t.Context())
	if err != nil || len(head.Commit) != 40 || head.ChangeID != "" {
		t.Fatalf("Head() without a Change-Id = %+v, %v", head, err)
	}

	// Gerrit uses the last Change-Id when a message has more than one.
	var discard bytes.Buffer
	msg := "Add a progress bar\n\nChange-Id: I1111111111111111111111111111111111111111\n" +
		"Change-Id: I2222222222222222222222222222222222222222\n"
	err = repo.Run(t.Context(), &discard, &discard,
		"-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false",
		"commit", "--quiet", "--allow-empty", "-m", msg)
	if err != nil {
		t.Fatal(err)
	}
	head, err = repo.Head(t.Context())
	if err != nil || head.ChangeID != "I2222222222222222222222222222222222222222" {
		t.Fatalf("Head() = %+v, %v; want the last Change-Id", head, err)
	}

	if _, err := (gitrepo.Local{Dir: t.TempDir()}).Head(t.Context()); err == nil {
		t.Fatal("Head() outside a repository: error = nil")
	}
}

func TestLocalLog(t *testing.T) {
	repo := newRepo(t)
	var discard bytes.Buffer
	err := repo.Run(t.Context(), &discard, &discard,
		"-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false",
		"commit", "--quiet", "--allow-empty", "-m", "Second\n\nChange-Id: I2222222222222222222222222222222222222222\n")
	if err != nil {
		t.Fatal(err)
	}
	commits, err := repo.Log(t.Context(), 5)
	if err != nil || len(commits) != 2 {
		t.Fatalf("Log(5) = %+v, %v; want both commits", commits, err)
	}
	if commits[0].ChangeID != "I2222222222222222222222222222222222222222" || commits[1].ChangeID != "" {
		t.Fatalf("Log(5) = %+v, want HEAD's Change-Id first", commits)
	}
	if commits, err := repo.Log(t.Context(), 1); err != nil || len(commits) != 1 {
		t.Fatalf("Log(1) = %+v, %v", commits, err)
	}
	if _, err := (gitrepo.Local{Dir: t.TempDir()}).Log(t.Context(), 1); err == nil {
		t.Fatal("Log() outside a repository: error = nil")
	}
}

func TestLocalDefaultBranch(t *testing.T) {
	repo := newRepo(t)
	if got, err := repo.DefaultBranch(t.Context(), "origin"); err != nil || got != "" {
		t.Fatalf("DefaultBranch() before it's set = %q, %v; want unknown", got, err)
	}
	var discard bytes.Buffer
	if err := repo.Run(t.Context(), &discard, &discard, "remote", "set-head", "origin", "main"); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.DefaultBranch(t.Context(), "origin"); err != nil || got != "main" {
		t.Fatalf("DefaultBranch() = %q, %v; want main", got, err)
	}
	if _, err := repo.DefaultBranch(t.Context(), "-x"); err == nil {
		t.Fatal("DefaultBranch(-x) error = nil")
	}
}
