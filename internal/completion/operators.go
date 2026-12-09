package completion

import (
	"slices"
	"strings"
)

// Operator is a Gerrit change search operator, such as "owner" in owner:alice.
type Operator struct {
	Name string
	// Example is a whole term using it, shown beside the name; the integration tests check
	// that Gerrit accepts it.
	Example string
	// Values are the fixed values it takes, if it has a fixed set.
	Values []Item
	// Kind is the kind of value it takes from the completion cache, if any.
	Kind Kind
}

// Operators are the change search operators completion offers, from Gerrit's "Searching
// Changes" documentation. limit: is left out: --limit sets it.
var Operators = []Operator{
	{Name: "added", Example: "added:>100"},
	{Name: "after", Example: "after:2024-01-31"},
	{Name: "age", Example: "age:2d"},
	{Name: "attention", Example: "attention:self", Kind: Accounts},
	{Name: "author", Example: "author:alice", Kind: Accounts},
	{Name: "before", Example: "before:2024-01-31"},
	{Name: "branch", Example: "branch:main", Kind: Branches},
	{Name: "bug", Example: "bug:1234"},
	{Name: "cc", Example: "cc:self", Kind: Accounts},
	{Name: "change", Example: "change:12345", Kind: Changes},
	{Name: "cherrypickof", Example: "cherrypickof:12345", Kind: Changes},
	{Name: "comment", Example: "comment:nit"},
	{Name: "commentby", Example: "commentby:self", Kind: Accounts},
	{Name: "commit", Example: "commit:4a6445e"},
	{Name: "committer", Example: "committer:alice", Kind: Accounts},
	{Name: "conflicts", Example: "conflicts:12345", Kind: Changes},
	{Name: "deleted", Example: "deleted:>100"},
	{Name: "delta", Example: "delta:<10"},
	{Name: "directory", Example: "directory:src"},
	{Name: "extension", Example: "extension:go"},
	{Name: "file", Example: "file:README.md"},
	{Name: "footer", Example: "footer:Bug=1234"},
	{Name: "from", Example: "from:self", Kind: Accounts},
	{Name: "has", Example: "has:unresolved", Values: []Item{
		{Value: "attention", Description: "someone's attention is needed"},
		{Value: "draft", Description: "you have draft comments"},
		{Value: "edit", Description: "you have a change edit"},
		{Value: "star", Description: "you starred it"},
		{Value: "unresolved", Description: "it has unresolved comments"},
	}},
	{Name: "hashtag", Example: "hashtag:ux"},
	{Name: "inhashtag", Example: "inhashtag:ux"},
	{Name: "intopic", Example: "intopic:login"},
	{Name: "is", Example: "is:wip", Values: []Item{
		{Value: "abandoned"},
		{Value: "attention", Description: "it needs your attention"},
		{Value: "cc", Description: "you're CC'd"},
		{Value: "cherrypick"},
		{Value: "closed", Description: "merged or abandoned"},
		{Value: "merge", Description: "it's a merge commit"},
		{Value: "merged"},
		{Value: "open"},
		{Value: "owner", Description: "you own it"},
		{Value: "private"},
		{Value: "pure-revert"},
		{Value: "reviewed", Description: "someone has commented or voted on the latest patch set"},
		{Value: "reviewer", Description: "you're a reviewer"},
		{Value: "starred", Description: "you starred it"},
		{Value: "submittable", Description: "it can be submitted"},
		{Value: "uploader", Description: "you uploaded the latest patch set"},
		{Value: "watched", Description: "it's in a project you watch"},
		{Value: "wip", Description: "work in progress"},
	}},
	{Name: "label", Example: "label:Code-Review=+2"},
	{Name: "mergedafter", Example: "mergedafter:2024-01-31"},
	{Name: "mergedbefore", Example: "mergedbefore:2024-01-31"},
	{Name: "message", Example: "message:fix"},
	{Name: "onlyextensions", Example: "onlyextensions:go,md"},
	{Name: "owner", Example: "owner:self", Kind: Accounts},
	{Name: "ownerin", Example: "ownerin:Administrators", Kind: Groups},
	{Name: "parentof", Example: "parentof:12345", Kind: Changes},
	{Name: "parentproject", Example: "parentproject:All-Projects", Kind: Projects},
	{Name: "path", Example: "path:README.md"},
	{Name: "project", Example: "project:demo", Kind: Projects},
	{Name: "projects", Example: "projects:tools/", Kind: Projects},
	{Name: "revertof", Example: "revertof:12345", Kind: Changes},
	{Name: "reviewedby", Example: "reviewedby:self", Kind: Accounts},
	{Name: "reviewer", Example: "reviewer:self", Kind: Accounts},
	{Name: "reviewerin", Example: "reviewerin:Administrators", Kind: Groups},
	{Name: "since", Example: "since:2024-01-31"},
	{Name: "size", Example: "size:<10"},
	{Name: "status", Example: "status:merged", Values: []Item{
		{Value: "abandoned"},
		{Value: "closed", Description: "merged or abandoned"},
		{Value: "merged"},
		{Value: "open"},
	}},
	{Name: "submissionid", Example: "submissionid:12345-1700000000000"},
	{Name: "topic", Example: "topic:login"},
	{Name: "tr", Example: "tr:1234"},
	{Name: "until", Example: "until:2024-01-31"},
	{Name: "uploader", Example: "uploader:self", Kind: Accounts},
	{Name: "uploaderin", Example: "uploaderin:Administrators", Kind: Groups},
}

// LookupOperator finds an operator by name, ignoring case as Gerrit does.
func LookupOperator(name string) (Operator, bool) {
	i := slices.IndexFunc(Operators, func(o Operator) bool { return strings.EqualFold(o.Name, name) })
	if i < 0 {
		return Operator{}, false
	}
	return Operators[i], true
}

// OperatorMatches returns the operators whose name starts with prefix, as "name:" with
// the example beside it.
func OperatorMatches(prefix string) []string {
	items := make([]Item, len(Operators))
	for i, o := range Operators {
		items[i] = Item{Value: o.Name + ":", Description: "e.g. " + o.Example}
	}
	return Matches(items, prefix)
}
