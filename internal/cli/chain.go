package cli

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/mcshaman/gerrit-cli/internal/completion"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/output"

	"github.com/spf13/cobra"
)

// Exit codes of gerrit change chain.
const (
	exitOutdated    = 1
	exitChainFailed = 2
)

func newChangeChainCmd(st *state) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "chain [<number|Change-Id>]",
		Short: "Show the stack of changes a change belongs to, and which need a rebase",
		Long: "Shows the relation chain a change belongs to, newest first, as the web UI does:\n" +
			"the open changes built on it, and the ones it is built on down to the branch.\n" +
			"A change built on a patch set its parent has since replaced (\"Not current\" in\n" +
			"the web UI), or on an abandoned change, is marked as needing a rebase, and the\n" +
			"rebases that bring the chain up to date are listed in order.\n\n" +
			"Without a change, it uses the one HEAD belongs to (the Change-Id in its commit\n" +
			"message).\n\n" +
			"Exit status: 0 when the chain is up to date, 1 when a change needs a rebase,\n" +
			"2 when the chain couldn't be read.",
		Example: "  gerrit change chain\n" +
			"  gerrit change chain 12345\n" +
			"  gerrit change chain 12345 --json",
		Args:              withExitCode(exitChainFailed, cobra.MaximumNArgs(1)),
		ValidArgsFunction: st.completeFirstArg(completion.Changes),
		RunE: func(cmd *cobra.Command, args []string) error {
			outdated, err := st.showChain(cmd, args, asJSON)
			switch {
			case err != nil:
				return &exitError{code: exitChainFailed, err: err}
			case outdated:
				return &exitError{code: exitOutdated}
			}
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return &exitError{code: exitChainFailed, err: err}
	})
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}

// chainJSON is gerrit change chain --json.
type chainJSON struct {
	Change int         `json:"change"`
	Chain  []chainLink `json:"chain"`
	Rebase []int       `json:"rebase"`
}

type chainLink struct {
	Number    int    `json:"number"`
	PatchSet  int    `json:"patchSet"`
	Status    string `json:"status"`
	Subject   string `json:"subject"`
	DependsOn int    `json:"dependsOn,omitempty"`
	Outdated  bool   `json:"outdated"`
	Reason    string `json:"reason,omitempty"`
}

// showChain prints the chain and reports whether a change in it needs a rebase.
func (st *state) showChain(cmd *cobra.Command, args []string, asJSON bool) (bool, error) {
	c, err := st.client()
	if err != nil {
		return false, err
	}
	ch, _, err := st.changeFromArgs(cmd, c, args, gerrit.GetChangeWithDependencies)
	if err != nil {
		return false, err
	}
	chain, err := gerrit.RelationChain(cmd.Context(), c, ch)
	if err != nil {
		return false, err
	}
	outdated := slices.ContainsFunc(chain.Links, func(l gerrit.Link) bool { return l.Outdated != "" })
	out := cmd.OutOrStdout()
	if asJSON {
		report := chainJSON{Change: ch.Number, Rebase: chain.Rebase}
		if report.Rebase == nil {
			report.Rebase = []int{}
		}
		for _, l := range chain.Links {
			link := chainLink{
				Number:   l.Change.Number,
				PatchSet: patchSetNumber(l.Change),
				Status:   changeStatus(l.Change),
				Subject:  l.Change.Subject,
				Outdated: l.Outdated != "",
				Reason:   l.Outdated,
			}
			if len(l.Change.DependsOn) > 0 {
				link.DependsOn = l.Change.DependsOn[0].Number
			}
			report.Chain = append(report.Chain, link)
		}
		return outdated, output.JSON(out, report)
	}

	if len(chain.Links) == 1 {
		_, err := fmt.Fprintf(out, "Change %d isn't in a relation chain: nothing is built on it, "+
			"and it's built on its branch.\n", ch.Number)
		return false, err
	}
	rows := make([][]string, len(chain.Links))
	for i, l := range chain.Links {
		marker := ""
		if l.Change.Number == ch.Number {
			marker = "→"
		}
		note := ""
		if l.Outdated != "" {
			note = "needs a rebase: " + l.Outdated
		}
		rows[i] = []string{
			marker, strconv.Itoa(l.Change.Number), strconv.Itoa(patchSetNumber(l.Change)),
			changeStatus(l.Change), l.Change.Subject, note,
		}
	}
	if err := output.Table(out, []string{"", "CHANGE", "PS", "STATUS", "SUBJECT", "NOTE"}, rows); err != nil {
		return outdated, err
	}
	var b strings.Builder
	if len(chain.Rebase) > 0 {
		fmt.Fprintf(&b, "\nTo bring the chain up to date, rebase %s, in this order:\n",
			plural(len(chain.Rebase), "change"))
		for _, n := range chain.Rebase {
			fmt.Fprintf(&b, "  gerrit change rebase %d\n", n)
		}
	}
	for _, l := range chain.Links {
		if l.ParentAbandoned {
			b.WriteString("\n" + abandonedParentSteps(l.Change.Number, l.Parent.Number))
		}
	}
	fmt.Fprint(cmd.ErrOrStderr(), b.String())
	return outdated, nil
}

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

func patchSetNumber(ch gerrit.Change) int {
	if ch.CurrentPatchSet == nil {
		return 0
	}
	return ch.CurrentPatchSet.Number
}

// abandonedParentSteps says how to move a change off an abandoned parent, which Gerrit
// won't rebase it from.
func abandonedParentSteps(change, parent int) string {
	return fmt.Sprintf("Change %d is built on change %d, which is abandoned, so Gerrit won't rebase it.\n"+
		"Restore change %d (gerrit change restore %d), or move change %d onto its branch locally:\n"+
		"  gerrit checkout %d\n"+
		"  git rebase --onto @{upstream} HEAD~1      # drops the abandoned change's commit\n"+
		"  gerrit push\n", change, parent, parent, parent, change, change)
}
