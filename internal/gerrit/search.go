package gerrit

import (
	"strings"
	"unicode"
)

// UsesOperator reports whether any of the search terms uses one of the operators, negated or
// not, e.g. UsesOperator([]string{"-is:wip"}, "is") is true. A term may hold several, as in
// "(owner:alice OR owner:bob)". Names are compared ignoring case, as Gerrit does.
func UsesOperator(terms []string, names ...string) bool {
	return termValue(terms, names, func(string) bool { return true })
}

// SetsStatus reports whether the terms choose a status themselves: status:, or an is: value
// that means one (is:open, is:merged…).
func SetsStatus(terms []string) bool {
	if UsesOperator(terms, "status") {
		return true
	}
	return termValue(terms, []string{"is"}, func(v string) bool {
		switch strings.ToLower(v) {
		case "open", "new", "pending", "closed", "merged", "abandoned":
			return true
		}
		return false
	})
}

// SetsLimit reports whether the terms include limit:.
func SetsLimit(terms []string) bool {
	return UsesOperator(terms, "limit")
}

// termValue reports whether any term uses one of the operators with a value match accepts.
func termValue(terms, names []string, match func(value string) bool) bool {
	for _, term := range terms {
		words := strings.FieldsFunc(term, func(r rune) bool {
			return unicode.IsSpace(r) || r == '(' || r == ')'
		})
		for _, w := range words {
			name, value, ok := strings.Cut(strings.TrimLeft(w, "-"), ":")
			if !ok {
				continue
			}
			for _, n := range names {
				if strings.EqualFold(name, n) && match(strings.Trim(value, `"{}`)) {
					return true
				}
			}
		}
	}
	return false
}
