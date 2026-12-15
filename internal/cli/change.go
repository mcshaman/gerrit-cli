package cli

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mcshaman/gerrit-cli/internal/completion"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/output"

	"github.com/spf13/cobra"
)

func newChangeCmd(st *state) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "change",
		Short: "Find, inspect and update changes",
		Example: "  gerrit change list --owner self\n" +
			"  gerrit change view 12345\n" +
			"  gerrit change checkout 12345\n" +
			"  gerrit change submit 12345",
	}
	cmd.AddCommand(
		newChangeListCmd(st),
		newChangeViewCmd(st),
		newChangeTopicCmd(st),
		newChangeConflictsCmd(st),
		newChangeRebaseCmd(st),
		newChangeChainCmd(st),
		newCheckoutCmd(st),
		newOpenCmd(st),
		newPushCmd(st),
		newReviewCmd(st),
		newReviewerCmd(st),
	)
	for _, a := range changeActions {
		cmd.AddCommand(newChangeActionCmd(st, a))
	}
	return cmd
}

func newChangeListCmd(st *state) *cobra.Command {
	var (
		f           gerrit.ChangeFilter
		allProjects bool
		allBranches bool
		asJSON      bool
		asTable     bool
	)
	cmd := &cobra.Command{
		Use:     "list [search operators...]",
		Aliases: []string{"ls"},
		Short:   "List changes",
		Long: "Lists changes, newest first. Inside a git repository cloned from the configured\n" +
			"Gerrit server, only changes for that project, and for the branch the current\n" +
			"branch tracks, are listed unless --project, --branch, --all-projects or\n" +
			"--all-branches says otherwise.\n\n" +
			"Any of Gerrit's search operators works as an argument too (see \"Searching\n" +
			"Changes\" in Gerrit's documentation), and Tab completes them and their values.\n" +
			"An operator takes the place of what a flag would have defaulted to:\n" +
			"status: or is:merged instead of open changes, project: or branch: instead of\n" +
			"the current repository's, limit: instead of 25. Negate one with a leading -,\n" +
			"e.g. -is:wip.\n\n" +
			"Each change is shown with its number and subject, then its details: its\n" +
			"status (Merged, Abandoned, WIP, Ready or Not ready), the votes on its current\n" +
			"patch set, positive in green and negative in red, and its project, branch,\n" +
			"topic, owner and when it was last updated. --table shows one change per line\n" +
			"instead; --json is the format for scripts. Set NO_COLOR to turn colour off.",
		Example: "  gerrit change list --owner self\n" +
			"  gerrit change list --reviewer self --all-projects\n" +
			"  gerrit change list --status merged --limit 10\n" +
			"  gerrit change list is:wip label:Verified=-1\n" +
			"  gerrit change list -A owner:alice -is:wip\n" +
			"  gerrit change list project:tools/cli status:merged\n" +
			"  gerrit change list --table",
		ValidArgsFunction: st.completeOperators,
		Annotations:       map[string]string{operatorArgs: "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := st.client()
			if err != nil {
				return err
			}
			f.Extra = restoreOperators(args)
			if !cmd.Flags().Changed("status") && gerrit.SetsStatus(f.Extra) {
				f.Status = "all"
			}
			if !cmd.Flags().Changed("limit") && gerrit.SetsLimit(f.Extra) {
				f.Limit = 0
			}
			if note := st.defaultToRepo(cmd, &f, allProjects, allBranches); note != "" && !asJSON {
				fmt.Fprint(cmd.ErrOrStderr(), note+"\n")
			}
			terms, err := f.Terms()
			if err != nil {
				return err
			}
			changes, err := gerrit.ListChanges(cmd.Context(), c, terms)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return output.JSON(out, changes)
			}
			if len(changes) == 0 {
				fmt.Fprint(cmd.ErrOrStderr(), "No matching changes.\n")
				return nil
			}
			if asTable {
				return changeTable(out, changes, st.deps.Location)
			}
			color := st.deps.Color != nil && st.deps.Color(out)
			return changeRecords(out, changes, st.deps.Location, color)
		},
	}
	fl := cmd.Flags()
	fl.StringVarP(&f.Owner, "owner", "o", "", `only changes owned by this account ("self" for you)`)
	fl.StringVarP(&f.Reviewer, "reviewer", "r", "", `only changes this account reviews ("self" for you)`)
	fl.StringVarP(&f.Project, "project", "p", "", "only changes in this project")
	fl.StringVarP(&f.Branch, "branch", "b", "", "only changes targeting this branch")
	fl.StringVarP(&f.Topic, "topic", "t", "", "only changes with this topic")
	fl.StringVarP(&f.Status, "status", "s", "open", "open, merged, abandoned, closed or all")
	fl.IntVarP(&f.Limit, "limit", "n", 25, "list at most this many changes (0 for the server's limit)")
	fl.BoolVarP(&allProjects, "all-projects", "A", false, "don't limit the list to the current repository's project")
	fl.BoolVar(&allBranches, "all-branches", false, "don't limit the list to the branch the current branch tracks")
	fl.BoolVar(&asJSON, "json", false, "print JSON")
	fl.BoolVar(&asTable, "table", false, "print one change per line, in columns")
	cmd.MarkFlagsMutuallyExclusive("json", "table")
	_ = cmd.RegisterFlagCompletionFunc("owner", st.complete(completion.Accounts, nil))
	_ = cmd.RegisterFlagCompletionFunc("reviewer", st.complete(completion.Accounts, nil))
	_ = cmd.RegisterFlagCompletionFunc("project", st.complete(completion.Projects, nil))
	_ = cmd.RegisterFlagCompletionFunc("branch", st.complete(completion.Branches, st.projectFlagOrRepo))
	_ = cmd.RegisterFlagCompletionFunc("status",
		cobra.FixedCompletions([]string{"open", "merged", "abandoned", "closed", "all"}, cobra.ShellCompDirectiveNoFileComp))
	return cmd
}

// changeTable prints one change per line.
func changeTable(w io.Writer, changes []gerrit.Change, loc *time.Location) error {
	rows := make([][]string, len(changes))
	for i, ch := range changes {
		rows[i] = []string{
			strconv.Itoa(ch.Number), ch.State(), ch.Project, ch.Branch, ch.Owner.Display(),
			output.Time(ch.LastUpdated, loc), ch.Subject,
		}
	}
	return output.Table(w, []string{"NUMBER", "STATUS", "PROJECT", "BRANCH", "OWNER", "UPDATED", "SUBJECT"}, rows)
}

// changeRecords prints each change's number and subject with its details indented below.
func changeRecords(w io.Writer, changes []gerrit.Change, loc *time.Location, color bool) error {
	records := make([]output.Record, len(changes))
	for i, ch := range changes {
		var votes []output.Field
		if ch.CurrentPatchSet != nil {
			votes = voteFields(ch.CurrentPatchSet.Votes(), color)
		}
		records[i] = output.Record{
			Title: fmt.Sprintf("%d  %s", ch.Number, ch.Subject),
			Fields: []output.Field{
				{Name: "status", Value: ch.State()},
				{Name: "votes", Fields: votes},
				{Name: "project", Value: ch.Project},
				{Name: "branch", Value: ch.Branch},
				{Name: "topic", Value: ch.Topic},
				{Name: "owner", Value: ch.Owner.Display()},
				{Name: "updated", Value: output.Time(ch.LastUpdated, loc)},
			},
		}
	}
	return output.Records(w, records)
}

// voteFields lists votes one label per line, as "Code-Review  +2 +1", positive values in
// green and negative ones in red when color is on.
func voteFields(votes []gerrit.Vote, color bool) []output.Field {
	fields := make([]output.Field, len(votes))
	for i, v := range votes {
		values := make([]string, len(v.Values))
		for j, n := range v.Values {
			c := output.Green
			if n < 0 {
				c = output.Red
			}
			values[j] = output.Paint(color, c, fmt.Sprintf("%+d", n))
		}
		fields[i] = output.Field{Name: v.Label, Value: strings.Join(values, " ")}
	}
	return fields
}

// projectOperators are the search operators that choose projects.
var projectOperators = []string{"project", "projects", "parentproject", "repo", "repository"}

// defaultToRepo fills in the filter's project and branch from the current repository where
// the user didn't give them, and returns a note saying so ("" when nothing was filled in).
func (st *state) defaultToRepo(cmd *cobra.Command, f *gerrit.ChangeFilter, allProjects, allBranches bool) string {
	if f.Project != "" || allProjects || gerrit.UsesOperator(f.Extra, projectOperators...) {
		return ""
	}
	allBranches = allBranches || gerrit.UsesOperator(f.Extra, "branch", "destination")
	ctx := cmd.Context()
	if f.Project = st.repoProject(ctx); f.Project == "" {
		return ""
	}
	if f.Branch != "" || allBranches {
		return fmt.Sprintf("Showing changes for project %s (current repo); use --all-projects for every project.", f.Project)
	}
	if f.Branch = st.repoBranch(ctx); f.Branch == "" {
		return fmt.Sprintf("Showing changes for project %s (current repo); use --all-projects for every project.", f.Project)
	}
	return fmt.Sprintf("Showing changes for project %s, branch %s (current repo); "+
		"use --all-branches or --all-projects to see more.", f.Project, f.Branch)
}

func newChangeViewCmd(st *state) *cobra.Command {
	var allComments, asJSON bool
	cmd := &cobra.Command{
		Use:   "view [<number|Change-Id>]",
		Short: "Show a change: status, votes, reviewers, files and comments",
		Long: "Shows a change's status, votes, reviewers, files and comments; without a change,\n" +
			"the one HEAD belongs to (the Change-Id in its commit message).\n\n" +
			"The status is the web UI's: Merged (dark grey) or Abandoned (light grey, struck\n" +
			"through) for a closed change; for an open one Merge Conflict (red) and Work in\n" +
			"Progress (brown), as they apply, or else Active (yellow). Merge Conflict shows only\n" +
			"when the server computes mergeability (change.mergeabilityComputationBehavior,\n" +
			"off by default), and --json then includes \"mergeable\"; `gerrit change conflicts`\n" +
			"checks with git instead. Set NO_COLOR to turn colour off.",
		Example: "  gerrit change view\n" +
			"  gerrit change view 12345\n" +
			"  gerrit change view I8473b95934b5732ac55d26311a706c9c2bde9940 --all-comments\n" +
			"  gerrit change view 12345 --json | jq -r '.currentPatchSet.revision'",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: st.completeFirstArg(completion.Changes),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := st.client()
			if err != nil {
				return err
			}
			ch, _, err := st.changeFromArgs(cmd, c, args, gerrit.GetChange)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return output.JSON(out, ch)
			}
			color := st.deps.Color != nil && st.deps.Color(out)
			return writeChange(out, ch, allComments, color, st.deps.Location)
		},
	}
	cmd.Flags().BoolVar(&allComments, "all-comments", false, "show every comment, not only the latest 5")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}

const latestComments = 5

// statusColors are the colours of the web UI's status chips (gerrit.Change.Statuses), as
// ANSI text and background colours.
var statusColors = map[string]output.Color{
	"Merged":           "97;100",  // white on dark grey
	"Abandoned":        "9;30;47", // struck through, black on light grey
	"Merge Conflict":   "97;41",   // white on red
	"Work in Progress": "97;43",   // white on yellow, which most terminals show as brown
	"Active":           "30;103",  // black on bright yellow
}

// statusChips shows the change's statuses as the web UI's coloured chips when color is on,
// and separated by commas otherwise.
func statusChips(ch gerrit.Change, color bool) string {
	statuses := ch.Statuses()
	if !color {
		return strings.Join(statuses, ", ")
	}
	chips := make([]string, len(statuses))
	for i, s := range statuses {
		chips[i] = output.Paint(true, statusColors[s], " "+s+" ")
	}
	return strings.Join(chips, " ")
}

func writeChange(w io.Writer, ch gerrit.Change, allComments, color bool, loc *time.Location) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%d: %s\n\n", ch.Number, ch.Subject)

	fields := [][]string{
		{"Status:", statusChips(ch, color)},
		{"Project:", ch.Project},
		{"Branch:", ch.Branch},
	}
	if ch.Topic != "" {
		fields = append(fields, []string{"Topic:", ch.Topic})
	}
	if len(ch.Hashtags) > 0 {
		fields = append(fields, []string{"Hashtags:", strings.Join(ch.Hashtags, ", ")})
	}
	fields = append(fields, []string{"Owner:", ch.Owner.Display()})
	if ch.CreatedOn != 0 {
		fields = append(fields, []string{"Created:", output.Time(ch.CreatedOn, loc)})
	}
	if ch.LastUpdated != 0 {
		fields = append(fields, []string{"Updated:", output.Time(ch.LastUpdated, loc)})
	}
	if ps := ch.CurrentPatchSet; ps != nil {
		size := fmt.Sprintf("%d (+%d -%d)", ps.Number, ps.SizeInsertions, ps.SizeDeletions)
		fields = append(fields, []string{"Patch set:", size})
	}
	if labels := labelSummary(ch.CurrentPatchSet); labels != "" {
		fields = append(fields, []string{"Votes:", labels})
	}
	if deps := ch.DependsOn; len(deps) > 0 {
		dep := fmt.Sprintf("%d, patch set %d", deps[0].Number, deps[0].PatchSet())
		if !deps[0].IsCurrentPatchSet {
			dep += " (not current: see gerrit change chain)"
		}
		fields = append(fields, []string{"Depends on:", dep})
	}
	if len(ch.NeededBy) > 0 {
		numbers := make([]string, len(ch.NeededBy))
		for i, d := range ch.NeededBy {
			numbers[i] = strconv.Itoa(d.Number)
		}
		fields = append(fields, []string{"Needed by:", strings.Join(numbers, ", ")})
	}
	if len(ch.AllReviewers) > 0 {
		names := make([]string, len(ch.AllReviewers))
		for i, r := range ch.AllReviewers {
			names[i] = r.Display()
		}
		fields = append(fields, []string{"Reviewers:", strings.Join(names, ", ")})
	}
	fields = append(fields,
		[]string{"Change-Id:", ch.ID},
		[]string{"URL:", ch.URL},
	)
	width := 0
	for _, f := range fields {
		width = max(width, len(f[0]))
	}
	for _, f := range fields {
		fmt.Fprintf(&b, "%-*s %s\n", width, f[0], f[1])
	}

	if msg := strings.TrimSpace(ch.CommitMessage); msg != "" {
		b.WriteString("\nCommit message:\n")
		for line := range strings.SplitSeq(msg, "\n") {
			b.WriteString(strings.TrimRight("    "+line, " ") + "\n")
		}
	}

	if ps := ch.CurrentPatchSet; ps != nil {
		if files := ps.ChangedFiles(); len(files) > 0 {
			fmt.Fprintf(&b, "\nFiles (%d):\n", len(files))
			for _, f := range files {
				fmt.Fprintf(&b, "  %s %s (+%d -%d)\n", fileTypeLetter(f.Type), f.File, f.Insertions, f.Deletions)
			}
		}
	}

	comments := ch.Comments
	if len(comments) > 0 {
		fmt.Fprintf(&b, "\nComments (%d):\n", len(comments))
		if !allComments && len(comments) > latestComments {
			hidden := len(comments) - latestComments
			noun := "comments"
			if hidden == 1 {
				noun = "comment"
			}
			fmt.Fprintf(&b, "  (%d earlier %s hidden; use --all-comments)\n", hidden, noun)
			comments = comments[len(comments)-latestComments:]
		}
		for _, cm := range comments {
			fmt.Fprintf(&b, "  %s  %s\n", output.Time(cm.Timestamp, loc), cm.Reviewer.Display())
			for line := range strings.SplitSeq(strings.TrimSpace(cm.Message), "\n") {
				b.WriteString(strings.TrimRight("    "+line, " ") + "\n")
			}
		}
	}

	_, err := io.WriteString(w, b.String())
	return err
}

// labelSummary lists the non-zero votes on the patch set, e.g.
// "Code-Review +2 (Alice), Verified +1 (CI)".
func labelSummary(ps *gerrit.PatchSet) string {
	if ps == nil {
		return ""
	}
	var votes []string
	for _, a := range ps.Approvals {
		v, err := strconv.Atoi(a.Value)
		if err != nil || v == 0 {
			continue
		}
		value := a.Value
		if v > 0 {
			value = "+" + strconv.Itoa(v)
		}
		votes = append(votes, fmt.Sprintf("%s %s (%s)", a.Type, value, a.By.Display()))
	}
	slices.Sort(votes)
	return strings.Join(votes, ", ")
}

func fileTypeLetter(t string) string {
	switch t {
	case "ADDED":
		return "A"
	case "MODIFIED":
		return "M"
	case "DELETED":
		return "D"
	case "RENAMED":
		return "R"
	case "COPIED":
		return "C"
	case "REWRITE":
		return "W"
	default:
		return "?"
	}
}
