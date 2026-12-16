package cli

import (
	"context"
	"fmt"
	"io"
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
			"It follows the web UI's change page: the subject, then the change's details, with\n" +
			"the owner's and each reviewer's Code-Review vote next to their name, positive in\n" +
			"green and negative in red; every vote on the current patch set by label; then the\n" +
			"commit message, files and latest comments. `gerrit change chain` shows the\n" +
			"changes it depends on and those that depend on it.\n\n" +
			"With an HTTP access token (see `gerrit --help`), it reads Gerrit's\n" +
			"REST API too and shows, in place of the votes, the web UI's Submit Requirements (a\n" +
			"green tick or grey cross each, with the votes on the labels it uses) and Trigger\n" +
			"Votes (labels no requirement uses, which start automation such as builds). If\n" +
			"the token is set but the REST API can't be reached with it, it stops with the error.\n\n" +
			"The status is the web UI's: Merged (dark grey) or Abandoned (light grey, struck\n" +
			"through) for a closed change; for an open one Merge Conflict (red) and Work in\n" +
			"Progress (brown), as they apply, or else Active (yellow). Merge Conflict needs the\n" +
			"HTTP access token or a server that computes mergeability for searches\n" +
			"(change.mergeabilityComputationBehavior, off by default); --json then includes\n" +
			"\"mergeable\". `gerrit change conflicts` checks with git instead. Set NO_COLOR to\n" +
			"turn colour off.",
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
			// A token means the user asked for the REST API: if it fails, say only that.
			submit, err := st.submitStatus(cmd.Context(), ch)
			if err != nil {
				return err
			}
			if submit != nil && submit.Mergeable != nil {
				ch.Mergeable = submit.Mergeable
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return output.JSON(out, ch)
			}
			color := st.deps.Color != nil && st.deps.Color(out)
			return writeChange(out, ch, submit, allComments, color, st.deps.Location)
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

// submitStatus reads the change's submit requirements, trigger votes and mergeability from
// the REST API; nil when no HTTP access token is set.
func (st *state) submitStatus(ctx context.Context, ch gerrit.Change) (*gerrit.SubmitStatus, error) {
	rest, err := st.rest(ctx, ch)
	if err != nil || rest == nil {
		return nil, err
	}
	status, err := gerrit.GetSubmitStatus(ctx, rest, ch.Number)
	if err != nil {
		return nil, err
	}
	return &status, nil
}

// codeReview is the label whose vote the web UI shows next to the owner and reviewers.
const codeReview = "Code-Review"

// labelVoteChip is voteChip naming the label too, e.g. "Alice Example [Verified +1]", for
// a line that shows several labels' votes.
func labelVoteChip(v gerrit.Voter, label string, color bool) string {
	c := output.Green
	if v.Value < 0 {
		c = output.Red
	}
	return output.Paint(color, c, fmt.Sprintf("%s [%s %+d]", v.Account.Display(), label, v.Value))
}

// grey is the colour of an unsatisfied submit requirement's cross.
const grey output.Color = "90"

// requirementLine is a submit requirement as the web UI shows it: a green tick when it's
// satisfied, a grey cross when it isn't (red when Gerrit couldn't evaluate it), its name,
// and the votes on the labels it uses.
func requirementLine(r gerrit.Requirement, votes map[string][]gerrit.Voter, color bool) (icon, name, chips string) {
	name = r.Name
	switch r.Status {
	case "SATISFIED":
		icon = output.Paint(color, output.Green, "✓")
	case "OVERRIDDEN", "FORCED":
		icon = output.Paint(color, output.Green, "✓")
		name += " (" + strings.ToLower(r.Status) + ")"
	case "ERROR":
		icon = output.Paint(color, output.Red, "✗")
		name += " (error)"
	default:
		icon = output.Paint(color, grey, "✗")
	}
	var list []string
	for _, l := range r.Labels {
		for _, v := range votes[l] {
			if len(r.Labels) > 1 {
				list = append(list, labelVoteChip(v, l, color))
			} else {
				list = append(list, voteChip(v.Account, v.Value, color))
			}
		}
	}
	return icon, name, strings.Join(list, ", ")
}

// writeSubmitStatus writes the web UI's Submit Requirements and Trigger Votes sections.
func writeSubmitStatus(b *strings.Builder, s *gerrit.SubmitStatus, color bool) {
	if len(s.Requirements) > 0 {
		b.WriteString("\nSubmit Requirements:\n")
		type row struct{ icon, name, chips string }
		rows := make([]row, len(s.Requirements))
		width := 0
		for i, r := range s.Requirements {
			icon, name, chips := requirementLine(r, s.Votes, color)
			rows[i] = row{icon, name, chips}
			width = max(width, len(name)+1)
		}
		for _, r := range rows {
			b.WriteString(strings.TrimRight(fmt.Sprintf("  %s %-*s %s", r.icon, width, r.name+":", r.chips), " ") + "\n")
		}
	}
	if len(s.Triggers) > 0 {
		b.WriteString("\nTrigger Votes:\n")
		width := 0
		for _, l := range s.Triggers {
			width = max(width, len(l)+1)
		}
		for _, l := range s.Triggers {
			chips := make([]string, len(s.Votes[l]))
			for i, v := range s.Votes[l] {
				chips[i] = voteChip(v.Account, v.Value, color)
			}
			b.WriteString(strings.TrimRight(fmt.Sprintf("  %-*s %s", width, l+":", strings.Join(chips, ", ")), " ") + "\n")
		}
	}
}

// voteChip shows an account with its vote, e.g. "Alice Example [+1]", in green when the
// vote is positive and red when it's negative, when color is on. Without a vote it's just
// the name.
func voteChip(a gerrit.Account, vote int, color bool) string {
	if vote == 0 {
		return a.Display()
	}
	c := output.Green
	if vote < 0 {
		c = output.Red
	}
	return output.Paint(color, c, fmt.Sprintf("%s [%+d]", a.Display(), vote))
}

// writeFields writes name and value pairs indented, values lined up, leaving out empty ones.
func writeFields(b *strings.Builder, fields [][2]string) {
	width := 0
	for _, f := range fields {
		if f[1] != "" {
			width = max(width, len(f[0])+1)
		}
	}
	for _, f := range fields {
		if f[1] != "" {
			fmt.Fprintf(b, "  %-*s %s\n", width, f[0]+":", f[1])
		}
	}
}

// writeChange writes a change in the order of the web UI's change page: its details, the
// submit requirements and trigger votes (from submit; without it every vote by label), then
// the commit message, files and comments.
func writeChange(
	w io.Writer, ch gerrit.Change, submit *gerrit.SubmitStatus, allComments, color bool, loc *time.Location,
) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s:\n", ch.Subject)

	ps := ch.CurrentPatchSet
	fields := [][2]string{
		{"Status", statusChips(ch, color)},
		{"Change", strconv.Itoa(ch.Number)},
		{"Change-Id", ch.ID},
		{"URL", ch.URL},
	}
	if ps != nil {
		fields = append(fields,
			[2]string{"Refspec", ps.Ref},
			[2]string{"Patch set", strconv.Itoa(ps.Number)},
			[2]string{"Commit", ps.Revision},
		)
	}
	fields = append(fields, [2]string{"Repo", ch.Project}, [2]string{"Branch", ch.Branch})
	if ps != nil {
		parent := "Parent"
		if len(ps.Parents) > 1 {
			parent = "Parents"
		}
		fields = append(fields, [2]string{parent, strings.Join(ps.Parents, ", ")})
	}
	fields = append(fields,
		[2]string{"Topic", ch.Topic},
		[2]string{"Hashtags", strings.Join(ch.Hashtags, ", ")},
		[2]string{"Created", output.Time(ch.CreatedOn, loc)},
		[2]string{"Updated", output.Time(ch.LastUpdated, loc)},
		[2]string{"Owner", voteChip(ch.Owner, ps.Vote(codeReview, ch.Owner), color)},
	)
	var reviewers []string
	for _, r := range ch.AllReviewers {
		if !r.Same(ch.Owner) {
			reviewers = append(reviewers, voteChip(r, ps.Vote(codeReview, r), color))
		}
	}
	fields = append(fields, [2]string{"Reviewers", strings.Join(reviewers, ", ")})
	writeFields(&b, fields)

	if submit != nil {
		writeSubmitStatus(&b, submit, color)
	} else if ps != nil {
		if labels := ps.Voters(); len(labels) > 0 {
			b.WriteString("\nVotes:\n")
			votes := make([][2]string, len(labels))
			for i, l := range labels {
				chips := make([]string, len(l.Voters))
				for j, v := range l.Voters {
					chips[j] = voteChip(v.Account, v.Value, color)
				}
				votes[i] = [2]string{l.Label, strings.Join(chips, ", ")}
			}
			writeFields(&b, votes)
		}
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
				fmt.Fprintf(&b, "  %s %s (%s)\n", fileTypeLetter(f.Type), f.File, lineCounts(f.Insertions, f.Deletions))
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

// lineCounts shows added and removed lines as "+12 -3". Gerrit's query output gives
// deletions as a negative number.
func lineCounts(insertions, deletions int) string {
	return fmt.Sprintf("+%d -%d", insertions, max(deletions, -deletions))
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
