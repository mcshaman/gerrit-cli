package cli

import (
	"fmt"

	"github.com/mcshaman/gerrit-cli/internal/completion"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/output"

	"github.com/spf13/cobra"
)

func newProjectCmd(st *state) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "project",
		Short:   "Work with projects (repositories)",
		Example: "  gerrit project list --prefix tools/",
	}
	cmd.AddCommand(st.viewed(newProjectListCmd(st)))
	return cmd
}

func newProjectListCmd(st *state) *cobra.Command {
	var (
		q      gerrit.ProjectQuery
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List projects",
		Example: "  gerrit project list --prefix tools/\n" +
			"  gerrit project list --match api --description\n" +
			"  gerrit project list --json | jq -r '.[].name'",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := st.client()
			if err != nil {
				return err
			}
			projects, more, err := gerrit.ListProjects(cmd.Context(), c, q)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return output.JSON(out, projects)
			}
			if len(projects) == 0 {
				fmt.Fprint(cmd.ErrOrStderr(), "No projects found.\n")
				return nil
			}
			headers := []string{"NAME", "STATE"}
			if q.Descriptions {
				headers = append(headers, "DESCRIPTION")
			}
			rows := make([][]string, len(projects))
			for i, p := range projects {
				rows[i] = []string{p.Name, p.State}
				if q.Descriptions {
					rows[i] = append(rows[i], p.Description)
				}
			}
			if err := output.Table(out, headers, rows); err != nil {
				return err
			}
			if more {
				fmt.Fprint(cmd.ErrOrStderr(), "More projects exist; raise --limit to see them.\n")
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVarP(&q.Prefix, "prefix", "p", "", "only projects whose name starts with this")
	f.StringVarP(&q.Match, "match", "m", "", "only projects whose name contains this")
	f.IntVarP(&q.Limit, "limit", "n", 0, "list at most this many projects (0 for the server's limit)")
	f.BoolVarP(&q.Descriptions, "description", "d", false, "include project descriptions")
	f.BoolVar(&asJSON, "json", false, "print JSON")
	_ = cmd.RegisterFlagCompletionFunc("prefix", st.completePaths(completion.Projects))
	return cmd
}
