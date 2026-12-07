package gerrit_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/gerrit/gerrittest"
)

var openChange = gerrit.Change{Number: 12, Project: "demo", Subject: "Add a progress bar", CurrentPatchSet: &gerrit.PatchSet{Number: 3}}

func TestReviewArgs(t *testing.T) {
	tests := []struct {
		name   string
		review gerrit.Review
		want   []string
	}{
		{
			name:   "votes and message",
			review: gerrit.Review{Labels: []string{"Code-Review=+2", "Verified=-1"}, Message: "Looks good"},
			want:   []string{"review", "--project", "demo", "--message", "Looks good", "--label", "Code-Review=+2", "--label", "Verified=-1", "12,3"},
		},
		{
			name:   "message only",
			review: gerrit.Review{Message: "-1 from me"},
			want:   []string{"review", "--project", "demo", "--message", "-1 from me", "12,3"},
		},
		{
			name:   "abandon",
			review: gerrit.Review{Action: gerrit.Abandon, Message: "Not needed"},
			want:   []string{"review", "--project", "demo", "--message", "Not needed", "--abandon", "12,3"},
		},
		{
			name:   "restore",
			review: gerrit.Review{Action: gerrit.Restore},
			want:   []string{"review", "--project", "demo", "--restore", "12,3"},
		},
		{
			name:   "submit",
			review: gerrit.Review{Action: gerrit.Submit},
			want:   []string{"review", "--project", "demo", "--submit", "12,3"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := gerrit.ReviewArgs(openChange, tt.review)
			if err != nil || !slices.Equal(got, tt.want) {
				t.Fatalf("ReviewArgs() = %q, %v; want %q", got, err, tt.want)
			}
		})
	}

	// A change without its project (an older reply) still gets the bare change number.
	noProject := openChange
	noProject.Project = ""
	got, err := gerrit.ReviewArgs(noProject, gerrit.Review{Action: gerrit.Submit})
	if want := []string{"review", "--submit", "12,3"}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("ReviewArgs(no project) = %q, %v; want %q", got, err, want)
	}
}

func TestReviewArgsErrors(t *testing.T) {
	tests := []struct {
		name   string
		change gerrit.Change
		review gerrit.Review
		want   string
	}{
		{"nothing to do", openChange, gerrit.Review{}, "nothing to do"},
		{"label without value", openChange, gerrit.Review{Labels: []string{"Code-Review"}}, "use Name=value"},
		{"label with a word", openChange, gerrit.Review{Labels: []string{"Code-Review=yes"}}, "use Name=value"},
		{"label like an option", openChange, gerrit.Review{Labels: []string{"--submit=1"}}, "use Name=value"},
		{"unknown action", openChange, gerrit.Review{Action: "rebase"}, "unknown action"},
		{"no patch set", gerrit.Change{Number: 12}, gerrit.Review{Message: "hi"}, "which patch set"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := gerrit.ReviewArgs(tt.change, tt.review); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ReviewArgs() error = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestReviewersArgs(t *testing.T) {
	got, err := gerrit.ReviewersArgs(openChange, []string{"alice", "Release Team"}, []string{"bob@example.com"})
	want := []string{"set-reviewers", "--add", "alice", "--add", "Release Team", "--remove", "bob@example.com", "12"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("ReviewersArgs() = %q, %v; want %q", got, err, want)
	}
	for _, bad := range [][]string{nil, {""}, {"--project"}} {
		if _, err := gerrit.ReviewersArgs(openChange, bad, nil); err == nil {
			t.Errorf("ReviewersArgs(add %q) error = nil, want an error", bad)
		}
	}
	if _, err := gerrit.ReviewersArgs(openChange, nil, []string{"-r"}); err == nil {
		t.Error("ReviewersArgs(remove -r) error = nil, want an error")
	}
}

func TestTopicArgs(t *testing.T) {
	if got, want := gerrit.TopicArgs(openChange, "progress bar"), []string{"set-topic", "12", "--topic", "progress bar"}; !slices.Equal(got, want) {
		t.Errorf("TopicArgs(topic) = %q, want %q", got, want)
	}
	if got, want := gerrit.TopicArgs(openChange, ""), []string{"set-topic", "12"}; !slices.Equal(got, want) {
		t.Errorf("TopicArgs(\"\") = %q, want %q", got, want)
	}
}

func TestResolveChange(t *testing.T) {
	fake := gerrittest.New().Reply(
		`{"number":12,"subject":"Add a progress bar","currentPatchSet":{"number":3}}`,
		"query", "--format=JSON", "--current-patch-set", "--", "change:12")
	ch, err := gerrit.ResolveChange(t.Context(), fake, "12")
	if err != nil || ch.Number != 12 || ch.CurrentPatchSet.Number != 3 {
		t.Fatalf("ResolveChange() = %+v, %v; want change 12 at patch set 3", ch, err)
	}
}

func TestIgnoredVotes(t *testing.T) {
	query := []string{"query", "--format=JSON", "--", "change:12"}
	fake := gerrittest.New().
		Reply(`{"number":12}`, append(query, "label:Code-Review=+2,user=self")...).
		Reply(`{"type":"stats","rowCount":0}`, append(query, "label:Verified=+1,user=self")...)
	got, err := gerrit.IgnoredVotes(t.Context(), fake, openChange, []string{"Code-Review=+2", "Verified=+1"})
	if err != nil || !slices.Equal(got, []string{"Verified=+1"}) {
		t.Fatalf("IgnoredVotes() = %q, %v; want Verified=+1", got, err)
	}

	errBoom := errors.New("boom")
	fake.Fail(errBoom, append(query, "label:Verified=+1,user=self")...)
	if _, err := gerrit.IgnoredVotes(t.Context(), fake, openChange, []string{"Verified=+1"}); !errors.Is(err, errBoom) {
		t.Fatalf("IgnoredVotes() error = %v, want %v", err, errBoom)
	}
}

func TestRunWrite(t *testing.T) {
	errBoom := errors.New("boom")
	fake := gerrittest.New().Reply("", "set-topic", "12").Fail(errBoom, "set-topic", "13")
	if err := gerrit.RunWrite(t.Context(), fake, "clear topic", []string{"set-topic", "12"}); err != nil {
		t.Fatalf("RunWrite() error = %v", err)
	}
	err := gerrit.RunWrite(t.Context(), fake, "clear topic", []string{"set-topic", "13"})
	if !errors.Is(err, errBoom) || !strings.HasPrefix(err.Error(), "clear topic: ") {
		t.Fatalf("RunWrite() error = %v, want it wrapped with what was attempted", err)
	}
}

func TestResolveChangeWithPatchSets(t *testing.T) {
	fake := gerrittest.New().Reply(
		`{"number":12,"currentPatchSet":{"number":2,"revision":"bbb"},"patchSets":[{"number":1,"revision":"aaa"},{"number":2,"revision":"bbb"}]}`,
		"query", "--format=JSON", "--current-patch-set", "--patch-sets", "--", "change:12")
	ch, err := gerrit.ResolveChangeWithPatchSets(t.Context(), fake, "12")
	if err != nil {
		t.Fatal(err)
	}
	if rev, ok := ch.Revision(1); !ok || rev != "aaa" {
		t.Errorf("Revision(1) = %q, %v; want aaa", rev, ok)
	}
	if rev, ok := ch.Revision(3); ok {
		t.Errorf("Revision(3) = %q, true; want no such patch set", rev)
	}
}
