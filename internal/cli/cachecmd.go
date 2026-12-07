package cli

import (
	"fmt"

	"github.com/mcshaman/gerrit-cli/internal/cache"
	"github.com/mcshaman/gerrit-cli/internal/completion"

	"github.com/spf13/cobra"
)

func newCacheCmd(st *state) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cache",
		Short: "Manage the completion cache",
		Long: "Shell completion reads projects, groups, people, branches and your open changes\n" +
			"from a cache in ~/.cache/gerrit-cli (or $GERRIT_CACHE_DIR). Entries older than a\n" +
			"day (5 minutes for changes) are refreshed in the background as you complete.",
		Example: "  gerrit cache refresh\n" +
			"  gerrit cache clear",
	}
	cmd.AddCommand(newCacheRefreshCmd(st), newCacheClearCmd(st))
	return cmd
}

func newCacheRefreshCmd(st *state) *cobra.Command {
	var project string
	cmd := &cobra.Command{
		Use:   "refresh [projects|groups|accounts|changes|branches...]",
		Short: "Fetch completion values from the server now",
		Long: "Fetches the given kinds, or all of them. Branches are fetched for --project, or\n" +
			"for the current repository's project; they are skipped when there is neither.",
		Example: "  gerrit cache refresh\n" +
			"  gerrit cache refresh accounts\n" +
			"  gerrit cache refresh branches --project tools/cli",
		ValidArgs: []string{"projects", "groups", "accounts", "changes", "branches"},
		RunE: func(cmd *cobra.Command, args []string) error {
			kinds := completion.Kinds
			explicit := len(args) > 0
			if explicit {
				kinds = nil
				for _, a := range args {
					k, err := completion.ParseKind(a)
					if err != nil {
						return err
					}
					kinds = append(kinds, k)
				}
			}
			src, err := st.completionSource()
			if err != nil {
				return err
			}
			c, err := st.client()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			for _, k := range kinds {
				p := ""
				if k == completion.Branches {
					if p = project; p == "" {
						p = st.repoProject(cmd.Context())
					}
					if p == "" {
						if explicit {
							return fmt.Errorf("refresh branches: pass --project or run inside a clone of a %s project", st.opts.Host)
						}
						continue
					}
				}
				items, err := src.Update(cmd.Context(), c, k, p)
				if err != nil {
					return fmt.Errorf("refresh %s: %w", k, err)
				}
				if p != "" {
					fmt.Fprintf(out, "%s of %s: %d\n", k, p, len(items))
				} else {
					fmt.Fprintf(out, "%s: %d\n", k, len(items))
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&project, "project", "p", "", "project whose branches to fetch")
	_ = cmd.RegisterFlagCompletionFunc("project", st.complete(completion.Projects, nil))
	return cmd
}

func newCacheClearCmd(st *state) *cobra.Command {
	return &cobra.Command{
		Use:     "clear",
		Short:   "Delete the completion cache for every server",
		Example: "  gerrit cache clear",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := st.deps.CacheDir()
			if err != nil {
				return err
			}
			if err := cache.Clear(root); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Cleared %s\n", root)
			return nil
		},
	}
}
