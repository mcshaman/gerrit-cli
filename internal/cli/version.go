package cli

import (
	"fmt"

	"github.com/mcshaman/gerrit-cli/internal/buildinfo"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/output"

	"github.com/spf13/cobra"
)

type versionView struct {
	Client buildinfo.Info `json:"client"`
	Server *serverView    `json:"server"` // null when no host is configured or with --client
}

type serverView struct {
	Host    string `json:"host"`
	Version string `json:"version"`
}

func newVersionCmd(st *state) *cobra.Command {
	var clientOnly, asJSON bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print the CLI version and the Gerrit server's version",
		Example: "  gerrit version\n" +
			"  gerrit version --host review.example.com\n" +
			"  gerrit version --client\n" +
			"  gerrit version --json",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			view := versionView{Client: buildinfo.Get()}
			if !clientOnly && (st.err != nil || st.opts.Host != "") {
				c, err := st.client()
				if err != nil {
					return err
				}
				v, err := gerrit.ServerVersion(cmd.Context(), c)
				if err != nil {
					return err
				}
				view.Server = &serverView{Host: st.opts.Host, Version: v}
			}
			if asJSON {
				return output.JSON(out, view)
			}
			fmt.Fprintf(out, "gerrit-cli %s\n", view.Client)
			switch {
			case clientOnly:
			case view.Server == nil:
				fmt.Fprint(out, "server: not configured (run `gerrit config init` or pass --host)\n")
			default:
				fmt.Fprintf(out, "server: Gerrit %s at %s\n", view.Server.Version, view.Server.Host)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&clientOnly, "client", false, "print only the CLI version, without contacting the server")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}
