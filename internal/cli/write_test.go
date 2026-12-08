package cli_test

import (
	"slices"
	"strings"
	"testing"
)

var resolveArgs = []string{"query", "--format=JSON", "--current-patch-set", "--", "change:1"}

const host = "--host=review.example.com"

// writeEnv is an env whose server knows change 1.
func writeEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.fake.Reply(fixture(t, "change_current.json"), resolveArgs...)
	return e
}

// voteFound scripts the check that the vote label landed.
func (e *env) voteFound(label string) {
	e.fake.Reply(`{"number":1}`, "query", "--format=JSON", "--", "change:1", "label:"+label+",user=self")
}

// wrote reports whether the fake server got the command args.
func (e *env) wrote(args ...string) bool {
	return slices.ContainsFunc(e.fake.Calls(), func(call []string) bool { return slices.Equal(call, args) })
}

func TestReview(t *testing.T) {
	e := writeEnv(t)
	e.fake.Reply("", "review", "--project", "demo", "--message", "Looks good", "--label", "Code-Review=+2", "--label", "Verified=+1", "1,2")
	e.voteFound("Code-Review=+2")
	e.voteFound("Verified=+1")
	e.mustRun(t, "review", "review", "1", host, "-l", "Code-Review=+2", "--label", "Verified=+1", "-m", "Looks good")

	e.fake.Reply("", "review", "--project", "demo", "--message", "Just a comment", "1,2")
	res := e.mustRun(t, "", "review", "1", host, "-m", "Just a comment")
	if want := "Reviewed change 1 \"Add a progress bar\", patch set 2\n"; res.stdout != want {
		t.Fatalf("review -m = %q, want %q", res.stdout, want)
	}
}

func TestReviewDryRun(t *testing.T) {
	e := writeEnv(t)
	e.mustRun(t, "review_dry_run", "review", "1", host, "-l", "Code-Review=-1", "-m", "Needs a test, I'd say", "--dry-run")
	if got := e.fake.Calls(); len(got) != 1 {
		t.Fatalf("calls = %q, want only the change lookup", got)
	}
}

func TestReviewIgnoredVote(t *testing.T) {
	e := writeEnv(t)
	e.fake.Reply("", "review", "--project", "demo", "--label", "Verified=+1", "1,2")
	e.fake.Reply(`{"type":"stats","rowCount":0}`, "query", "--format=JSON", "--", "change:1", "label:Verified=+1,user=self")
	res := e.run(t, "review", "1", host, "-l", "Verified=+1")
	if res.err == nil || !strings.Contains(res.err.Error(), "the server ignored Verified=+1") {
		t.Fatalf("review error = %v, want it to name the ignored vote", res.err)
	}
	if res.stdout != "" {
		t.Fatalf("review stdout = %q, want nothing when a vote was ignored", res.stdout)
	}
}

func TestReviewErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"nothing to do", []string{"review", "1", host}, "nothing to do"},
		{"bad label", []string{"review", "1", host, "-l", "Code-Review+2"}, "use Name=value"},
		{"server error", []string{"review", "1", host, "-l", "Code-Review=+2"}, "review change 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := writeEnv(t)
			if res := e.run(t, tt.args...); res.err == nil || !strings.Contains(res.err.Error(), tt.want) {
				t.Fatalf("error = %v, want it to mention %q", res.err, tt.want)
			}
		})
	}

	e := newEnv(t)
	e.fake.Reply(`{"type":"stats","rowCount":0}`, "query", "--format=JSON", "--current-patch-set", "--", "change:999")
	if res := e.run(t, "review", "999", host, "-m", "hi"); res.err == nil || !strings.Contains(res.err.Error(), "not found") {
		t.Fatalf("review 999 error = %v, want not found", res.err)
	}
}

func TestReviewer(t *testing.T) {
	e := writeEnv(t)
	e.fake.Reply("", "set-reviewers", "--add", "alice", "--add", "Release Team", "1")
	e.mustRun(t, "reviewer_add", "change", "reviewer", "add", "1", "alice", "Release Team", host)

	e.fake.Reply("", "set-reviewers", "--remove", "bob", "1")
	res := e.mustRun(t, "", "change", "reviewer", "remove", "1", "bob", host)
	if want := "Removed reviewers from change 1 \"Add a progress bar\": bob\n"; res.stdout != want {
		t.Fatalf("reviewer remove = %q, want %q", res.stdout, want)
	}

	res = e.mustRun(t, "", "change", "reviewer", "add", "1", "carol", host, "--dry-run")
	if want := "ssh review.example.com gerrit set-reviewers --add carol 1\n"; res.stdout != want {
		t.Fatalf("reviewer add --dry-run = %q, want %q", res.stdout, want)
	}
	if e.wrote("set-reviewers", "--add", "carol", "1") {
		t.Fatal("reviewer add --dry-run ran the command")
	}

	if res := e.run(t, "change", "reviewer", "add", "1", "--", "-x", host); res.err == nil {
		t.Fatal("reviewer add -x error = nil, want an error")
	}
	if res := e.run(t, "change", "reviewer", "add", "1", host); res.err == nil {
		t.Fatal("reviewer add without reviewers error = nil, want an error")
	}
}

func TestReviewerAtTheRoot(t *testing.T) {
	// The old place still works for now, and says where it moved.
	e := writeEnv(t)
	e.fake.Reply("", "set-reviewers", "--add", "alice", "1")
	res := e.mustRun(t, "", "reviewer", "add", "1", "alice", host)
	if res.stdout != "Added reviewers to change 1 \"Add a progress bar\": alice\n" ||
		res.stderr != "Note: use `gerrit change reviewer add`; `gerrit reviewer add` will be removed.\n" {
		t.Fatalf("reviewer add at the root: stdout %q, stderr %q", res.stdout, res.stderr)
	}
}

func TestChangeTopic(t *testing.T) {
	e := writeEnv(t)
	e.fake.Reply("", "set-topic", "1", "--topic", "progress bar")
	e.mustRun(t, "change_topic", "change", "topic", "1", "progress bar", host)

	e.fake.Reply("", "set-topic", "1")
	res := e.mustRun(t, "", "change", "topic", "1", "--clear", host)
	if want := "Removed the topic of change 1 \"Add a progress bar\"\n"; res.stdout != want {
		t.Fatalf("change topic --clear = %q, want %q", res.stdout, want)
	}

	for _, args := range [][]string{{"1"}, {"1", "x", "--clear"}, {"1", "", "--clear"}} {
		res := e.run(t, append([]string{"change", "topic", host}, args...)...)
		if len(args) == 3 && args[1] == "" {
			// An empty topic with --clear is the same as --clear alone.
			if res.err != nil {
				t.Errorf("change topic %q error = %v", args, res.err)
			}
			continue
		}
		if res.err == nil || !strings.Contains(res.err.Error(), "--clear") {
			t.Errorf("change topic %q error = %v, want a hint about --clear", args, res.err)
		}
	}
}

func TestChangeAbandonAsks(t *testing.T) {
	abandon := []string{"review", "--project", "demo", "--message", "Not needed", "--abandon", "1,2"}
	tests := []struct {
		name   string
		stdin  string
		yes    bool
		wrote  bool
		errSub string
	}{
		{name: "yes", stdin: "y\n", wrote: true},
		{name: "YES without newline", stdin: "YES", wrote: true},
		{name: "no", stdin: "n\n", errSub: "cancelled"},
		{name: "enter", stdin: "\n", errSub: "cancelled"},
		{name: "no terminal", stdin: "", errSub: "pass --yes"},
		{name: "--yes", yes: true, wrote: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := writeEnv(t)
			e.fake.Reply("", abandon...)
			e.stdin = tt.stdin
			args := []string{"change", "abandon", "1", "-m", "Not needed", host}
			if tt.yes {
				args = append(args, "--yes")
			}
			res := e.run(t, args...)
			if tt.errSub == "" && res.err != nil {
				t.Fatalf("error = %v", res.err)
			}
			if tt.errSub != "" && (res.err == nil || !strings.Contains(res.err.Error(), tt.errSub)) {
				t.Fatalf("error = %v, want it to mention %q", res.err, tt.errSub)
			}
			if got := e.wrote(abandon...); got != tt.wrote {
				t.Fatalf("abandoned = %v, want %v", got, tt.wrote)
			}
			asked := strings.Contains(res.stderr, `Abandon change 1 "Add a progress bar" in demo (main)? [y/N]`)
			if asked == tt.yes {
				t.Fatalf("stderr = %q; asked = %v, want %v", res.stderr, asked, !tt.yes)
			}
			if tt.wrote && res.stdout != "Abandoned change 1 \"Add a progress bar\"\n" {
				t.Fatalf("stdout = %q", res.stdout)
			}
		})
	}
}

func TestChangeSubmitAndRestore(t *testing.T) {
	e := writeEnv(t)
	e.fake.Reply("", "review", "--project", "demo", "--submit", "1,2")
	e.mustRun(t, "change_submit", "change", "submit", "1", "--yes", host)

	e.fake.Reply("", "review", "--project", "demo", "--restore", "1,2")
	res := e.mustRun(t, "", "change", "restore", "1", host)
	if res.stdout != "Restored change 1 \"Add a progress bar\"\n" || res.stderr != "" {
		t.Fatalf("restore = %q, stderr %q; want no question", res.stdout, res.stderr)
	}

	// --dry-run skips the question and the write.
	e2 := writeEnv(t)
	res = e2.mustRun(t, "", "change", "submit", "1", "--dry-run", host)
	if res.stdout != "ssh review.example.com gerrit review --project demo --submit 1,2\n" || res.stderr != "" {
		t.Fatalf("submit --dry-run = %q, stderr %q", res.stdout, res.stderr)
	}
	if len(e2.fake.Calls()) != 1 {
		t.Fatalf("calls = %q, want only the change lookup", e2.fake.Calls())
	}
}
