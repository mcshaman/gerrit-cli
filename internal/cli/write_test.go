package cli_test

import (
	"slices"
	"strings"
	"testing"
)

const resolvedChange = `{"project":"tools/cli","branch":"main","id":"I0a1b2c3d4e5f60718293a4b5c6d7e8f901234567","number":101,"subject":"Add a progress bar","owner":{"name":"Alice Example"},"status":"NEW","open":true,"currentPatchSet":{"number":2,"revision":"abc123"}}
{"type":"stats","rowCount":1}
`

var resolveArgs = []string{"query", "--format=JSON", "--current-patch-set", "--", "change:101"}

const host = "--host=review.example.com"

// writeEnv is an env whose server knows change 101.
func writeEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.fake.Reply(resolvedChange, resolveArgs...)
	return e
}

// voteFound scripts the check that the vote label landed.
func (e *env) voteFound(label string) {
	e.fake.Reply(`{"number":101}`, "query", "--format=JSON", "--", "change:101", "label:"+label+",user=self")
}

// wrote reports whether the fake server got the command args.
func (e *env) wrote(args ...string) bool {
	return slices.ContainsFunc(e.fake.Calls(), func(call []string) bool { return slices.Equal(call, args) })
}

func TestReview(t *testing.T) {
	e := writeEnv(t)
	e.fake.Reply("", "review", "--message", "Looks good", "--label", "Code-Review=+2", "--label", "Verified=+1", "101,2")
	e.voteFound("Code-Review=+2")
	e.voteFound("Verified=+1")
	e.mustRun(t, "review", "review", "101", host, "-l", "Code-Review=+2", "--label", "Verified=+1", "-m", "Looks good")

	e.fake.Reply("", "review", "--message", "Just a comment", "101,2")
	res := e.mustRun(t, "", "review", "101", host, "-m", "Just a comment")
	if want := "Reviewed change 101 \"Add a progress bar\", patch set 2\n"; res.stdout != want {
		t.Fatalf("review -m = %q, want %q", res.stdout, want)
	}
}

func TestReviewDryRun(t *testing.T) {
	e := writeEnv(t)
	e.mustRun(t, "review_dry_run", "review", "101", host, "-l", "Code-Review=-1", "-m", "Needs a test, I'd say", "--dry-run")
	if got := e.fake.Calls(); len(got) != 1 {
		t.Fatalf("calls = %q, want only the change lookup", got)
	}
}

func TestReviewIgnoredVote(t *testing.T) {
	e := writeEnv(t)
	e.fake.Reply("", "review", "--label", "Verified=+1", "101,2")
	e.fake.Reply(`{"type":"stats","rowCount":0}`, "query", "--format=JSON", "--", "change:101", "label:Verified=+1,user=self")
	res := e.run(t, "review", "101", host, "-l", "Verified=+1")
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
		{"nothing to do", []string{"review", "101", host}, "nothing to do"},
		{"bad label", []string{"review", "101", host, "-l", "Code-Review+2"}, "use Name=value"},
		{"server error", []string{"review", "101", host, "-l", "Code-Review=+2"}, "review change 101"},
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
	e.fake.Reply("", "set-reviewers", "--add", "alice", "--add", "Release Team", "101")
	e.mustRun(t, "reviewer_add", "reviewer", "add", "101", "alice", "Release Team", host)

	e.fake.Reply("", "set-reviewers", "--remove", "bob", "101")
	res := e.mustRun(t, "", "reviewer", "remove", "101", "bob", host)
	if want := "Removed reviewers from change 101 \"Add a progress bar\": bob\n"; res.stdout != want {
		t.Fatalf("reviewer remove = %q, want %q", res.stdout, want)
	}

	res = e.mustRun(t, "", "reviewer", "add", "101", "carol", host, "--dry-run")
	if want := "ssh review.example.com gerrit set-reviewers --add carol 101\n"; res.stdout != want {
		t.Fatalf("reviewer add --dry-run = %q, want %q", res.stdout, want)
	}
	if e.wrote("set-reviewers", "--add", "carol", "101") {
		t.Fatal("reviewer add --dry-run ran the command")
	}

	if res := e.run(t, "reviewer", "add", "101", "--", "-x", host); res.err == nil {
		t.Fatal("reviewer add -x error = nil, want an error")
	}
	if res := e.run(t, "reviewer", "add", "101", host); res.err == nil {
		t.Fatal("reviewer add without reviewers error = nil, want an error")
	}
}

func TestChangeTopic(t *testing.T) {
	e := writeEnv(t)
	e.fake.Reply("", "set-topic", "101", "--topic", "progress bar")
	e.mustRun(t, "change_topic", "change", "topic", "101", "progress bar", host)

	e.fake.Reply("", "set-topic", "101")
	res := e.mustRun(t, "", "change", "topic", "101", "--clear", host)
	if want := "Removed the topic of change 101 \"Add a progress bar\"\n"; res.stdout != want {
		t.Fatalf("change topic --clear = %q, want %q", res.stdout, want)
	}

	for _, args := range [][]string{{"101"}, {"101", "x", "--clear"}, {"101", "", "--clear"}} {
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
	abandon := []string{"review", "--message", "Not needed", "--abandon", "101,2"}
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
			args := []string{"change", "abandon", "101", "-m", "Not needed", host}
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
			asked := strings.Contains(res.stderr, `Abandon change 101 "Add a progress bar" in tools/cli (main)? [y/N]`)
			if asked == tt.yes {
				t.Fatalf("stderr = %q; asked = %v, want %v", res.stderr, asked, !tt.yes)
			}
			if tt.wrote && res.stdout != "Abandoned change 101 \"Add a progress bar\"\n" {
				t.Fatalf("stdout = %q", res.stdout)
			}
		})
	}
}

func TestChangeSubmitAndRestore(t *testing.T) {
	e := writeEnv(t)
	e.fake.Reply("", "review", "--submit", "101,2")
	e.mustRun(t, "change_submit", "change", "submit", "101", "--yes", host)

	e.fake.Reply("", "review", "--restore", "101,2")
	res := e.mustRun(t, "", "change", "restore", "101", host)
	if res.stdout != "Restored change 101 \"Add a progress bar\"\n" || res.stderr != "" {
		t.Fatalf("restore = %q, stderr %q; want no question", res.stdout, res.stderr)
	}

	// --dry-run skips the question and the write.
	e2 := writeEnv(t)
	res = e2.mustRun(t, "", "change", "submit", "101", "--dry-run", host)
	if res.stdout != "ssh review.example.com gerrit review --submit 101,2\n" || res.stderr != "" {
		t.Fatalf("submit --dry-run = %q, stderr %q", res.stdout, res.stderr)
	}
	if len(e2.fake.Calls()) != 1 {
		t.Fatalf("calls = %q, want only the change lookup", e2.fake.Calls())
	}
}
