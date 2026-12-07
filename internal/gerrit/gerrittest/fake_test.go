package gerrittest_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gerrit/gerrittest"
)

func TestFake(t *testing.T) {
	errBoom := errors.New("boom")
	fake := gerrittest.New().
		Reply("ok", "ls-projects", "--prefix", "a b").
		Fail(errBoom, "version")

	out, err := fake.Run(t.Context(), "ls-projects", "--prefix", "a b")
	if err != nil || string(out) != "ok" {
		t.Fatalf("Run(ls-projects) = %q, %v; want \"ok\", nil", out, err)
	}
	if _, err := fake.Run(t.Context(), "version"); !errors.Is(err, errBoom) {
		t.Fatalf("Run(version) error = %v, want %v", err, errBoom)
	}
	if _, err := fake.Run(t.Context(), "review", "1,1"); err == nil {
		t.Fatal("Run(unscripted) error = nil, want an error")
	}

	want := [][]string{{"ls-projects", "--prefix", "a b"}, {"version"}, {"review", "1,1"}}
	if got := fake.Calls(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("Calls() = %q, want %q", got, want)
	}
}

func TestFakeBranches(t *testing.T) {
	f := gerrittest.New().ReplyBranches("demo", "main", "stable")
	got, err := f.Branches(t.Context(), "demo")
	if err != nil || strings.Join(got, ",") != "main,stable" {
		t.Fatalf("Branches(demo) = %q, %v", got, err)
	}
	if _, err := f.Branches(t.Context(), "other"); err == nil {
		t.Fatal("Branches(other) error = nil, want an error for an unscripted project")
	}
	if calls := f.Calls(); len(calls) != 2 || calls[0][0] != "branches" {
		t.Fatalf("Calls() = %q, want two branch listings", calls)
	}
}

func TestFakeCommandLine(t *testing.T) {
	fake := gerrittest.New()
	got := fake.CommandLine("review", "--message", "it's fine", "--label", "Code-Review=+1", "12,3")
	want := `ssh review.example.com gerrit review --message 'it'\''s fine' --label Code-Review=+1 12,3`
	if got != want {
		t.Fatalf("CommandLine() = %s, want %s", got, want)
	}
	if calls := fake.Calls(); len(calls) != 0 {
		t.Fatalf("CommandLine() recorded calls %q, want none", calls)
	}
}
