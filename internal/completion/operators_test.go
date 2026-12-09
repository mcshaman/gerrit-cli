package completion_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/completion"
)

func TestOperators(t *testing.T) {
	names := make([]string, len(completion.Operators))
	for i, o := range completion.Operators {
		names[i] = o.Name
		if !strings.HasPrefix(o.Example, o.Name+":") {
			t.Errorf("%s: example %q doesn't use it", o.Name, o.Example)
		}
		if o.Values != nil && o.Kind != "" {
			t.Errorf("%s: has both fixed values and a kind", o.Name)
		}
	}
	if !slices.IsSorted(names) {
		t.Errorf("operators aren't in alphabetical order: %q", names)
	}
	if op, ok := completion.LookupOperator("OWNER"); !ok || op.Name != "owner" {
		t.Errorf("LookupOperator(OWNER) = %v, %v", op, ok)
	}
	if _, ok := completion.LookupOperator("limit"); ok {
		t.Error("limit: is offered, but --limit sets it")
	}
}
