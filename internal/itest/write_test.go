//go:build integration

package itest_test

import (
	"bytes"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/cli"
)

// sandboxChange returns the number of the seeded sandbox change with subject. Each write
// test has its own change, so the tests don't depend on each other's order.
func sandboxChange(t *testing.T, subject string) string {
	t.Helper()
	changes := decode[[]struct {
		Number  int
		Subject string
	}](t, gerrit(t, "change", "list", "--project", "sandbox", "--status", "all", "--json"))
	for _, ch := range changes {
		if ch.Subject == subject {
			return strconv.Itoa(ch.Number)
		}
	}
	t.Fatalf("no sandbox change %q in %+v", subject, changes)
	return ""
}

// gerritFails runs the CLI with args, expects it to fail and returns its error output.
func gerritFails(t *testing.T, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cli.Execute(t.Context(), args, &stdout, &stderr); code == 0 {
		t.Fatalf("gerrit %s succeeded with %q, want an error", strings.Join(args, " "), stdout.String())
	}
	return stderr.String()
}

// changeState is what the write tests check on a change.
type changeState struct {
	Status          string
	Topic           string
	AllReviewers    []struct{ Username string }
	Comments        []struct{ Message string }
	CurrentPatchSet struct {
		Approvals []struct{ Type, Value string }
	}
}

func viewChange(t *testing.T, number string) changeState {
	t.Helper()
	return decode[changeState](t, gerrit(t, "change", "view", number, "--json"))
}

func TestReview(t *testing.T) {
	number := sandboxChange(t, "Review me")

	out := gerrit(t, "review", number, "-l", "Code-Review=-1", "--dry-run")
	if !strings.Contains(out, "gerrit review --project sandbox --label Code-Review=-1 "+number+",1") {
		t.Errorf("review --dry-run = %q, want the review command", out)
	}
	if votes := viewChange(t, number).CurrentPatchSet.Approvals; len(votes) != 0 {
		t.Fatalf("votes after --dry-run = %+v, want none", votes)
	}

	message := "Looks good, but 'quoted' words\nand a second line"
	gerrit(t, "review", number, "-l", "Code-Review=+1", "-m", message)
	ch := viewChange(t, number)
	if votes := ch.CurrentPatchSet.Approvals; len(votes) != 1 || votes[0].Type != "Code-Review" || votes[0].Value != "1" {
		t.Errorf("votes = %+v, want Code-Review +1", votes)
	}
	last := ch.Comments[len(ch.Comments)-1].Message
	if !strings.Contains(last, message) {
		t.Errorf("last comment = %q, want it to contain %q", last, message)
	}

	// Gerrit's review command skips unknown labels without an error; the CLI notices.
	if msg := gerritFails(t, "review", number, "-l", "No-Such-Label=+1"); !strings.Contains(msg, "ignored No-Such-Label=+1") {
		t.Errorf("review with an unknown label: error %q, want it to name the ignored vote", msg)
	}
	// A 0 vote removes the vote, and still counts as applied.
	gerrit(t, "review", number, "-l", "Code-Review=0")
	if votes := viewChange(t, number).CurrentPatchSet.Approvals; len(votes) != 0 {
		t.Errorf("votes after Code-Review=0 = %+v, want none", votes)
	}
}

func TestReviewers(t *testing.T) {
	number := sandboxChange(t, "Review me")
	reviewers := func() []string {
		var names []string
		for _, r := range viewChange(t, number).AllReviewers {
			names = append(names, r.Username)
		}
		return names
	}

	gerrit(t, "change", "reviewer", "add", number, "alice", "bob")
	if got := reviewers(); !slices.Contains(got, "alice") || !slices.Contains(got, "bob") {
		t.Fatalf("reviewers after add = %q, want alice and bob", got)
	}
	gerrit(t, "change", "reviewer", "remove", number, "bob")
	if got := reviewers(); slices.Contains(got, "bob") || !slices.Contains(got, "alice") {
		t.Fatalf("reviewers after remove = %q, want alice without bob", got)
	}
	if msg := gerritFails(t, "change", "reviewer", "add", number, "nobody-by-this-name"); msg == "" {
		t.Error("adding an unknown reviewer printed no error")
	}
}

func TestTopic(t *testing.T) {
	number := sandboxChange(t, "Review me")

	gerrit(t, "change", "topic", number, "sandbox topic")
	if topic := viewChange(t, number).Topic; topic != "sandbox topic" {
		t.Fatalf("topic = %q, want %q", topic, "sandbox topic")
	}
	gerrit(t, "change", "topic", number, "--clear")
	if topic := viewChange(t, number).Topic; topic != "" {
		t.Fatalf("topic after --clear = %q, want none", topic)
	}
}

func TestAbandonAndRestore(t *testing.T) {
	number := sandboxChange(t, "Abandon and restore me")

	gerrit(t, "change", "abandon", number, "--dry-run")
	if status := viewChange(t, number).Status; status != "NEW" {
		t.Fatalf("status after abandon --dry-run = %q, want NEW", status)
	}
	gerrit(t, "change", "abandon", number, "-m", "Not needed any more", "--yes")
	if status := viewChange(t, number).Status; status != "ABANDONED" {
		t.Fatalf("status after abandon = %q, want ABANDONED", status)
	}
	gerritFails(t, "change", "abandon", number, "--yes")
	gerrit(t, "change", "restore", number)
	if status := viewChange(t, number).Status; status != "NEW" {
		t.Fatalf("status after restore = %q, want NEW", status)
	}
}

func TestSubmit(t *testing.T) {
	number := sandboxChange(t, "Submit me")

	// Without a Code-Review +2 the server refuses.
	gerritFails(t, "change", "submit", number, "--yes")
	gerrit(t, "review", number, "-l", "Code-Review=+2")
	gerrit(t, "change", "submit", number, "--yes")
	if status := viewChange(t, number).Status; status != "MERGED" {
		t.Fatalf("status after submit = %q, want MERGED", status)
	}
}

func TestRelationChain(t *testing.T) {
	// The seeded chain in tools/cli: 10 on 9, and 9 on patch set 1 of 8, which is at 2.
	// Beside 10, 11 on 9 and 12 on 11; and 13 on patch set 1 of 10, which is at 2.
	// The dates are when the server was seeded, so they're checked by shape, and their lines
	// are left out.
	dates := regexp.MustCompile(`\n[│ ]+(Topic: verbose · )?Created: [\d-]{10} [\d:]{5} · Updated: [\d-]{10} [\d:]{5}`)
	out := gerrit(t, "change", "chain", "10")
	if n := len(dates.FindAllString(out, -1)); n != 6 {
		t.Fatalf("chain of 10 = %q, with the dates of %d changes, want 6", out, n)
	}
	if strings.Count(out, "Topic: ") != 1 ||
		!strings.Contains(out, "│ ○ 11  Add a --verbose flag\n│ │ (Active) Administrator\n│ │ Topic: verbose · Created: ") {
		t.Fatalf("chain of 10 = %q, want a topic on 11 alone", out)
	}
	out = dates.ReplaceAllString(out, "")
	for _, want := range []string{
		"● 10  Print the usage\n│ (Active) Administrator\n",
		"○ 13  Colour the usage\n│ (Indirect relation) Administrator\n",
		"│ ○ 11  Add a --verbose flag\n│ │ (Active) Administrator\n├─╯\n",
		"○ 8  Parse the flags ✓\n│ (Not current) Administrator\n│\n◆ main\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("chain of 10 = %q, want it to contain %q", out, want)
		}
	}
	// The seed makes every change as admin: --owner admin keeps them all, and --owner alice
	// only the line down to the branch.
	if mine := dates.ReplaceAllString(gerrit(t, "change", "chain", "10", "--owner", "admin"), ""); mine != out {
		t.Fatalf("chain of 10 --owner admin = %q, want all of it, %q", mine, out)
	}
	if want := "● 10  Print the usage\n│ (Active) Administrator\n│\n○ 9  Validate the flags\n"; !strings.HasPrefix(
		dates.ReplaceAllString(gerrit(t, "change", "chain", "10", "--owner", "alice"), ""), want) {
		t.Fatalf("chain of 10 --owner alice, want only the line, starting %q", want)
	}
	nine := decode[struct {
		DependsOn []struct {
			Number            int
			IsCurrentPatchSet bool
		}
	}](t, gerrit(t, "change", "view", "9", "--json"))
	if len(nine.DependsOn) != 1 || nine.DependsOn[0].Number != 8 || nine.DependsOn[0].IsCurrentPatchSet {
		t.Fatalf("change view 9 --json dependsOn = %+v, want patch set 1 of 8, not current", nine.DependsOn)
	}

	// Rebasing what --json lists, in order, brings the chain up to date.
	type report struct{ Rebase []int }
	rebase := decode[report](t, gerrit(t, "change", "chain", "10", "--json")).Rebase
	if want := []int{9, 10, 13, 11, 12}; !slices.Equal(rebase, want) {
		t.Fatalf("chain of 10 --json rebase = %v, want %v", rebase, want)
	}
	for _, n := range rebase {
		gerrit(t, "change", "rebase", strconv.Itoa(n))
	}
	if rebase := decode[report](t, gerrit(t, "change", "chain", "8", "--json")).Rebase; len(rebase) != 0 {
		t.Fatalf("chain after the rebases: rebase = %v, want none", rebase)
	}
	out = gerrit(t, "change", "chain", "8")
	if strings.Contains(out, "Not current") || strings.Contains(out, "Indirect relation") {
		t.Fatalf("chain after the rebases = %q, want it up to date", out)
	}
}
