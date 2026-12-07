package gerrittest_test

import (
	"errors"
	"slices"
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
