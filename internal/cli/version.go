package cli

import (
	"fmt"

	"github.com/mcshaman/gerrit-cli/internal/buildinfo"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"

	"github.com/spf13/cobra"
)

func newVersionCmd(opts *Options, deps Deps) *cobra.Command {
	var clientOnly bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print the CLI version and the Gerrit server's version",
		Example: "  gerrit version --host review.example.com\n" +
			"  gerrit version --client",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "gerrit-cli %s\n", buildinfo.Get())
			if clientOnly {
				return nil
			}
			if opts.Host == "" {
				fmt.Fprint(out, "server: not configured (pass --host or set GERRIT_HOST)\n")
				return nil
			}
			v, err := gerrit.ServerVersion(cmd.Context(), deps.NewClient(*opts))
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "server: Gerrit %s at %s\n", v, opts.Host)
			return nil
		},
	}
	cmd.Flags().BoolVar(&clientOnly, "client", false, "print only the CLI version, without contacting the server")
	return cmd
}
