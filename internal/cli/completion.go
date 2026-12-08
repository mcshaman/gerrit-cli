package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"syscall"

	"github.com/mcshaman/gerrit-cli/internal/cache"
	"github.com/mcshaman/gerrit-cli/internal/completion"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func newCompletionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "completion bash|zsh|fish",
		Short: "Print the shell completion script",
		Long: "Prints a script that makes your shell complete gerrit's commands, flags, projects,\n" +
			"branches, groups, people and change numbers.\n\n" +
			"bash (needs the bash-completion package):\n" +
			"  mkdir -p ~/.local/share/bash-completion/completions\n" +
			"  gerrit completion bash > ~/.local/share/bash-completion/completions/gerrit\n\n" +
			"zsh (add to the end of ~/.zshrc, so it comes after compinit or oh-my-zsh):\n" +
			"  echo 'source <(gerrit completion zsh)' >> ~/.zshrc\n\n" +
			"fish:\n" +
			"  gerrit completion fish > ~/.config/fish/completions/gerrit.fish\n\n" +
			"The scripts also complete grr, gerrit's short name, when it's installed.\n\n" +
			"Then open a new shell. Values come from a cache that `gerrit config init` starts\n" +
			"filling and `gerrit cache refresh` fills by hand; anything missing is fetched the\n" +
			"first time it's completed.",
		Example: "  gerrit completion bash > ~/.local/share/bash-completion/completions/gerrit\n" +
			"  source <(gerrit completion zsh)\n" +
			"  gerrit completion fish > ~/.config/fish/completions/gerrit.fish",
		ValidArgs:             []string{"bash", "zsh", "fish"},
		Args:                  cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		DisableFlagsInUseLine: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			root := cmd.Root()
			var script bytes.Buffer
			var err error
			switch args[0] {
			case "bash":
				err = root.GenBashCompletionV2(&script, true)
			case "zsh":
				err = root.GenZshCompletion(&script)
			default:
				err = root.GenFishCompletion(&script, true)
			}
			if err != nil {
				return err
			}
			// The same script completes the short name too.
			withAlias, err := completion.AddAlias(args[0], script.String(), root.Name(), completion.ShortName)
			if err != nil {
				return err
			}
			_, err = io.WriteString(cmd.OutOrStdout(), withAlias)
			return err
		},
	}
}

// completionSource returns the cache-backed completion values for the configured server.
func (st *state) completionSource() (completion.Source, error) {
	if st.err != nil {
		return completion.Source{}, st.err
	}
	if st.opts.Host == "" {
		return completion.Source{}, errNoHost
	}
	root, err := st.deps.CacheDir()
	if err != nil {
		return completion.Source{}, err
	}
	return completion.Source{
		Store:  cache.Store{Dir: cache.ServerDir(root, st.opts.Host, st.opts.Port)},
		Client: st.client,
		Refresh: func(kind completion.Kind, project string) {
			args := append(st.connectionArgs(), "cache", "refresh", string(kind))
			if kind == completion.Branches {
				args = append(args, "--project", project)
			}
			_ = st.deps.StartRefresh(args) // best effort: the stale values still work
		},
		Now: st.deps.Now,
	}, nil
}

// connectionArgs are the flags that make another gerrit process use the same server.
func (st *state) connectionArgs() []string {
	args := []string{"--host", st.opts.Host, "--port", strconv.Itoa(st.opts.Port)}
	if st.opts.User != "" {
		args = append(args, "--user", st.opts.User)
	}
	return args
}

// complete returns a Cobra completion function offering values of kind. For branches,
// projectOf names the project whose branches to offer.
func (st *state) complete(kind completion.Kind, projectOf func(*cobra.Command) string) cobra.CompletionFunc {
	return func(cmd *cobra.Command, _ []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		items, ok := st.completionItems(cmd, kind, projectOf)
		if !ok {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return completion.Matches(items, toComplete), cobra.ShellCompDirectiveNoFileComp
	}
}

// completePaths is complete for names with folders: it offers one folder level at a time.
func (st *state) completePaths(kind completion.Kind) cobra.CompletionFunc {
	return func(cmd *cobra.Command, _ []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		items, ok := st.completionItems(cmd, kind, nil)
		if !ok {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		values, folders := completion.PathMatches(items, toComplete)
		if folders {
			return values, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
		}
		return values, cobra.ShellCompDirectiveNoFileComp
	}
}

// completionItems returns the values of kind to complete from, and starts fetching the
// current repository's branches in the background if they aren't cached yet.
func (st *state) completionItems(
	cmd *cobra.Command,
	kind completion.Kind,
	projectOf func(*cobra.Command) string,
) ([]completion.Item, bool) {
	// Completion skips the persistent pre-run, so settle the settings here.
	st.resolve(cmd)
	project := ""
	if kind == completion.Branches {
		if project = projectOf(cmd); project == "" {
			return nil, false
		}
	}
	src, err := st.completionSource()
	if err != nil {
		return nil, false
	}
	if kind != completion.Branches {
		if repo := st.repoProject(cmd.Context()); repo != "" {
			src.Prefetch(completion.Branches, repo)
		}
	}
	items, err := src.Items(cmd.Context(), kind, project)
	if err != nil {
		cobra.CompDebugln(err.Error(), true)
		return nil, false
	}
	return items, true
}

// offerNothingByDefault makes every argument and flag value without a completion of its own
// offer nothing, instead of Cobra's fallback to file names: no gerrit command takes a file.
func offerNothingByDefault(cmd *cobra.Command) {
	for _, sub := range cmd.Commands() {
		offerNothingByDefault(sub)
	}
	if cmd.ValidArgsFunction == nil && len(cmd.ValidArgs) == 0 {
		cmd.ValidArgsFunction = cobra.NoFileCompletions
	}
	cmd.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) { noFileFlag(cmd, f) })
	cmd.PersistentFlags().VisitAll(func(f *pflag.Flag) { noFileFlag(cmd, f) })
}

func noFileFlag(cmd *cobra.Command, f *pflag.Flag) {
	if f.Value.Type() == "bool" {
		return
	}
	if _, ok := cmd.GetFlagCompletionFunc(f.Name); ok {
		return
	}
	// Only fails for a flag that has a completion already.
	_ = cmd.RegisterFlagCompletionFunc(f.Name, cobra.NoFileCompletions)
}

// completeFirstArg completes a command's single positional argument.
func (st *state) completeFirstArg(kind completion.Kind) cobra.CompletionFunc {
	values := st.complete(kind, nil)
	return func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return values(cmd, args, toComplete)
	}
}

// projectFlagOrRepo is the --project flag's value, else the current repository's project.
func (st *state) projectFlagOrRepo(cmd *cobra.Command) string {
	if f := cmd.Flags().Lookup("project"); f != nil && f.Value.String() != "" {
		return f.Value.String()
	}
	return st.repoProject(cmd.Context())
}

// startDetached runs this executable with args in the background, in its own session so it
// outlives the completion request that started it.
func startDetached(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find own executable: %w", err)
	}
	cmd := exec.CommandContext(context.Background(), exe, args...) //nolint:gosec // our own binary
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start background refresh: %w", err)
	}
	return cmd.Process.Release()
}
