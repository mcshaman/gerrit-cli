package gerrit_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/gerrit/gerrittest"
)

const twoChanges = `{"project":"demo","branch":"main","id":"I1111","number":101,"subject":"Add a thing","owner":{"name":"Alice Example","username":"alice"},"url":"https://review.example.com/c/demo/+/101","status":"NEW","open":true,"lastUpdated":1765000000}
{"project":"demo","branch":"stable","id":"I1111","number":102,"subject":"Add a thing","owner":{"username":"bob"},"url":"https://review.example.com/c/demo/+/102","status":"NEW","open":true,"lastUpdated":1765000100}
{"type":"stats","rowCount":2,"runTimeMilliseconds":3,"moreChanges":false}
`

func TestQueryChanges(t *testing.T) {
	fake := gerrittest.New().Reply(twoChanges, "query", "--format=JSON", "--", "status:open", "project:demo")

	got, err := gerrit.QueryChanges(t.Context(), fake, []string{"status:open", "project:demo"}, false)
	if err != nil {
		t.Fatalf("QueryChanges() error = %v", err)
	}
	if len(got) != 2 || got[0].Number != 101 || got[1].Owner.Display() != "bob" {
		t.Fatalf("QueryChanges() = %+v", got)
	}
}

func TestQueryChangesErrors(t *testing.T) {
	tests := map[string]*gerrittest.Fake{
		"server error line": gerrittest.New().Reply(`{"type":"error","message":"bad query"}`+"\n", "query", "--format=JSON", "--", "x:y"),
		"not JSON":          gerrittest.New().Reply("oops\n", "query", "--format=JSON", "--", "x:y"),
		"transport":         gerrittest.New().Fail(errors.New("down"), "query", "--format=JSON", "--", "x:y"),
	}
	for name, fake := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := gerrit.QueryChanges(t.Context(), fake, []string{"x:y"}, false); err == nil {
				t.Fatal("QueryChanges() error = nil, want an error")
			}
		})
	}
	if _, err := gerrit.QueryChanges(t.Context(), gerrittest.New(), nil, false); err == nil {
		t.Fatal("QueryChanges(no terms) error = nil")
	}
}

func detailArgs(id string) []string {
	return []string{"query", "--format=JSON", "--current-patch-set", "--files", "--comments", "--all-reviewers", "--commit-message", "--", "change:" + id}
}

func TestGetChange(t *testing.T) {
	one := strings.SplitN(twoChanges, "\n", 2)[0] + "\n" + `{"type":"stats","rowCount":1}` + "\n"
	fake := gerrittest.New().
		Reply(one, detailArgs("101")...).
		Reply(`{"type":"stats","rowCount":0}`+"\n", detailArgs("999")...).
		Reply(twoChanges, detailArgs("I1111")...)

	ch, err := gerrit.GetChange(t.Context(), fake, "101")
	if err != nil || ch.Number != 101 {
		t.Fatalf("GetChange(101) = %+v, %v", ch, err)
	}
	if _, err := gerrit.GetChange(t.Context(), fake, "999"); !errors.Is(err, gerrit.ErrNotFound) {
		t.Fatalf("GetChange(999) error = %v, want ErrNotFound", err)
	}
	if _, err := gerrit.GetChange(t.Context(), fake, "I1111"); err == nil || !strings.Contains(err.Error(), "101, 102") {
		t.Fatalf("GetChange(ambiguous) error = %v, want one listing 101, 102", err)
	}
	if _, err := gerrit.GetChange(t.Context(), fake, "1 OR 2"); err == nil {
		t.Fatal("GetChange(with spaces) error = nil")
	}
}

func TestTerm(t *testing.T) {
	tests := []struct{ op, value, want string }{
		{"owner", "alice", "owner:alice"},
		{"owner", "alice@example.com", "owner:alice@example.com"},
		{"owner", "Alice Example", `owner:"Alice Example"`},
		{"topic", `say "hi"`, `topic:"say \"hi\""`},
		{"topic", "", `topic:""`},
	}
	for _, tt := range tests {
		if got := gerrit.Term(tt.op, tt.value); got != tt.want {
			t.Errorf("Term(%q, %q) = %s, want %s", tt.op, tt.value, got, tt.want)
		}
	}
}

func TestAccountDisplay(t *testing.T) {
	tests := []struct {
		a    gerrit.Account
		want string
	}{
		{gerrit.Account{Name: "Alice", Username: "alice", Email: "a@example.com"}, "Alice"},
		{gerrit.Account{Username: "alice", Email: "a@example.com"}, "alice"},
		{gerrit.Account{Email: "a@example.com"}, "a@example.com"},
	}
	for _, tt := range tests {
		if got := tt.a.Display(); got != tt.want {
			t.Errorf("%+v.Display() = %q, want %q", tt.a, got, tt.want)
		}
	}
}

func TestChangeFilterTerms(t *testing.T) {
	tests := []struct {
		name   string
		filter gerrit.ChangeFilter
		want   string
	}{
		{"default", gerrit.ChangeFilter{}, "status:open"},
		{"fields", gerrit.ChangeFilter{
			Owner: "Alice Example", Reviewer: "self", Project: "tools/cli", Branch: "main",
			Topic: "speed", Status: "merged", Limit: 10, Extra: []string{"is:wip"},
		}, `status:merged|owner:"Alice Example"|reviewer:self|project:tools/cli|branch:main|topic:speed|is:wip|limit:10`},
		{"all", gerrit.ChangeFilter{Status: "all", Limit: 5}, "(status:open OR status:closed)|limit:5"},
		{"all with operator", gerrit.ChangeFilter{Status: "all", Owner: "self"}, "owner:self"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.filter.Terms()
			if err != nil {
				t.Fatalf("Terms() error = %v", err)
			}
			if strings.Join(got, "|") != tt.want {
				t.Fatalf("Terms() = %q, want %q", strings.Join(got, "|"), tt.want)
			}
		})
	}
}

func TestChangeFilterTermsErrors(t *testing.T) {
	for _, f := range []gerrit.ChangeFilter{{Status: "pending"}, {Limit: -1}} {
		if _, err := f.Terms(); err == nil {
			t.Errorf("Terms(%+v) error = nil, want an error", f)
		}
	}
}

func TestQueryChangesCountsSizeFromFiles(t *testing.T) {
	// Gerrit before 3.15 counts the commit message in its totals; the files don't.
	reply := `{"number":1,"currentPatchSet":{"number":2,"sizeInsertions":19,"sizeDeletions":3,"files":[` +
		`{"file":"/COMMIT_MSG","insertions":9},{"file":"README.md","insertions":3,"deletions":1},` +
		`{"file":"src/bar.go","insertions":7,"deletions":2},{"file":"/PATCHSET_LEVEL"}]},` +
		`"patchSets":[{"number":1,"sizeInsertions":4,"sizeDeletions":1}]}`
	fake := gerrittest.New().Reply(reply, "query", "--format=JSON", "--", "change:1")
	got, err := gerrit.QueryChanges(t.Context(), fake, []string{"change:1"}, false)
	if err != nil || len(got) != 1 {
		t.Fatalf("QueryChanges() = %+v, %v", got, err)
	}
	if ps := got[0].CurrentPatchSet; ps.SizeInsertions != 10 || ps.SizeDeletions != 3 || len(ps.ChangedFiles()) != 2 {
		t.Fatalf("current patch set = +%d -%d, %d files; want +10 -3, 2 files", ps.SizeInsertions, ps.SizeDeletions, len(ps.ChangedFiles()))
	}
	// Without --files, Gerrit's totals are all there is.
	if ps := got[0].PatchSets[0]; ps.SizeInsertions != 4 || ps.SizeDeletions != 1 {
		t.Fatalf("patch set 1 = +%d -%d, want Gerrit's +4 -1", ps.SizeInsertions, ps.SizeDeletions)
	}
}
