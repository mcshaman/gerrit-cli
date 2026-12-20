package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mcshaman/gerrit-cli/internal/completion"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/output"

	"github.com/spf13/cobra"
)

func newChangeChainCmd(st *state) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "chain [<number|Change-Id>]",
		Short: "Show the changes a change is built on and the ones built beside and on it",
		Long: "Draws the relation chain a change belongs to as a graph, newest first, down to\n" +
			"its branch: the changes it is built on (marked ○, the change itself ●), and every\n" +
			"open change built on it or on one of the open changes below it, or on an older\n" +
			"patch set of the merged change at the bottom, each branch in a column of its own.\n" +
			"Each change shows its subject, then its number and what the web UI's Relation\n" +
			"chain says about it, in its colours:\n\n" +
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
			"Without a change, it uses the one HEAD belongs to (the Change-Id in its commit\n" +
			"message). With --json, \"rebase\" lists the changes to rebase, in order, to bring\n" +
			"the chain up to date.",
		Example: "  gerrit change chain\n" +
			"  gerrit change chain 12345\n" +
			"  gerrit change chain 12345 --json",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: st.completeFirstArg(completion.Changes),
		RunE: func(cmd *cobra.Command, args []string) error {
			return st.showChain(cmd, args, asJSON)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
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
	Number      int    `json:"number"`
	PatchSet    int    `json:"patchSet"`
	Status      string `json:"status"`
	Subject     string `json:"subject"`
	DependsOn   int    `json:"dependsOn,omitempty"`
	InLine      bool   `json:"inLine"`
	State       string `json:"state"`
	Submittable bool   `json:"submittable"`
	// Mergeable is null for a closed change, or when the server doesn't support is:mergeable.
	Mergeable *bool  `json:"mergeable"`
	Outdated  bool   `json:"outdated"`
	Reason    string `json:"reason,omitempty"`
}

// showChain prints the relation chain of the change args name.
func (st *state) showChain(cmd *cobra.Command, args []string, asJSON bool) error {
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
	out := cmd.OutOrStdout()
	if asJSON {
		report := chainJSON{Change: ch.Number, Branch: chain.Branch, Rebase: chain.Rebase}
		if report.Rebase == nil {
			report.Rebase = []int{}
		}
		for _, l := range chain.Links {
			link := chainLink{
				Number:      l.Change.Number,
				PatchSet:    l.PatchSet,
				Status:      changeStatus(l.Change),
				Subject:     l.Change.Subject,
				InLine:      l.InLine,
				State:       l.State,
				Submittable: l.Change.Submittable,
				Mergeable:   l.Change.Mergeable,
				Outdated:    l.Outdated != "",
				Reason:      l.Outdated,
			}
			if len(l.Change.DependsOn) > 0 {
				link.DependsOn = l.Change.DependsOn[0].Number
			}
			report.Chain = append(report.Chain, link)
		}
		return output.JSON(out, report)
	}

	if len(chain.Links) == 1 {
		_, err := fmt.Fprintf(out, "Change %d isn't in a relation chain: nothing is built on it, "+
			"and it's built on its branch.\n", ch.Number)
		return err
	}
	return output.Graph(out, chainGraph(chain, ch.Number, st.color(out)))
}

// chainGraph is the chain as a graph on its branch, with asked, the change asked for, marked.
func chainGraph(chain gerrit.Chain, asked int, color bool) *output.GraphNode {
	nodes := map[int]*output.GraphNode{}
	for _, l := range chain.Links {
		nodes[l.Change.Number] = chainNode(l, l.Change.Number == asked, color)
	}
	root := &output.GraphNode{Marker: "◆", Lines: []string{chain.Branch}}
	// Links come newest first, so the first change built on a change is the one to keep in
	// its column.
	for _, l := range chain.Links {
		parent := root
		if l.Parent != nil {
			parent = nodes[l.Parent.Number]
		}
		parent.Children = append(parent.Children, nodes[l.Change.Number])
	}
	return root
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

// chainNode is a change in the graph: its subject, then its number and state.
func chainNode(l gerrit.Link, asked, color bool) *output.GraphNode {
	marker, subject := "○", l.Change.Subject
	switch {
	case asked:
		marker, subject = "●", output.Paint(color, bold, subject)
	case l.Change.Status == "ABANDONED":
		subject = output.Paint(color, struckOut, subject)
	}
	if l.Change.Submittable {
		subject += " " + output.Paint(color, output.Green, "✓")
	}
	number := strconv.Itoa(l.Change.Number) + " " + chainTags(l, color)
	return &output.GraphNode{Marker: marker, Lines: []string{subject, number}}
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
