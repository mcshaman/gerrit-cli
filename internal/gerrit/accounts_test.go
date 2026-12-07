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

func TestRecentAccounts(t *testing.T) {
	var page1 strings.Builder
	for i := range 500 {
		owner := `{"name":"Alice Example","username":"alice"}`
		if i == 0 {
			owner = `{"username":"alice"}` // a later entry with a name wins
		}
		fmt.Fprintf(&page1, `{"number":%d,"owner":%s,"allReviewers":[{"name":"Bob Example","username":"bob"},{"email":"ci@example.com"},{}]}`+"\n", i+1, owner)
	}
	page1.WriteString(`{"type":"stats","rowCount":500,"moreChanges":true}` + "\n")
	page2 := `{"number":900,"owner":{"name":"Carol Example","email":"carol@example.com","username":"carol"}}` + "\n" +
		`{"type":"stats","rowCount":1,"moreChanges":false}` + "\n"
	fake := gerrittest.New().
		Reply(page1.String(), "query", "--format=JSON", "--all-reviewers", "--start", "0", "--", "-age:90d", "limit:500").
		Reply(page2, "query", "--format=JSON", "--all-reviewers", "--start", "500", "--", "-age:90d", "limit:300")

	got, err := gerrit.RecentAccounts(t.Context(), fake, 90, 800)
	if err != nil {
		t.Fatalf("RecentAccounts() error = %v", err)
	}
	want := []gerrit.Account{
		{Name: "Alice Example", Username: "alice"},
		{Name: "Bob Example", Username: "bob"},
		{Name: "Carol Example", Email: "carol@example.com", Username: "carol"},
		{Email: "ci@example.com"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("RecentAccounts() = %+v, want %+v", got, want)
	}
}

func TestRecentAccountsErrors(t *testing.T) {
	args := []string{"query", "--format=JSON", "--all-reviewers", "--start", "0", "--", "-age:30d", "limit:10"}
	for name, fake := range map[string]*gerrittest.Fake{
		"transport": gerrittest.New().Fail(errors.New("down"), args...),
		"bad reply": gerrittest.New().Reply("oops\n", args...),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := gerrit.RecentAccounts(t.Context(), fake, 30, 10); err == nil {
				t.Fatal("RecentAccounts() error = nil")
			}
		})
	}
}
