package gerrit_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/gerrit/gerrittest"
)

const (
	changePath    = "changes/5?o=SUBMIT_REQUIREMENTS&o=DETAILED_LABELS&o=DETAILED_ACCOUNTS"
	mergeablePath = "changes/5/revisions/current/mergeable"
)

// A hand-written reply covering what the Docker Gerrit's doesn't: several labels in one
// requirement, an override, a requirement that doesn't apply, and two trigger labels.
const restChange = `{"status":"NEW",
"labels":{
 "Code-Review":{"all":[{"value":0,"username":"bob"},{"value":-1,"name":"Carol","username":"carol"},{"value":2,"name":"Alice","username":"alice"}]},
 "Verified":{"all":[{"value":1,"name":"CI","username":"ci"}]},
 "Release-Approved":{"all":[]},
 "Trigger-Build":{"all":[{"value":1,"name":"Alice","username":"alice"}]},
 "Another-Trigger":{},
 "Unused":{"all":[]}
},
"submit_requirements":[
 {"name":"Code-Review","status":"UNSATISFIED","submittability_expression_result":{"expression":"label:Code-Review=MAX AND -label:Code-Review=MIN"}},
 {"name":"Verified","status":"OVERRIDDEN","submittability_expression_result":{"expression":"label1:Verified=MAX"},"override_expression_result":{"expression":"label:\"Release-Approved\"=+1"}},
 {"name":"No-Unresolved-Comments","status":"NOT_APPLICABLE","submittability_expression_result":{"expression":"-has:unresolved label:Unused=+1"}}
]}`

func TestGetSubmitStatus(t *testing.T) {
	fake := gerrittest.New().ReplyREST(restChange, changePath).ReplyREST(`{"mergeable":false}`, mergeablePath)
	got, err := gerrit.GetSubmitStatus(t.Context(), fake, 5)
	if err != nil {
		t.Fatalf("GetSubmitStatus() error = %v", err)
	}
	alice := gerrit.Account{Name: "Alice", Username: "alice"}
	no := false
	want := gerrit.SubmitStatus{
		Requirements: []gerrit.Requirement{
			{Name: "Code-Review", Status: "UNSATISFIED", Labels: []string{"Code-Review"}},
			{Name: "Verified", Status: "OVERRIDDEN", Labels: []string{"Verified", "Release-Approved"}},
		},
		Votes: map[string][]gerrit.Voter{
			"Code-Review":   {{Account: alice, Value: 2}, {Account: gerrit.Account{Name: "Carol", Username: "carol"}, Value: -1}},
			"Verified":      {{Account: gerrit.Account{Name: "CI", Username: "ci"}, Value: 1}},
			"Trigger-Build": {{Account: alice, Value: 1}},
		},
		// Unused is only in a requirement that doesn't apply: still not a trigger.
		Triggers:  []string{"Another-Trigger", "Trigger-Build"},
		Mergeable: &no,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GetSubmitStatus() =\n%+v\nwant\n%+v", got, want)
	}
	if !got.Requirements[1].Satisfied() || got.Requirements[0].Satisfied() {
		t.Fatal("Satisfied() should be true for OVERRIDDEN only")
	}
}

func TestGetSubmitStatusClosed(t *testing.T) {
	// A closed change's mergeability isn't asked for; the request may fail.
	fake := gerrittest.New().ReplyREST(`{"status":"MERGED"}`, changePath).FailREST(errors.New("409 Conflict"), mergeablePath)
	got, err := gerrit.GetSubmitStatus(t.Context(), fake, 5)
	if err != nil || got.Mergeable != nil {
		t.Fatalf("GetSubmitStatus(merged) = %+v, %v; want no mergeability", got, err)
	}
}

func TestGetSubmitStatusErrors(t *testing.T) {
	tests := map[string]struct {
		fake *gerrittest.Fake
		want string
	}{
		"request":         {gerrittest.New().FailREST(errors.New("down"), changePath).ReplyREST(`{}`, mergeablePath), "get the submit requirements of change 5: down"},
		"reply":           {gerrittest.New().ReplyREST(`[`, changePath).ReplyREST(`{}`, mergeablePath), "unexpected reply"},
		"mergeable":       {gerrittest.New().ReplyREST(`{"status":"NEW"}`, changePath).FailREST(errors.New("down"), mergeablePath), "check whether change 5 merges: down"},
		"mergeable reply": {gerrittest.New().ReplyREST(`{"status":"NEW"}`, changePath).ReplyREST(`[`, mergeablePath), "check whether change 5 merges: unexpected reply"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := gerrit.GetSubmitStatus(t.Context(), tt.fake, 5); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("GetSubmitStatus() error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestGetSubmitStatuses(t *testing.T) {
	const options = "&o=SUBMIT_REQUIREMENTS&o=DETAILED_LABELS&o=DETAILED_ACCOUNTS"
	// More changes than fit in one request.
	changes := make([]int, 101)
	terms := make([]string, 100)
	for i := range changes {
		changes[i] = i + 1
		if i < len(terms) {
			terms[i] = fmt.Sprintf("change:%d", i+1)
		}
	}
	first := "changes/?q=" + strings.Join(terms, "+OR+") + "&n=100" + options
	second := "changes/?q=change:101&n=1" + options
	fake := gerrittest.New().
		ReplyREST(`[{"_number":2,"status":"NEW"},{"_number":1,"status":"MERGED"}]`, first).
		ReplyREST("["+strings.Replace(restChange, "{", `{"_number":101,`, 1)+"]", second)
	got, err := gerrit.GetSubmitStatuses(t.Context(), fake, changes)
	if err != nil {
		t.Fatalf("GetSubmitStatuses() error = %v", err)
	}
	if len(got) != 3 || len(got[101].Requirements) != 2 || got[101].Mergeable != nil {
		t.Fatalf("GetSubmitStatuses() = %+v, want changes 1, 2 and 101", got)
	}

	for want, fake := range map[string]*gerrittest.Fake{
		"submit requirements: down": gerrittest.New().FailREST(errors.New("down"), second),
		"unexpected reply":          gerrittest.New().ReplyREST(`{}`, second),
	} {
		if _, err := gerrit.GetSubmitStatuses(t.Context(), fake, []int{101}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("GetSubmitStatuses() error = %v, want it to contain %q", err, want)
		}
	}
}
