//go:build integration

package itest_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/config"
	"github.com/mcshaman/gerrit-cli/internal/gerritrest"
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
	{"chain_patch_sets.json", []string{"query", "--format=JSON", "--current-patch-set", "--patch-sets", "--", "change:8"}},
	{"chain_open.json", []string{
		"query", "--format=JSON", "--current-patch-set", "--dependencies", "--",
		"project:tools/cli", "branch:main", "status:open",
	}},
	// Changes 1, 2 and 3 only: the seed updates them one after the other, so their order is
	// the same on every recording.
	{"change_list.json", []string{
		"query", "--format=JSON", "--current-patch-set", "--files", "--all-reviewers", "--", "change:1 OR change:2 OR change:3",
	}},
	{"change_list_submittable.json", []string{
		"query", "--format=JSON", "--", "(", "change:1 OR change:2 OR change:3", ")", "status:open", "is:submittable",
	}},
	{"chain_submittable.json", []string{
		"query", "--format=JSON", "--", "project:tools/cli", "branch:main", "status:open", "is:submittable",
	}},
	{"chain_mergeable.json", []string{
		"query", "--format=JSON", "--", "project:tools/cli", "branch:main", "status:open", "is:mergeable",
	}},
}

// restRecordings are the REST API replies behind internal/cli's golden files, recorded after
// the SSH ones so adding one doesn't renumber the stand-ins for hashes above.
var restRecordings = []struct{ file, path string }{
	{"rest_change_1.json", "changes/1?o=SUBMIT_REQUIREMENTS&o=DETAILED_LABELS&o=DETAILED_ACCOUNTS"},
	{"rest_mergeable_1.json", "changes/1/revisions/current/mergeable"},
	{"rest_change_list.json", "changes/?q=change:3+OR+change:2+OR+change:1&n=3&o=SUBMIT_REQUIREMENTS&o=DETAILED_LABELS&o=DETAILED_ACCOUNTS"},
}

// postRecordings are the replies to REST requests that change something. They come last, so
// the others show the seeded server.
var postRecordings = []struct{ file, path string }{
	{"rest_rebase_chain_10.json", "changes/10/rebase:chain"},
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
	rest := &gerritrest.Client{URL: settings.HTTPURL, User: settings.HTTPUser, Token: settings.HTTPToken}
	var files, replies []string
	for _, r := range recordings {
		out, err := c.Run(t.Context(), r.args...)
		if err != nil {
			t.Fatalf("%s: %v", r.file, err)
		}
		reply := string(out)
		if r.args[0] == "query" {
			reply = orderChanges(reply)
		}
		files, replies = append(files, r.file), append(replies, reply)
	}
	for _, r := range restRecordings {
		out, err := rest.Get(t.Context(), r.path)
		if err != nil {
			t.Fatalf("%s: %v", r.file, err)
		}
		files, replies = append(files, r.file), append(replies, orderRESTChanges(string(out)))
	}
	for _, r := range postRecordings {
		out, err := rest.Post(t.Context(), r.path)
		if err != nil {
			t.Fatalf("%s: %v", r.file, err)
		}
		files, replies = append(files, r.file), append(replies, string(out))
	}
	dir := filepath.Join("..", "cli", "testdata", "gerrit")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, reply := range stabilize(replies) {
		if err := os.WriteFile(filepath.Join(dir, files[i]), []byte(reply), 0o644); err != nil { //nolint:gosec // test fixtures
			t.Fatal(err)
		}
	}
}

// orderChanges puts the changes in a query reply in the order Gerrit gives changes updated
// at the same moment: highest number first, with the stats line last. Gerrit sorts by when a
// change was last updated, to the second, so how the seeding's updates fall across seconds
// would otherwise decide the order; stabilize then gives every change the same time anyway.
func orderChanges(reply string) string {
	type line struct {
		text   string
		number int // 0 for a line that isn't a change, such as the stats
	}
	var changes, others []line
	for text := range strings.Lines(reply) {
		var l struct {
			Type   string `json:"type"`
			Number int    `json:"number"`
		}
		if err := json.Unmarshal([]byte(text), &l); err != nil || l.Type != "" || l.Number == 0 {
			others = append(others, line{text: text})
			continue
		}
		changes = append(changes, line{text: text, number: l.Number})
	}
	slices.SortStableFunc(changes, func(a, b line) int { return b.number - a.number })
	var b strings.Builder
	for _, l := range append(changes, others...) {
		b.WriteString(l.text)
	}
	return b.String()
}

// orderRESTChanges is orderChanges for a REST API reply that lists changes; any other reply
// stays as it is. The changes keep Gerrit's exact bytes.
func orderRESTChanges(reply string) string {
	var changes []json.RawMessage
	if err := json.Unmarshal([]byte(reply), &changes); err != nil {
		return reply
	}
	number := func(raw json.RawMessage) int {
		var ch struct {
			Number int `json:"_number"`
		}
		_ = json.Unmarshal(raw, &ch)
		return ch.Number
	}
	slices.SortStableFunc(changes, func(a, b json.RawMessage) int { return number(b) - number(a) })
	parts := make([]string, len(changes))
	for i, ch := range changes {
		parts[i] = string(ch)
	}
	return "\n[" + strings.Join(parts, ",") + "]\n"
}

var (
	timestamp = regexp.MustCompile(`"(createdOn|lastUpdated|timestamp|grantedOn)":\d+`)
	// The REST API's timestamps, e.g. "date":"2026-12-15 03:38:14.000000000".
	restTime  = regexp.MustCompile(`"(date|created|updated|submitted|last_update)":"[\d-]+ [\d:.]+"`)
	hash      = regexp.MustCompile(`[0-9a-f]{40}`)
	serverURL = regexp.MustCompile(`https?://[^/"\s]+/`)
	// The address in a patch set's fetch commands, which holds the container's ID.
	sshURL  = regexp.MustCompile(`ssh://[^/"\s]+/`)
	runTime = regexp.MustCompile(`"runTimeMilliseconds":\d+`)
)

// stabilize replaces what differs between recordings, so recording again gives the same
// files: every timestamp becomes one fixed time (seeding takes a second or two, so which
// events share a second varies), hashes become stand-ins (identify, nameParents), approvals
// are sorted, and the server's address becomes review.example.com.
func stabilize(replies []string) []string {
	const fixedTime = `"$1":1764900000` // 2025-12-05 02:00 UTC
	names := identify(replies)
	// standIns are the stand-ins already in the text, which look like hashes too.
	standIns := map[string]bool{}
	for _, n := range names {
		standIns[n] = true
	}
	others := map[string]string{}
	out := make([]string, len(replies))
	for i, reply := range replies {
		reply = timestamp.ReplaceAllString(reply, fixedTime)
		reply = restTime.ReplaceAllString(reply, `"$1":"2025-12-05 02:00:00.000000000"`)
		reply = sortApprovals(reply)
		reply = nameParents(reply, names, standIns)
		reply = hash.ReplaceAllStringFunc(reply, func(s string) string {
			switch name, ok := names[s]; {
			case standIns[s]:
				return s
			case ok:
				return name
			}
			if _, ok := others[s]; !ok {
				others[s] = fmt.Sprintf("%07x%033d", len(others)+1, 0)
			}
			return others[s]
		})
		reply = serverURL.ReplaceAllString(reply, "https://review.example.com/")
		reply = sshURL.ReplaceAllString(reply, "ssh://review.example.com:29418/")
		out[i] = runTime.ReplaceAllString(reply, `"runTimeMilliseconds":0`)
	}
	return out
}

// patchSetRef matches a patch set's ref, refs/changes/<last two digits>/<change>/<patch set>.
var patchSetRef = regexp.MustCompile(`^refs/changes/\d+/(\d+)/(\d+)$`)

// identify names the hashes in replies by what they are, so a stand-in doesn't depend on
// where the hash first appears: change 3's Change-Id becomes Ic000003000…, and the revision
// of change 1's patch set 2 becomes a001002000…, which still reads as such when shortened to
// 7 characters. Other hashes, such as branch commits, are left for stabilize to number.
func identify(replies []string) map[string]string {
	names := map[string]string{}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case []any:
			for _, e := range v {
				walk(e)
			}
		case map[string]any:
			// A change over SSH (id, number) or REST (change_id, _number).
			for _, keys := range [][2]string{{"id", "number"}, {"change_id", "_number"}} {
				id, _ := v[keys[0]].(string)
				n, _ := v[keys[1]].(float64)
				if len(id) == 41 && id[0] == 'I' && n > 0 {
					names[id[1:]] = fmt.Sprintf("c%06d%033d", int(n), 0)
				}
			}
			// A patch set, or a dependency on one: its revision and ref.
			rev, _ := v["revision"].(string)
			ref, _ := v["ref"].(string)
			if m := patchSetRef.FindStringSubmatch(ref); m != nil && len(rev) == 40 {
				change, _ := strconv.Atoi(m[1])
				ps, _ := strconv.Atoi(m[2])
				names[rev] = fmt.Sprintf("a%03d%03d%033d", change, ps, 0)
			}
			for _, e := range v {
				walk(e)
			}
		}
	}
	for _, reply := range replies {
		// An SSH query reply has a JSON object per line; a REST reply is one JSON value.
		for _, part := range append(strings.Split(reply, "\n"), reply) {
			var v any
			if json.Unmarshal([]byte(part), &v) == nil {
				walk(v)
			}
		}
	}
	return names
}

// patchSetParents matches a patch set's parents and the ref that follows them.
var patchSetParents = regexp.MustCompile(`"parents":\[([^\]]*)\],"ref":"refs/changes/\d+/(\d+)/(\d+)"`)

// nameParents names each parent of a patch set that isn't itself a patch set in names after
// the patch set, and adds the names to standIns: the first parent of change 3's patch set 1 becomes b0030010…. A branch's
// commit can't be named by what it is: projects created in the same second get the same
// empty initial commit, and in different seconds different ones.
func nameParents(reply string, names map[string]string, standIns map[string]bool) string {
	return patchSetParents.ReplaceAllStringFunc(reply, func(m string) string {
		sub := patchSetParents.FindStringSubmatch(m)
		change, _ := strconv.Atoi(sub[2])
		ps, _ := strconv.Atoi(sub[3])
		i := 0
		parents := hash.ReplaceAllStringFunc(sub[1], func(h string) string {
			i++
			if name, ok := names[h]; ok {
				return name
			}
			name := fmt.Sprintf("b%03d%03d%d%032d", change, ps, i-1, 0)
			standIns[name] = true
			return name
		})
		return strings.Replace(m, sub[1], parents, 1)
	})
}

var approvalsKey = regexp.MustCompile(`"approvals":\[`)

// sortApprovals sorts each list of approvals in a query reply by label, then voter: Gerrit
// lists votes cast in the same second in any order. The approvals keep Gerrit's exact bytes.
func sortApprovals(reply string) string {
	var b strings.Builder
	for {
		loc := approvalsKey.FindStringIndex(reply)
		if loc == nil {
			b.WriteString(reply)
			return b.String()
		}
		start := loc[1] - 1 // the "["
		dec := json.NewDecoder(strings.NewReader(reply[start:]))
		var approvals []json.RawMessage
		if err := dec.Decode(&approvals); err != nil {
			b.WriteString(reply)
			return b.String()
		}
		key := func(raw json.RawMessage) string {
			var a struct {
				Type string `json:"type"`
				By   struct {
					Username string `json:"username"`
					Email    string `json:"email"`
				} `json:"by"`
			}
			_ = json.Unmarshal(raw, &a)
			return a.Type + "\x00" + a.By.Username + "\x00" + a.By.Email
		}
		slices.SortStableFunc(approvals, func(x, y json.RawMessage) int { return strings.Compare(key(x), key(y)) })
		parts := make([]string, len(approvals))
		for i, a := range approvals {
			parts[i] = string(a)
		}
		b.WriteString(reply[:start] + "[" + strings.Join(parts, ",") + "]")
		reply = reply[start+int(dec.InputOffset()):]
	}
}

func TestOrderChanges(t *testing.T) {
	reply := `{"project":"tools/cli","number":8}
{"project":"tools/cli","number":3}
{"project":"tools/cli","number":10}
{"project":"tools/cli","number":9}
{"type":"stats","rowCount":4}
`
	want := `{"project":"tools/cli","number":10}
{"project":"tools/cli","number":9}
{"project":"tools/cli","number":8}
{"project":"tools/cli","number":3}
{"type":"stats","rowCount":4}
`
	if got := orderChanges(reply); got != want {
		t.Fatalf("orderChanges() =\n%s\nwant\n%s", got, want)
	}
	// An error reply, or one without changes, stays as it is.
	for _, reply := range []string{`{"type":"error","message":"bad query"}` + "\n", `{"type":"stats","rowCount":0}` + "\n"} {
		if got := orderChanges(reply); got != reply {
			t.Errorf("orderChanges(%q) = %q, want it unchanged", reply, got)
		}
	}
}

func TestOrderRESTChanges(t *testing.T) {
	got := orderRESTChanges("\n" + `[{"_number":1,"a":"\u003d"},{"_number":3}]` + "\n")
	if want := "\n" + `[{"_number":3},{"_number":1,"a":"\u003d"}]` + "\n"; got != want {
		t.Errorf("orderRESTChanges() = %q, want %q", got, want)
	}
	if reply := `{"_number":1}`; orderRESTChanges(reply) != reply {
		t.Errorf("orderRESTChanges(%q) changed it", reply)
	}
}

func TestStabilize(t *testing.T) {
	rev := func(c byte) string { return strings.Repeat(string(c), 40) }
	replies := []string{
		// A hash outside a patch set's parents gets a plain number; as a parent it's named
		// after the patch set, unless it's a patch set itself.
		`{"revision":"` + rev('f') + `"}` + "\n",
		`{"number":4,"currentPatchSet":{"number":1,"revision":"` + rev('3') + `","ref":"refs/changes/04/4/1"}}` + "\n",
		`{"id":"I` + rev('1') + `","number":3,"currentPatchSet":{"number":2,"revision":"` + rev('2') + `","parents":["` + rev('f') + `","` + rev('3') + `"],"ref":"refs/changes/03/3/2",` +
			`"approvals":[{"type":"Verified","value":"1","by":{"username":"ci"}},{"type":"Code-Review","value":"2","by":{"username":"bob"}},{"type":"Code-Review","value":"1","by":{"username":"alice"}}]}}` + "\n" +
			`{"type":"stats","rowCount":1}` + "\n",
		`{"change_id":"I` + rev('1') + `","_number":3,"meta_rev_id":"` + rev('e') + `"}`,
	}
	got := stabilize(replies)
	want := []string{
		`{"revision":"0000001000000000000000000000000000000000"}` + "\n",
		`{"number":4,"currentPatchSet":{"number":1,"revision":"a004001000000000000000000000000000000000","ref":"refs/changes/04/4/1"}}` + "\n",
		`{"id":"Ic000003000000000000000000000000000000000","number":3,"currentPatchSet":{"number":2,"revision":"a003002000000000000000000000000000000000","parents":["b003002000000000000000000000000000000000","a004001000000000000000000000000000000000"],"ref":"refs/changes/03/3/2",` +
			`"approvals":[{"type":"Code-Review","value":"1","by":{"username":"alice"}},{"type":"Code-Review","value":"2","by":{"username":"bob"}},{"type":"Verified","value":"1","by":{"username":"ci"}}]}}` + "\n" +
			`{"type":"stats","rowCount":1}` + "\n",
		`{"change_id":"Ic000003000000000000000000000000000000000","_number":3,"meta_rev_id":"0000002000000000000000000000000000000000"}`,
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("stabilize()[%d] =\n%s\nwant\n%s", i, got[i], want[i])
		}
	}
}
