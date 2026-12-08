package gitrepo_test

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gitrepo"
)

// server is a repository standing in for Gerrit: main, and change 1's patch sets under
// refs/changes, as Gerrit keeps them.
type server struct {
	t   *testing.T
	dir string
}

func newServer(t *testing.T) *server {
	t.Helper()
	s := &server{t: t, dir: t.TempDir()}
	s.git("init", "--quiet", "--initial-branch", "main")
	s.commit("shared.txt", "first\n", "First")
	return s
}

func (s *server) git(args ...string) string {
	s.t.Helper()
	base := []string{"-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}
	cmd := exec.CommandContext(s.t.Context(), "git", append(base, args...)...)
	cmd.Dir = s.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		s.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// commit writes file and commits it on the branch checked out, returning the commit.
func (s *server) commit(file, content, subject string) string {
	s.t.Helper()
	if err := os.WriteFile(filepath.Join(s.dir, file), []byte(content), 0o600); err != nil {
		s.t.Fatal(err)
	}
	s.git("add", "--", file)
	s.git("commit", "--quiet", "-m", subject)
	return s.git("rev-parse", "HEAD")[:40]
}

// upload makes the commit patch set 1 of change 1.
func (s *server) upload(commit string) {
	s.t.Helper()
	s.git("update-ref", gitrepo.ChangeRef(1, 1), commit)
}

// clone is a user's clone of the server, as a gitrepo.Local.
func (s *server) clone() gitrepo.Local {
	s.t.Helper()
	dir := filepath.Join(s.t.TempDir(), "clone")
	s.git("clone", "--quiet", s.dir, dir)
	return gitrepo.Local{Dir: dir}
}

func checkMerge(t *testing.T, s *server, repo gitrepo.Local, revision string) gitrepo.MergeCheck {
	t.Helper()
	got, err := gitrepo.CheckMerge(t.Context(), repo, io.Discard, gitrepo.PatchSetRef{
		Remote: "origin", Branch: "main", Change: 1, PatchSet: 1, Revision: revision,
	})
	if err != nil {
		t.Fatalf("CheckMerge() error = %v", err)
	}
	if want := s.git("rev-parse", "main")[:40]; got.BranchCommit != want {
		t.Fatalf("CheckMerge() checked against %s, want main's latest commit %s", got.BranchCommit, want)
	}
	return got
}

func TestCheckMerge(t *testing.T) {
	s := newServer(t)
	repo := s.clone()

	// A change on top of main merges cleanly, even after main moved on in other files.
	s.git("switch", "--quiet", "--create", "change")
	change := s.commit("shared.txt", "changed\n", "Change shared.txt")
	s.upload(change)
	s.git("switch", "--quiet", "main")
	s.commit("other file.txt", "other\n", "Add another file")
	if got := checkMerge(t, s, repo, change); len(got.Conflicts) != 0 {
		t.Fatalf("conflicts = %q, want none", got.Conflicts)
	}

	// Once main changes the same lines, it conflicts. The clone fetches main again.
	s.commit("shared.txt", "also changed\n", "Change shared.txt on main")
	if got := checkMerge(t, s, repo, change); !slices.Equal(got.Conflicts, []string{"shared.txt"}) {
		t.Fatalf("conflicts = %q, want shared.txt", got.Conflicts)
	}

	// The clone's own branches and working tree are untouched.
	if head, err := repo.Head(t.Context()); err != nil || head.Commit == change {
		t.Fatalf("HEAD after the checks = %+v, %v; want the clone's own commit", head, err)
	}
}

func TestCheckMergeErrors(t *testing.T) {
	s := newServer(t)
	repo := s.clone()
	ref := gitrepo.PatchSetRef{Remote: "origin", Branch: "main", Change: 1, PatchSet: 1, Revision: "abc"}

	// No patch set 1 on the server.
	if _, err := gitrepo.CheckMerge(t.Context(), repo, io.Discard, ref); err == nil {
		t.Fatal("CheckMerge() of a missing patch set: error = nil")
	}
	ref.Remote = "-x"
	if _, err := gitrepo.CheckMerge(t.Context(), repo, io.Discard, ref); err == nil {
		t.Fatal("CheckMerge() with remote -x: error = nil")
	}
	if _, err := repo.MergeTree(t.Context(), "main", "no-such-commit"); err == nil {
		t.Fatal("MergeTree() of a missing commit: error = nil")
	}
	if _, err := repo.Commit(t.Context(), "no-such-commit"); err == nil {
		t.Fatal("Commit() of a missing commit: error = nil")
	}
}

func TestParseMergeTreeOldGit(t *testing.T) {
	exit := exec.CommandContext(t.Context(), "sh", "-c", "exit 129").Run()
	_, err := gitrepo.ParseMergeTree("", "error: unknown option `write-tree'\nusage: …", exit)
	if !errors.Is(err, gitrepo.ErrOldGit) {
		t.Fatalf("parseMergeTree() on git before 2.38: error = %v, want ErrOldGit", err)
	}
}
