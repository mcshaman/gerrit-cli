package cli

import (
	"context"
	"slices"
	"strings"

	"github.com/mcshaman/gerrit-cli/internal/completion"

	"github.com/spf13/cobra"
)

// operatorArgs is the annotation that marks a command whose arguments are Gerrit search
// operators. Negated ones, such as -is:wip, would otherwise be taken for flags.
const operatorArgs = "operator-args"

// negated marks an argument that is a negated search operator, so flag parsing leaves it
// alone; restoreOperators takes the mark off again.
const negated = "\x00"

// Run runs root with args, as Execute does: negated search operators in the arguments of a
// command that takes them are kept from being read as flags first.
func Run(ctx context.Context, root *cobra.Command, args []string) error {
	root.SetArgs(markNegatedOperators(root, args))
	return root.ExecuteContext(ctx)
}

// markNegatedOperators marks the negated search operators among args, when args run (or
// complete) a command that takes operators. Arguments after "--" are left as they are.
func markNegatedOperators(root *cobra.Command, args []string) []string {
	cmdArgs := args
	if len(args) > 0 && args[0] == cobra.ShellCompRequestCmd {
		cmdArgs = args[1:]
	}
	cmd, _, err := root.Find(cmdArgs)
	if err != nil || cmd.Annotations[operatorArgs] == "" {
		return args
	}
	out := slices.Clone(args)
	for i, a := range out {
		if a == "--" {
			break
		}
		if isNegatedOperator(a) {
			out[i] = negated + a
		}
	}
	return out
}

// isNegatedOperator reports whether a is a negated search operator, such as -is:wip or
// -(is:wip OR is:private), rather than a flag.
func isNegatedOperator(a string) bool {
	rest, ok := strings.CutPrefix(a, "-")
	if !ok || rest == "" || rest[0] == '-' {
		return false
	}
	if rest[0] == '(' {
		return true
	}
	name, _, ok := strings.Cut(rest, ":")
	if !ok {
		return false
	}
	_, known := completion.LookupOperator(name)
	return known || strings.EqualFold(name, "limit")
}

// restoreOperators takes the marks markNegatedOperators added off args.
func restoreOperators(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = strings.TrimPrefix(a, negated)
	}
	return out
}

// completeOperators completes Gerrit search operators: their names, then their values.
func (st *state) completeOperators(
	cmd *cobra.Command,
	args []string,
	toComplete string,
) ([]cobra.Completion, cobra.ShellCompDirective) {
	word := strings.TrimPrefix(toComplete, negated)
	rest := strings.TrimLeft(word, "-(")
	lead := word[:len(word)-len(rest)]
	name, value, hasValue := strings.Cut(rest, ":")
	if !hasValue {
		return withPrefix(lead, completion.OperatorMatches(name)),
			cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
	}
	op, ok := completion.LookupOperator(name)
	if !ok {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	head := lead + name + ":"
	if op.Values != nil {
		return withPrefix(head, completion.Matches(op.Values, value)), cobra.ShellCompDirectiveNoFileComp
	}
	if op.Kind == "" {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	projectOf := func(cmd *cobra.Command) string {
		if p := projectOperator(restoreOperators(args)); p != "" {
			return p
		}
		return st.projectFlagOrRepo(cmd)
	}
	items, ok := st.completionItems(cmd, op.Kind, projectOf)
	if !ok {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	if op.Kind == completion.Projects {
		values, folders := completion.PathMatches(items, value)
		if folders {
			return withPrefix(head, values), cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
		}
		return withPrefix(head, values), cobra.ShellCompDirectiveNoFileComp
	}
	return withPrefix(head, completion.Matches(items, value)), cobra.ShellCompDirectiveNoFileComp
}

// projectOperator is the value of the last project: operator in args, or "".
func projectOperator(args []string) string {
	project := ""
	for _, a := range args {
		if name, value, ok := strings.Cut(a, ":"); ok && strings.EqualFold(name, "project") {
			project = value
		}
	}
	return project
}

func withPrefix(prefix string, values []string) []cobra.Completion {
	out := make([]cobra.Completion, len(values))
	for i, v := range values {
		out[i] = prefix + v
	}
	return out
}
