package cli

import (
	"errors"
	"io"
	"strings"

	"github.com/mcshaman/gerrit-cli/internal/interactive"

	"github.com/spf13/cobra"
)

// view is the output of a command on its way to the interactive view, and what the user can
// pick in it.
type view struct {
	text strings.Builder
	out  io.Writer // the terminal the view shows on
	// items, selected and action are the interactive.Page's; pick acts on the item with an
	// index in items, once the view has closed.
	items    []interactive.Item
	selected int
	action   string
	pick     func(item int) error
}

// Write adds to the output.
func (v *view) Write(b []byte) (int, error) { return v.text.Write(b) }

// viewed makes cmd show its output in the interactive view when it runs on a terminal,
// unless its flags or the settings say otherwise, and adds those flags to it.
func (st *state) viewed(cmd *cobra.Command) *cobra.Command {
	var on, off bool
	f := cmd.Flags()
	f.BoolVarP(&on, "interactive", "i", false,
		"open the interactive view on a terminal, whatever the settings say (env GERRIT_INTERACTIVE)")
	f.BoolVarP(&off, "no-interactive", "I", false, "print the output instead of opening the interactive view")
	run := cmd.RunE
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if on && off {
			return errors.New("--interactive and --no-interactive contradict each other: pass one")
		}
		asJSON, _ := cmd.Flags().GetBool("json") // false for a command without --json
		wanted := on || st.interactive && !off
		if !wanted || asJSON || st.deps.Terminal == nil || !st.deps.Terminal(cmd.InOrStdin(), cmd.OutOrStdout()) {
			return run(cmd, args)
		}
		return st.showOutput(cmd, func() error { return run(cmd, args) })
	}
	return cmd
}

// showOutput runs run and shows cmd's output in the interactive view, then acts on what the
// user picked. When run fails, what it had printed is printed instead, so its error isn't
// behind the view; when it prints nothing, no view opens.
func (st *state) showOutput(cmd *cobra.Command, run func() error) error {
	v := &view{out: cmd.OutOrStdout()}
	st.view = v
	cmd.SetOut(v)
	err := run()
	cmd.SetOut(v.out)
	st.view = nil
	if err != nil {
		_, printErr := io.WriteString(v.out, v.text.String())
		return errors.Join(err, printErr)
	}
	if v.text.Len() == 0 {
		return nil
	}
	item, err := st.deps.Show(cmd.Context(), cmd.InOrStdin(), v.out, interactive.Page{
		Text: v.text.String(), Items: v.items, Selected: v.selected, Action: v.action,
	})
	if err != nil || item == interactive.None || v.pick == nil {
		return err
	}
	return v.pick(item)
}

// color reports whether output to w may use colour. Output for the interactive view takes
// colour when the terminal it shows on does.
func (st *state) color(w io.Writer) bool {
	if st.deps.Color == nil {
		return false
	}
	if st.view != nil && w == io.Writer(st.view) {
		w = st.view.out
	}
	return st.deps.Color(w)
}
