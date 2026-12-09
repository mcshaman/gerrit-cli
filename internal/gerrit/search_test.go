package gerrit_test

import (
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gerrit"
)

func TestSearchOperators(t *testing.T) {
	tests := []struct {
		terms                  []string
		project, status, limit bool
	}{
		{[]string{"is:wip", "owner:self"}, false, false, false},
		{[]string{"Project:demo"}, true, false, false},
		{[]string{"(owner:alice OR -project:demo)"}, true, false, false},
		{[]string{"message:project"}, false, false, false},
		{[]string{"status:merged"}, false, true, false},
		{[]string{"-is:Merged"}, false, true, false},
		{[]string{"(is:wip OR is:closed)"}, false, true, false},
		{[]string{"limit:5"}, false, false, true},
	}
	for _, tt := range tests {
		if got := gerrit.UsesOperator(tt.terms, "project"); got != tt.project {
			t.Errorf("UsesOperator(%q, project) = %v", tt.terms, got)
		}
		if got := gerrit.SetsStatus(tt.terms); got != tt.status {
			t.Errorf("SetsStatus(%q) = %v", tt.terms, got)
		}
		if got := gerrit.SetsLimit(tt.terms); got != tt.limit {
			t.Errorf("SetsLimit(%q) = %v", tt.terms, got)
		}
	}
}
