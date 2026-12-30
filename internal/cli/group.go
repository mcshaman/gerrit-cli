package cli

import (
	"fmt"

	"github.com/mcshaman/gerrit-cli/internal/completion"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/output"

	"github.com/spf13/cobra"
)

func newGroupCmd(st *state) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "group",
		Short: "Work with groups of accounts",
		Example: "  gerrit group list --member alice\n" +
			`  gerrit group members "Release Team"`,
	}
	cmd.AddCommand(st.viewed(newGroupListCmd(st)), st.viewed(newGroupMembersCmd(st)))
	return cmd
}

func newGroupListCmd(st *state) *cobra.Command {
	var (
		q      gerrit.GroupQuery
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List groups",
		Example: "  gerrit group list --match release\n" +
			"  gerrit group list --member alice",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := st.client()
			if err != nil {
				return err
			}
			groups, err := gerrit.ListGroups(cmd.Context(), c, q)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return output.JSON(out, groups)
			}
			if len(groups) == 0 {
				fmt.Fprint(cmd.ErrOrStderr(), "No groups found.\n")
				return nil
			}
			rows := make([][]string, len(groups))
			for i, g := range groups {
				rows[i] = []string{g.Name, g.OwnerName, g.Description}
			}
			return output.Table(out, []string{"NAME", "OWNER", "DESCRIPTION"}, rows)
		},
	}
	f := cmd.Flags()
	f.StringVarP(&q.Project, "project", "p", "", "only groups with rights on this project")
	f.StringVar(&q.User, "member", "", "only groups this account (username or email) belongs to")
	f.StringVarP(&q.Match, "match", "m", "", "only groups whose name contains this")
	f.BoolVar(&q.Owned, "owned", false, "only groups you own")
	f.IntVarP(&q.Limit, "limit", "n", 0, "list at most this many groups (0 for no limit)")
	f.BoolVar(&asJSON, "json", false, "print JSON")
	_ = cmd.RegisterFlagCompletionFunc("project", st.complete(completion.Projects, nil))
	_ = cmd.RegisterFlagCompletionFunc("member", st.complete(completion.Accounts, nil))
	return cmd
}

func newGroupMembersCmd(st *state) *cobra.Command {
	var (
		recursive bool
		asJSON    bool
	)
	cmd := &cobra.Command{
		Use:   "members <group>",
		Short: "List the members of a group",
		Example: `  gerrit group members "Release Team"
` +
			`  gerrit group members "Release Team" --recursive --json`,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: st.completeFirstArg(completion.Groups),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := st.client()
			if err != nil {
				return err
			}
			members, err := gerrit.ListMembers(cmd.Context(), c, args[0], recursive)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return output.JSON(out, members)
			}
			if len(members) == 0 {
				fmt.Fprint(cmd.ErrOrStderr(), "The group has no members.\n")
				return nil
			}
			rows := make([][]string, len(members))
			for i, m := range members {
				rows[i] = []string{m.Username, m.Name, m.Email}
			}
			return output.Table(out, []string{"USERNAME", "NAME", "EMAIL"}, rows)
		},
	}
	cmd.Flags().BoolVar(&recursive, "recursive", false, "include members of included groups")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}
