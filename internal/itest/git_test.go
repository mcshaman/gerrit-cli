//go:build integration

package itest_test

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/cli"
	"github.com/mcshaman/gerrit-cli/internal/config"
	"github.com/mcshaman/gerrit-cli/internal/sshexec"
)

// cloneSandbox clones the sandbox project into a temporary directory and makes it the
// current directory, as a user's checkout would be.
func cloneSandbox(t *testing.T) string {
	t.Helper()
	return cloneProject(t, "sandbox")
}

// cloneProject clones project into a temporary directory and makes it the current directory.
func cloneProject(t *testing.T, project string) string {
	t.Helper()
	settings, _, err := config.Load(os.Getenv("GERRIT_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	// git reaches Gerrit with the same ssh command the CLI uses.
	t.Setenv("GIT_SSH_COMMAND", settings.SSHCommand)
	server := &sshexec.Client{Host: settings.Host, Port: settings.Port, User: settings.User}
	dir := filepath.Join(t.TempDir(), filepath.Base(project))
	runGit(t, "", "clone", "--quiet", server.RepoURL(project), dir)
	for _, kv := range [][2]string{{"user.name", "Administrator"}, {"user.email", "admin@example.com"}, {"commit.gpgsign", "false"}} {
		runGit(t, dir, "config", kv[0], kv[1])
	}
	t.Chdir(dir)
	return dir
}

// runGit runs git in dir and returns its output; it fails the test on an error.
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit adds a file and commits it with a Change-Id, as Gerrit's commit-msg hook would.
func commit(t *testing.T, dir, subject string) {
	t.Helper()
	name := strings.ReplaceAll(strings.ToLower(subject), " ", "-") + ".txt"
	commitFile(t, dir, name, subject+"\n", subject)
}

// commitFile writes content to name and commits it with a Change-Id.
func commitFile(t *testing.T, dir, name, content, subject string) {
	t.Helper()
	id := make([]byte, 20)
	if _, err := rand.Read(id); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", name)
	runGit(t, dir, "commit", "--quiet", "-m", subject+"\n\nChange-Id: I"+hex.EncodeToString(id))
}

// gerritStderr runs the CLI and returns what it printed on stderr, where git's and
// Gerrit's messages go; it fails the test on an error.
func gerritStderr(t *testing.T, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cli.Execute(t.Context(), args, &stdout, &stderr); code != 0 {
		t.Fatalf("gerrit %s: exit %d: %s", strings.Join(args, " "), code, stderr.String())
	}
	return stderr.String()
}

func TestPush(t *testing.T) {
	dir := cloneSandbox(t)
	commit(t, dir, "Push me")

	out := gerrit(t, "push", "--topic", "pushed", "-r", "alice", "--hashtag", "from-cli", "--wip", "--dry-run")
	want := "git push -o topic=pushed -o r=alice -o hashtag=from-cli -o wip -- origin HEAD:refs/for/main\n"
	if out != want {
		t.Fatalf("push --dry-run = %q, want %q", out, want)
	}

	// The branch comes from the clone's upstream, origin/main.
	stderr := gerritStderr(t, "push", "--topic", "pushed", "-r", "alice", "--hashtag", "from-cli", "--wip")
	number := sandboxChange(t, "Push me")
	if !strings.Contains(stderr, "/c/sandbox/+/"+number) {
		t.Errorf("push output = %q, want Gerrit's link to change %s", stderr, number)
	}
	ch := decode[struct {
		Topic        string
		WIP          bool
		Hashtags     []string
		Branch       string
		AllReviewers []struct{ Username string }
	}](t, gerrit(t, "change", "view", number, "--json"))
	if ch.Topic != "pushed" || !ch.WIP || !slices.Contains(ch.Hashtags, "from-cli") || ch.Branch != "main" {
		t.Errorf("pushed change = %+v, want topic pushed, WIP, hashtag from-cli on main", ch)
	}
	if !slices.ContainsFunc(ch.AllReviewers, func(r struct{ Username string }) bool { return r.Username == "alice" }) {
		t.Errorf("reviewers = %+v, want alice", ch.AllReviewers)
	}
}

func TestPushWithoutUpstream(t *testing.T) {
	dir := cloneSandbox(t)
	runGit(t, dir, "switch", "--quiet", "--create", "local-only", "--no-track")

	// With nothing tracked, push takes origin's default branch, which clone set.
	var stdout, stderr bytes.Buffer
	if code := cli.Execute(t.Context(), []string{"push", "--dry-run"}, &stdout, &stderr); code != 0 {
		t.Fatalf("push --dry-run without upstream: exit %d: %s", code, stderr.String())
	}
	if !strings.HasSuffix(stdout.String(), "HEAD:refs/for/main\n") || !strings.Contains(stderr.String(), "Pushing to main (") {
		t.Fatalf("push --dry-run without upstream: %q, %q; want main, and why", stdout.String(), stderr.String())
	}

	// Without that either, it can't tell.
	runGit(t, dir, "remote", "set-head", "origin", "--delete")
	if msg := gerritFails(t, "push"); !strings.Contains(msg, "pass --branch") {
		t.Fatalf("push without upstream or default branch: %q, want a hint to pass --branch", msg)
	}
}

func TestPushTakesTheChangesBranch(t *testing.T) {
	dir := cloneSandbox(t)
	number := sandboxChange(t, "Check me out")
	// A detached HEAD on the change, amended: push goes to the change's branch.
	gerritStderr(t, "checkout", number)
	runGit(t, dir, "switch", "--quiet", "--detach")
	runGit(t, dir, "remote", "set-head", "origin", "--delete")
	_, out, stderr := gerritExit(t, "push", "--dry-run")
	if !strings.HasSuffix(out, "HEAD:refs/for/main\n") || !strings.Contains(stderr, "HEAD is a patch set of change "+number) {
		t.Fatalf("push --dry-run on change %s: %q, %q; want its branch, main", number, out, stderr)
	}
}

func TestCheckoutAndPushNewPatchSet(t *testing.T) {
	dir := cloneSandbox(t)
	number := sandboxChange(t, "Check me out")
	revision := decode[struct {
		CurrentPatchSet struct{ Revision string }
	}](t, gerrit(t, "change", "view", number, "--json")).CurrentPatchSet.Revision

	// A stale origin/main (here: none at all) is brought up to date by the checkout.
	runGit(t, dir, "update-ref", "-d", "refs/remotes/origin/main")
	gerritStderr(t, "checkout", number)
	serverMain, _, _ := strings.Cut(runGit(t, dir, "ls-remote", "origin", "refs/heads/main"), "\t")
	if got := runGit(t, dir, "rev-parse", "origin/main"); got != serverMain {
		t.Fatalf("origin/main after checkout = %s, want the server's main (%s)", got, serverMain)
	}
	branch := "change/" + number + "/1"
	if got := runGit(t, dir, "rev-parse", "--abbrev-ref", "HEAD"); got != branch {
		t.Fatalf("branch after checkout = %q, want %q", got, branch)
	}
	if got := runGit(t, dir, "rev-parse", "HEAD"); got != revision {
		t.Fatalf("HEAD after checkout = %s, want patch set 1 (%s)", got, revision)
	}
	if got := runGit(t, dir, "rev-parse", "--abbrev-ref", "@{upstream}"); got != "origin/main" {
		t.Fatalf("upstream after checkout = %q, want origin/main", got)
	}

	// Checking it out again just switches to the branch.
	runGit(t, dir, "switch", "--quiet", "main")
	if out := gerrit(t, "checkout", number, "--dry-run"); out != "git switch -- "+branch+"\n" {
		t.Fatalf("second checkout --dry-run = %q, want only a switch", out)
	}
	gerritStderr(t, "checkout", number)

	// Amending and pushing from the branch uploads patch set 2 of the same change.
	if err := os.WriteFile(filepath.Join(dir, "checked-out.txt"), []byte("amended\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "checked-out.txt")
	runGit(t, dir, "commit", "--quiet", "--amend", "--no-edit")
	gerritStderr(t, "push")
	ps := decode[struct {
		CurrentPatchSet struct{ Number int }
	}](t, gerrit(t, "change", "view", number, "--json")).CurrentPatchSet.Number
	if ps != 2 {
		t.Fatalf("patch set after push = %d, want 2", ps)
	}

	// Patch set 1's branch now holds the amended commit, so checking patch set 1 out again
	// stops rather than switching to it; --force resets the branch to patch set 1.
	if msg := gerritFails(t, "checkout", number, "--patch-set", "1"); !strings.Contains(msg, "pass --force") {
		t.Fatalf("checkout of a moved branch: %q, want a hint about --force", msg)
	}
	gerritStderr(t, "checkout", number, "--patch-set", "1", "--force")
	if got := runGit(t, dir, "rev-parse", "HEAD"); got != revision {
		t.Fatalf("HEAD after checking out patch set 1 = %s, want %s", got, revision)
	}

	// Without a change, the commands use the one HEAD belongs to, by its Change-Id.
	if out := gerrit(t, "change", "view"); !strings.HasPrefix(out, "Check me out:\n") || !strings.Contains(out, "  Change:    "+number+"\n") {
		t.Fatalf("change view without a change = %q, want change %s", out, number)
	}
	if out := gerrit(t, "open", "--print"); !strings.Contains(out, "/c/sandbox/+/"+number) {
		t.Fatalf("open --print without a change = %q, want change %s's address", out, number)
	}
	// From patch set 1, checkout fetches the latest, patch set 2; then there's nothing to do.
	gerritStderr(t, "checkout")
	if got := runGit(t, dir, "rev-parse", "--abbrev-ref", "HEAD"); got != "change/"+number+"/2" {
		t.Fatalf("branch after checkout without a change = %q, want change/%s/2", got, number)
	}
	if out := gerrit(t, "checkout"); out != "Already on patch set 2 of change "+number+", the latest.\n" {
		t.Fatalf("checkout on the latest patch set = %q", out)
	}
}

func TestCheckoutOtherProject(t *testing.T) {
	cloneSandbox(t)
	// Change 1 is in demo, not sandbox.
	if msg := gerritFails(t, "checkout", "1"); !strings.Contains(msg, "is in project demo") {
		t.Fatalf("checkout of a demo change in a sandbox clone: %q, want a project mismatch", msg)
	}
}

func TestOpenPrint(t *testing.T) {
	number := sandboxChange(t, "Check me out")
	if out := gerrit(t, "open", number, "--print"); !strings.Contains(out, "/c/sandbox/+/"+number) {
		t.Fatalf("open --print = %q, want the change's address", out)
	}
}

func TestChangeListDefaultsToRepoBranch(t *testing.T) {
	cloneSandbox(t)
	stderr := gerritStderr(t, "change", "list")
	if !strings.Contains(stderr, "project sandbox, branch main") {
		t.Fatalf("change list in a sandbox clone: stderr %q, want the project and branch", stderr)
	}
}

// gerritExit runs the CLI with args and returns its exit code and output.
func gerritExit(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = cli.Execute(t.Context(), args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestConflictsAndRebase(t *testing.T) {
	dir := cloneSandbox(t)
	t.Setenv("GIT_EDITOR", "true") // git rebase --continue keeps the message

	// Two changes on main's current commit, then a third that changes main under the first.
	commitFile(t, dir, "conflicts.txt", "ours\n", "Conflict with main")
	gerritStderr(t, "push")
	conflicting := sandboxChange(t, "Conflict with main")
	runGit(t, dir, "reset", "--quiet", "--hard", "origin/main")
	commitFile(t, dir, "outdated.txt", "clean\n", "Clean but outdated")
	gerritStderr(t, "push")
	clean := sandboxChange(t, "Clean but outdated")
	runGit(t, dir, "reset", "--quiet", "--hard", "origin/main")
	commitFile(t, dir, "conflicts.txt", "theirs\n", "Change main under it")
	gerritStderr(t, "push")
	mainChange := sandboxChange(t, "Change main under it")
	gerrit(t, "review", mainChange, "-l", "Code-Review=+2")
	gerrit(t, "change", "submit", mainChange, "--yes")

	if code, out, _ := gerritExit(t, "change", "conflicts", conflicting); code != 1 || !strings.Contains(out, "  conflicts.txt\n") {
		t.Fatalf("conflicts of change %s: exit %d, %q; want exit 1 and conflicts.txt", conflicting, code, out)
	}
	if code, out, _ := gerritExit(t, "change", "conflicts", clean); code != 0 || !strings.Contains(out, "merges cleanly") {
		t.Fatalf("conflicts of change %s: exit %d, %q; want it to merge cleanly", clean, code, out)
	}
	if code, out, _ := gerritExit(t, "change", "conflicts", mainChange); code != 0 || !strings.Contains(out, "is merged") {
		t.Fatalf("conflicts of the merged change %s: exit %d, %q", mainChange, code, out)
	}

	// The server rebases the clean change, but not the conflicting one.
	if out := gerrit(t, "change", "rebase", clean); !strings.Contains(out, "it is now patch set 2") {
		t.Fatalf("rebase of change %s = %q, want patch set 2", clean, out)
	}
	if out := gerrit(t, "change", "rebase", clean); !strings.Contains(out, "already up to date") {
		t.Fatalf("second rebase of change %s = %q, want nothing to do", clean, out)
	}
	if msg := gerritFails(t, "change", "rebase", conflicting); !strings.Contains(msg, "gerrit change conflicts "+conflicting) {
		t.Fatalf("rebase of the conflicting change: %q, want a pointer to gerrit change conflicts", msg)
	}

	// Rebasing locally as the hint says fixes it.
	gerritStderr(t, "checkout", conflicting)
	_, _, hint := gerritExit(t, "change", "conflicts")
	if strings.Contains(hint, "gerrit checkout") || !strings.Contains(hint, "git rebase @{upstream}") {
		t.Fatalf("hint on the latest patch set = %q, want the rebase steps without a checkout", hint)
	}
	cmd := exec.CommandContext(t.Context(), "git", "rebase", "--quiet", "@{upstream}")
	cmd.Dir = dir
	if err := cmd.Run(); err == nil {
		t.Fatal("git rebase @{upstream} didn't conflict")
	}
	if err := os.WriteFile(filepath.Join(dir, "conflicts.txt"), []byte("ours and theirs\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "conflicts.txt")
	runGit(t, dir, "rebase", "--continue")
	gerritStderr(t, "push")
	if code, out, _ := gerritExit(t, "change", "conflicts"); code != 0 || !strings.Contains(out, "patch set 2 merges cleanly") {
		t.Fatalf("conflicts after the local rebase: exit %d, %q; want patch set 2 to merge cleanly", code, out)
	}
}

func TestConflictsFastForwardOnly(t *testing.T) {
	// A project of its own, so its submit type doesn't get in other tests' way.
	settings, _, err := config.Load(os.Getenv("GERRIT_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	server := &sshexec.Client{Host: settings.Host, Port: settings.Port, User: settings.User, Command: settings.SSHCommand}
	_, err = server.Run(t.Context(), "create-project", "--submit-type", "FAST_FORWARD_ONLY", "--empty-commit",
		"--branch", "main", "fast-forward")
	if err != nil {
		t.Fatal(err)
	}
	dir := cloneProject(t, "fast-forward")

	// Two changes on main's first commit; submitting one leaves the other behind.
	commitFile(t, dir, "first.txt", "first\n", "First of two")
	gerritStderr(t, "push")
	runGit(t, dir, "reset", "--quiet", "--hard", "origin/main")
	commitFile(t, dir, "second.txt", "second\n", "Second of two")
	gerritStderr(t, "push")
	ids := map[string]string{}
	for _, ch := range decode[[]struct {
		Number  int
		Subject string
	}](t, gerrit(t, "change", "list", "--json")) {
		ids[ch.Subject] = strconv.Itoa(ch.Number)
	}
	first, second := ids["First of two"], ids["Second of two"]
	if code, out, _ := gerritExit(t, "change", "conflicts", first); code != 0 {
		t.Fatalf("conflicts of change %s on top of main: exit %d, %q", first, code, out)
	}
	gerrit(t, "review", first, "-l", "Code-Review=+2")
	gerrit(t, "change", "submit", first, "--yes")

	code, out, stderr := gerritExit(t, "change", "conflicts")
	if code != 1 || !strings.Contains(out, "only takes fast-forwards, so it needs a rebase") ||
		!strings.Contains(stderr, "gerrit change rebase "+second) {
		t.Fatalf("conflicts of change %s behind main: exit %d, %q, %q; want a rebase", second, code, out, stderr)
	}
	gerrit(t, "change", "rebase", second)
	if code, out, _ := gerritExit(t, "change", "conflicts", second); code != 0 {
		t.Fatalf("conflicts after the rebase: exit %d, %q; want it clean", code, out)
	}
}

func TestRebaseChain(t *testing.T) {
	// With the dev config's HTTP access token, then over SSH alone.
	for _, name := range []string{"rest", "ssh"} {
		t.Run(name, func(t *testing.T) {
			dir := cloneSandbox(t)
			if name == "ssh" {
				t.Setenv("GERRIT_CONFIG", withoutToken(t))
			}
			patchSet := func(number string) int {
				return decode[struct{ CurrentPatchSet struct{ Number int } }](t,
					gerrit(t, "change", "view", number, "--json")).CurrentPatchSet.Number
			}
			// moveMain merges a change of file into main.
			moveMain := func(file string) {
				subject := "Move main under " + file
				runGit(t, dir, "fetch", "--quiet")
				runGit(t, dir, "reset", "--quiet", "--hard", "origin/main")
				commitFile(t, dir, file, "theirs\n", subject)
				gerritStderr(t, "push")
				number := sandboxChange(t, subject)
				gerrit(t, "review", number, "-l", "Code-Review=+2")
				gerrit(t, "change", "submit", number, "--yes")
			}

			var chain []string
			for _, part := range []string{"bottom", "middle", "top"} {
				commitFile(t, dir, name+"-"+part+".txt", "ours\n", "Chain "+name+" "+part)
			}
			gerritStderr(t, "push")
			for _, part := range []string{"bottom", "middle", "top"} {
				chain = append(chain, sandboxChange(t, "Chain "+name+" "+part))
			}
			top := chain[2]

			if out := gerrit(t, "change", "rebase", top, "--chain"); strings.Count(out, "already up to date") != 3 {
				t.Fatalf("rebase of an up-to-date chain = %q, want nothing to do for all 3", out)
			}
			moveMain(name + "-unrelated.txt")
			if out := gerrit(t, "change", "rebase", top, "--chain"); strings.Count(out, "it is now patch set 2.") != 3 {
				t.Fatalf("rebase --chain = %q, want all 3 changes at patch set 2", out)
			}

			// The middle change conflicts: over REST nothing moves, over SSH the bottom one does.
			moveMain(name + "-middle.txt")
			msg := gerritFails(t, "change", "rebase", top, "--chain")
			kept, bottom := "nothing was rebased", 2
			if name == "ssh" {
				kept, bottom = "1 change below it stayed rebased", 3
			}
			if !strings.Contains(msg, "change "+chain[1]+" can't be rebased") || !strings.Contains(msg, kept) {
				t.Fatalf("rebase --chain with a conflict: %q, want change %s named and %q", msg, chain[1], kept)
			}
			if got := []int{patchSet(chain[0]), patchSet(chain[1]), patchSet(top)}; !slices.Equal(got, []int{bottom, 2, 2}) {
				t.Fatalf("patch sets after the conflict = %v, want %v", got, []int{bottom, 2, 2})
			}
		})
	}
}
