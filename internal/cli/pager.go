package cli

import (
	"errors"
	"io"

	"github.com/mcshaman/gerrit-cli/internal/pager"

	"github.com/spf13/cobra"
)

// pagedByDefault marks a command whose output goes through the pager unless --no-pager says
// otherwise; any other command's does only with --pager.
const pagedByDefault = "paged"

// paged makes cmd page its output by default.
func paged(cmd *cobra.Command) *cobra.Command {
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}
	cmd.Annotations[pagedByDefault] = "true"
	return cmd
}

// pageOutput runs every command in the tree under root with its output through the pager,
// when it should be paged.
func (st *state) pageOutput(root *cobra.Command) {
	if run := root.RunE; run != nil {
		root.RunE = func(cmd *cobra.Command, args []string) error {
			return st.withPager(cmd, func() error { return run(cmd, args) })
		}
	}
	for _, sub := range root.Commands() {
		st.pageOutput(sub)
	}
}

// withPager runs run, with cmd's output through the pager when it should be paged, and waits
// for the user to quit the pager before returning. The pager starts at the first output, so
// a command that fails before printing anything shows its error without a pager in the way.
func (st *state) withPager(cmd *cobra.Command, run func() error) error {
	if st.usePager && st.noPager {
		return errors.New("--pager and --no-pager contradict each other: pass one")
	}
	out := cmd.OutOrStdout()
	if !st.wantPager(cmd, out) {
		return run()
	}
	p := &lazyPager{start: func() (io.WriteCloser, error) {
		return st.deps.StartPager(st.pager, out, cmd.ErrOrStderr())
	}}
	st.paged, st.pagedOut = p, out
	cmd.SetOut(p)
	runErr := run()
	closeErr := p.Close()
	cmd.SetOut(out)
	st.paged, st.pagedOut = nil, nil
	if p.err != nil {
		// The command's output went nowhere; whatever it made of that is beside the point.
		return p.err
	}
	return errors.Join(runErr, closeErr)
}

// lazyPager is a pager that start runs at the first write.
type lazyPager struct {
	start func() (io.WriteCloser, error)
	pager io.WriteCloser
	err   error // why the pager didn't start
}

func (l *lazyPager) Write(b []byte) (int, error) {
	if l.pager == nil && l.err == nil {
		l.pager, l.err = l.start()
	}
	if l.err != nil {
		return 0, l.err
	}
	return l.pager.Write(b)
}

// Close waits for the user to quit the pager, if it started.
func (l *lazyPager) Close() error {
	if l.pager == nil {
		return nil
	}
	return l.pager.Close()
}

// wantPager reports whether cmd's output to out should be paged: when the command or
// --pager asks for it, a pager is set and out is a terminal, as with git.
func (st *state) wantPager(cmd *cobra.Command, out io.Writer) bool {
	switch {
	case st.noPager, !st.usePager && cmd.Annotations[pagedByDefault] == "":
		return false
	case pager.Off(st.pager), st.deps.Terminal == nil, st.deps.StartPager == nil:
		return false
	default:
		return st.deps.Terminal(out)
	}
}

// color reports whether output to w may use colour. Paged output takes colour when the
// output the pager shows on does.
func (st *state) color(w io.Writer) bool {
	if st.deps.Color == nil {
		return false
	}
	if st.paged != nil && w == st.paged {
		w = st.pagedOut
	}
	return st.deps.Color(w)
}
