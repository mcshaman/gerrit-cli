package cli

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mcshaman/gerrit-cli/internal/completion"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/interactive"
	"github.com/mcshaman/gerrit-cli/internal/output"

	"github.com/spf13/cobra"
)

func newChangeChainCmd(st *state) *cobra.Command {
	var (
		asJSON bool
		owner  string
	)
	cmd := &cobra.Command{
		Use:   "chain [<number|Change-Id>]",
		Short: "Show the changes a change is built on and the ones built beside and on it",
		Long: "Draws the relation chain a change belongs to as a graph, newest first, down to\n" +
			"its branch: the changes it is built on (marked ○, the change itself ●), and every\n" +
			"open change built on it or on one of the open changes below it, or on an older\n" +
			"patch set of the merged change at the bottom, each branch in a column of its own.\n" +
			"Each change shows its number and subject, then what the web UI's Relation chain\n" +
			"says about it, in its colours, and its owner, then its topic, if it has one, and\n" +
			"when it was created and last updated, which includes comments and votes:\n\n" +
			"  Not current         the chain is built on a patch set the change has replaced\n" +
			"                      (also \"Merged, not current\" and \"Abandoned, not current\")\n" +
			"  Indirect relation   built on a patch set the chain isn't made of, such as an\n" +
			"                      older one of the change below it\n" +
			"  Merge Conflict      it can't be merged into its branch until it's rebased; shown\n" +
			"                      before the state, and in place of Active\n" +
			"  Merged, Abandoned, WIP, Submittable (also marked ✓) or Active\n\n" +
			"Merge Conflict needs the server to support the is:mergeable search, or an HTTP\n" +
			"access token (see `gerrit --help`): with one, it asks Gerrit's REST API about\n" +
			"each open change in the chain. If the token is set but the REST API can't be\n" +
			"reached with it, it stops with the error.\n\n" +
			"On a terminal it opens an interactive view with the cursor on the change: up and\n" +
			"down move between the changes, Enter checks out the latest patch set of the one\n" +
			"the cursor is on, as `gerrit change checkout` does, and q quits.\n\n" +
			"--owner leaves out the side branches with none of the account's changes, and\n" +
			"greys out the others' changes in the line, which stays whole down to the branch.\n\n" +
			"Without a change, it uses the one HEAD belongs to (the Change-Id in its commit\n" +
			"message). With --json, \"rebase\" lists the changes to rebase, in order, to bring\n" +
			"the chain up to date.",
		Example: "  gerrit change chain\n" +
			"  gerrit change chain 12345\n" +
			"  gerrit change chain 12345 --owner self\n" +
			"  gerrit change chain 12345 --no-interactive\n" +
			"  gerrit change chain 12345 --json",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: st.completeFirstArg(completion.Changes),
		RunE: func(cmd *cobra.Command, args []string) error {
			return st.showChain(cmd, args, owner, asJSON)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	cmd.Flags().StringVarP(&owner, "owner", "o", "",
		`only side branches with changes owned by this account ("self" for you)`)
	_ = cmd.RegisterFlagCompletionFunc("owner", st.complete(completion.Accounts, nil))
	return cmd
}

// chainJSON is gerrit change chain --json.
type chainJSON struct {
	Change int         `json:"change"`
	Branch string      `json:"branch"`
	Chain  []chainLink `json:"chain"`
	Rebase []int       `json:"rebase"`
}

type chainLink struct {
	Number   int            `json:"number"`
	PatchSet int            `json:"patchSet"`
	Status   string         `json:"status"`
	Subject  string         `json:"subject"`
	Topic    string         `json:"topic,omitempty"`
	Owner    gerrit.Account `json:"owner"`
	// OwnedByOwner says whether --owner's account owns the change; left out without it.
	OwnedByOwner *bool  `json:"ownedByOwner,omitempty"`
	DependsOn    int    `json:"dependsOn,omitempty"`
	InLine       bool   `json:"inLine"`
	State        string `json:"state"`
	Submittable  bool   `json:"submittable"`
	// Mergeable is null for a closed change, or when the server doesn't support is:mergeable.
	Mergeable *bool  `json:"mergeable"`
	Outdated  bool   `json:"outdated"`
	Reason    string `json:"reason,omitempty"`
	// CreatedOn and LastUpdated are Unix timestamps, in seconds.
	CreatedOn   int64 `json:"createdOn"`
	LastUpdated int64 `json:"lastUpdated"`
}

// showChain prints the relation chain of the change args name; with owner, only the side
// branches with changes that account owns.
func (st *state) showChain(cmd *cobra.Command, args []string, owner string, asJSON bool) error {
	c, err := st.client()
	if err != nil {
		return err
	}
	ch, _, err := st.changeFromArgs(cmd, c, args, gerrit.GetChangeWithDependencies)
	if err != nil {
		return err
	}
	rest, err := st.rest(cmd.Context(), ch)
	if err != nil {
		return err
	}
	chain, err := gerrit.RelationChain(cmd.Context(), c, rest, ch)
	if err != nil {
		return err
	}
	alone := len(chain.Links) == 1
	var owned map[int]bool
	if owner != "" {
		numbers := make([]int, len(chain.Links))
		for i, l := range chain.Links {
			numbers[i] = l.Change.Number
		}
		if owned, err = gerrit.OwnedBy(cmd.Context(), c, owner, numbers); err != nil {
			return err
		}
		chain = chain.Only(func(l gerrit.Link) bool { return owned[l.Change.Number] })
	}
	out := cmd.OutOrStdout()
	if asJSON {
		return output.JSON(out, chainReport(ch.Number, chain, owned))
	}
	if alone {
		_, err := fmt.Fprintf(out, "Change %d isn't in a relation chain: nothing is built on it, "+
			"and it's built on its branch.\n", ch.Number)
		return err
	}
	root, nodes := chainGraph(chain, ch.Number, owned, st.color(out), st.deps.Location)
	if st.view != nil {
		st.pickChange(cmd, c, output.GraphLines(root), nodes, ch.Number)
	}
	return output.Graph(out, root)
}

// pickChange lets the user pick a change of the chain drawn as lines in the interactive view,
// starting on asked, to check out its latest patch set. nodes are the changes' nodes, by
// number.
func (st *state) pickChange(
	cmd *cobra.Command,
	c gerrit.Client,
	lines []output.GraphLine,
	nodes map[int]*output.GraphNode,
	asked int,
) {
	numberOf := map[*output.GraphNode]int{}
	for number, node := range nodes {
		numberOf[node] = number
	}
	var numbers []int
	for i, l := range lines {
		number, ok := numberOf[l.Node]
		if !ok {
			continue
		}
		if number == asked {
			st.view.selected = len(numbers)
		}
		numbers = append(numbers, number)
		st.view.items = append(st.view.items, interactive.Item{Line: i, Lines: len(l.Node.Lines), Column: l.Column})
	}
	st.view.action = "check out"
	st.view.pick = func(item int) error {
		ch, err := gerrit.ResolveChangeWithPatchSets(cmd.Context(), c, strconv.Itoa(numbers[item]))
		if err != nil {
			return err
		}
		return st.checkout(cmd, ch, checkoutOptions{remote: defaultRemote})
	}
}

// chainReport is the chain for --json; owned, when not nil, says which changes --owner's
// account owns.
func chainReport(asked int, chain gerrit.Chain, owned map[int]bool) chainJSON {
	report := chainJSON{Change: asked, Branch: chain.Branch, Rebase: chain.Rebase}
	if report.Rebase == nil {
		report.Rebase = []int{}
	}
	for _, l := range chain.Links {
		link := chainLink{
			Number:      l.Change.Number,
			PatchSet:    l.PatchSet,
			Status:      changeStatus(l.Change),
			Subject:     l.Change.Subject,
			Topic:       l.Change.Topic,
			Owner:       l.Change.Owner,
			InLine:      l.InLine,
			State:       l.State,
			Submittable: l.Change.Submittable,
			Mergeable:   l.Change.Mergeable,
			Outdated:    l.Outdated != "",
			Reason:      l.Outdated,
			CreatedOn:   l.Change.CreatedOn,
			LastUpdated: l.Change.LastUpdated,
		}
		if owned != nil {
			link.OwnedByOwner = new(owned[l.Change.Number])
		}
		if len(l.Change.DependsOn) > 0 {
			link.DependsOn = l.Change.DependsOn[0].Number
		}
		report.Chain = append(report.Chain, link)
	}
	return report
}

// chainGraph is the chain as a graph on its branch, with asked, the change asked for, marked,
// and, when owned isn't nil, the changes not in it greyed out. nodes are the changes' nodes,
// by number. Dates are in loc.
func chainGraph(
	chain gerrit.Chain,
	asked int,
	owned map[int]bool,
	color bool,
	loc *time.Location,
) (root *output.GraphNode, nodes map[int]*output.GraphNode) {
	nodes = map[int]*output.GraphNode{}
	for _, l := range chain.Links {
		n := l.Change.Number
		nodes[n] = chainNode(l, n == asked, owned != nil && !owned[n], color, loc)
	}
	root = &output.GraphNode{Marker: "◆", Lines: []string{chain.Branch}}
	// Links come newest first, so the first change built on a change is the one to keep in
	// its column.
	for _, l := range chain.Links {
		parent := root
		if l.Parent != nil {
			parent = nodes[l.Parent.Number]
		}
		parent.Children = append(parent.Children, nodes[l.Change.Number])
	}
	return root, nodes
}

// chainStateColors are the colours of the chain's states, as ANSI text and background
// colours: change view's for the statuses it has, and the web UI's Relation chain colours
// for the rest.
var chainStateColors = map[string]output.Color{
	gerrit.StateMerged:              statusColors["Merged"],
	gerrit.StateAbandoned:           statusColors["Abandoned"],
	gerrit.StateWIP:                 statusColors["Work in Progress"],
	gerrit.StateActive:              statusColors["Active"],
	gerrit.StateNotCurrent:          notCurrentColor,
	gerrit.StateMergedNotCurrent:    notCurrentColor,
	gerrit.StateAbandonedNotCurrent: notCurrentColor,
	gerrit.StateIndirect:            "30;102", // black on bright green
	gerrit.StateSubmittable:         "97;42",  // white on green
	mergeConflict:                   statusColors[mergeConflict],
}

const mergeConflict = "Merge Conflict"

const notCurrentColor output.Color = "97;48;5;166" // white on orange

// chainNode is a change in the graph: its number and subject, then its state and owner, then
// its topic and its dates in loc. A greyed-out change has its subject in grey.
func chainNode(l gerrit.Link, asked, greyed, color bool, loc *time.Location) *output.GraphNode {
	marker, style := "○", output.Color("")
	switch {
	case l.Change.Status == "ABANDONED":
		style = struckOut
	case greyed:
		style = grey
	}
	if asked {
		marker = "●"
		if style == "" {
			style = bold
		} else {
			style = bold + ";" + style
		}
	}
	subject := l.Change.Subject
	if style != "" {
		subject = output.Paint(color, style, subject)
	}
	if l.Change.Submittable {
		subject += " " + output.Paint(color, output.Green, "✓")
	}
	details := chainTags(l, color)
	if name := l.Change.Owner.Display(); name != "" {
		details += " " + output.Paint(color, grey, name)
	}
	title := strconv.Itoa(l.Change.Number) + "  " + subject
	lines := []string{title, details}
	if about := chainTopicAndDates(l.Change, loc); about != "" {
		lines = append(lines, output.Paint(color, grey, about))
	}
	return &output.GraphNode{Marker: marker, Lines: lines}
}

// chainTopicAndDates is ch's topic and when it was created and last updated, leaving out what
// Gerrit didn't give.
func chainTopicAndDates(ch gerrit.Change, loc *time.Location) string {
	var parts []string
	if ch.Topic != "" {
		parts = append(parts, "Topic: "+ch.Topic)
	}
	if created := output.Time(ch.CreatedOn, loc); created != "" {
		parts = append(parts, "Created: "+created)
	}
	if updated := output.Time(ch.LastUpdated, loc); updated != "" {
		parts = append(parts, "Updated: "+updated)
	}
	return strings.Join(parts, " · ")
}

// chainTags are the change's state and, when it conflicts with its branch, Merge Conflict
// in place of Active: coloured chips, or in brackets without colour.
func chainTags(l gerrit.Link, color bool) string {
	var tags []string
	if l.Change.Mergeable != nil && !*l.Change.Mergeable {
		tags = append(tags, mergeConflict)
	}
	if l.State != gerrit.StateActive || len(tags) == 0 {
		tags = append(tags, l.State)
	}
	if !color {
		return "(" + strings.Join(tags, ", ") + ")"
	}
	for i, t := range tags {
		tags[i] = output.Paint(true, chainStateColors[t], " "+t+" ")
	}
	return strings.Join(tags, " ")
}

// Text styles for the graph.
const (
	bold      output.Color = "1"
	struckOut output.Color = "9;90"
)

// changeStatus is how the chain shows a change's status: open, wip, merged or abandoned.
func changeStatus(ch gerrit.Change) string {
	switch {
	case ch.Open && ch.WIP:
		return "wip"
	case ch.Open:
		return "open"
	default:
		return strings.ToLower(ch.Status)
	}
}
