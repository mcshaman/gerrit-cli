//go:build integration

package itest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/config"
	"github.com/mcshaman/gerrit-cli/internal/sshexec"
)

// recording is one Gerrit reply the unit tests replay: what to run and where to save it.
type recording struct {
	file string
	args []string
}

// recordings are the replies behind internal/cli's golden files. Their order is fixed, so
// the stand-ins for hashes come out the same on every recording.
var recordings = []recording{
	{"version.txt", []string{"version"}},
	{"projects.json", []string{"ls-projects", "--format", "JSON"}},
	{"projects_limited.json", []string{"ls-projects", "--format", "JSON", "--limit", "2"}},
	{"projects_description.json", []string{"ls-projects", "--format", "JSON", "--prefix", "tools/", "--description"}},
	{"groups.txt", []string{"ls-groups", "--verbose"}},
	{"members.txt", []string{"ls-members", "Release Team"}},
	{"changes.json", []string{"query", "--format=JSON", "--", "status:open", "project:demo"}},
	{"change_detail.json", []string{
		"query", "--format=JSON", "--current-patch-set", "--files", "--comments", "--all-reviewers",
		"--commit-message", "--dependencies", "--", "change:1",
	}},
	// The Docker Gerrit, like most, doesn't compute mergeability, so this is its error reply.
	{"change_mergeable.json", []string{"query", "--format=JSON", "--", "change:1", "is:mergeable"}},
	{"change_current.json", []string{"query", "--format=JSON", "--current-patch-set", "--", "change:1"}},
	{"change_patch_sets.json", []string{"query", "--format=JSON", "--current-patch-set", "--patch-sets", "--", "change:1"}},
	{"chain_top.json", []string{"query", "--format=JSON", "--current-patch-set", "--dependencies", "--", "change:10"}},
	{"chain_open.json", []string{
		"query", "--format=JSON", "--current-patch-set", "--dependencies", "--",
		"project:tools/cli", "branch:main", "status:open",
	}},
	// Changes 1, 2 and 3 only: the seed updates them one after the other, so their order is
	// the same on every recording.
	{"change_list.json", []string{"query", "--format=JSON", "--current-patch-set", "--", "change:1 OR change:2 OR change:3"}},
	{"change_list_submittable.json", []string{"query", "--format=JSON", "--", "(", "change:1 OR change:2 OR change:3", ")", "is:submittable"}},
}

// TestRecordFixtures saves the replies in recordings to internal/cli/testdata/gerrit.
// It runs only from scripts/record_fixtures.sh, right after the server was seeded.
func TestRecordFixtures(t *testing.T) {
	if os.Getenv("GERRIT_RECORD") == "" {
		t.Skip("records only from scripts/record_fixtures.sh")
	}
	settings, _, err := config.Load(os.Getenv("GERRIT_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	c := &sshexec.Client{
		Host:    settings.Host,
		Port:    settings.Port,
		User:    settings.User,
		Command: settings.SSHCommand,
	}
	replies := make([]string, len(recordings))
	for i, r := range recordings {
		out, err := c.Run(t.Context(), r.args...)
		if err != nil {
			t.Fatalf("%s: %v", r.file, err)
		}
		replies[i] = string(out)
	}
	dir := filepath.Join("..", "cli", "testdata", "gerrit")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, reply := range stabilize(replies) {
		if err := os.WriteFile(filepath.Join(dir, recordings[i].file), []byte(reply), 0o644); err != nil { //nolint:gosec // test fixtures
			t.Fatal(err)
		}
	}
}

var (
	timestamp = regexp.MustCompile(`"(createdOn|lastUpdated|timestamp|grantedOn)":\d+`)
	hash      = regexp.MustCompile(`[0-9a-f]{40}`)
	serverURL = regexp.MustCompile(`https?://[^/"\s]+/`)
	runTime   = regexp.MustCompile(`"runTimeMilliseconds":\d+`)
)

// stabilize replaces what differs between recordings, so recording again gives the same
// files: every timestamp becomes one fixed time (seeding takes a second or two, so which
// events share a second varies), hashes are numbered in the order they first appear, and the
// server's address becomes review.example.com.
func stabilize(replies []string) []string {
	const fixedTime = `"$1":1764900000` // 2025-12-05 02:00 UTC
	hashes := map[string]string{}
	out := make([]string, len(replies))
	for i, reply := range replies {
		reply = timestamp.ReplaceAllString(reply, fixedTime)
		reply = hash.ReplaceAllStringFunc(reply, func(s string) string {
			if _, ok := hashes[s]; !ok {
				hashes[s] = fmt.Sprintf("%040x", len(hashes)+1)
			}
			return hashes[s]
		})
		reply = serverURL.ReplaceAllString(reply, "https://review.example.com/")
		out[i] = runTime.ReplaceAllString(reply, `"runTimeMilliseconds":0`)
	}
	return out
}
