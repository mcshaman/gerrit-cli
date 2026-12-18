package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/mcshaman/gerrit-cli/internal/config"
	"github.com/mcshaman/gerrit-cli/internal/output"
	"github.com/mcshaman/gerrit-cli/internal/pager"

	"github.com/spf13/cobra"
)

func newConfigCmd(st *state) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Set up and show connection settings",
		Example: "  gerrit config init --host review.example.com\n" +
			"  gerrit config show",
	}
	cmd.AddCommand(newConfigInitCmd(st), newConfigShowCmd(st))
	return cmd
}

func newConfigInitCmd(st *state) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Write the config file with your Gerrit host, port and user",
		Long: "Writes the config file (~/.config/gerrit-cli/config.yaml, or $GERRIT_CONFIG).\n" +
			"Values come from --host, --port and --user; without --host it asks for the host.",
		Example: "  gerrit config init --host review.example.com\n" +
			"  gerrit config init --host review --port 0   # ssh config alias decides port and user",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if st.configPath == "" {
				path, err := st.deps.ConfigPath()
				if err != nil {
					return err
				}
				st.configPath = path
			}
			flags := cmd.Flags()
			host := st.flags.Host
			if !flags.Changed("host") {
				var err error
				host, err = promptLine(cmd.InOrStdin(), cmd.ErrOrStderr(), "Gerrit SSH host (or ~/.ssh/config alias): ")
				if err != nil {
					return err
				}
			}
			if host == "" {
				return errors.New("no host given: pass --host")
			}
			settings := config.Settings{Host: host, User: st.flags.User}
			if flags.Changed("port") && st.flags.Port != DefaultPort {
				settings.Port = st.flags.Port
			}
			if err := config.Save(st.configPath, settings, force); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Saved %s\nCheck the connection with: gerrit version\n", st.configPath)
			// Fill the completion cache now, so the first Tab needn't wait for the server. It
			// reads the file just saved; a failure only means completion fetches later.
			if err := st.deps.StartRefresh([]string{"cache", "refresh"}); err == nil {
				fmt.Fprint(out, "Filling the completion cache in the background.\n")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "replace an existing config file")
	return cmd
}

func promptLine(in io.Reader, prompt io.Writer, question string) (string, error) {
	fmt.Fprint(prompt, question)
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read answer: %w", err)
	}
	return strings.TrimSpace(line), nil
}

type configView struct {
	Host             string            `json:"host"`
	Port             int               `json:"port"`
	User             string            `json:"user"`
	SSHCommand       string            `json:"sshCommand"`
	HTTPURL          string            `json:"httpUrl"`
	HTTPUser         string            `json:"httpUser"`
	HTTPTokenSet     bool              `json:"httpTokenSet"` // never the token itself
	HTTPTokenCommand string            `json:"httpTokenCommand"`
	Pager            string            `json:"pager"` // "" or "cat" means paging is off
	Sources          map[string]string `json:"sources"`
	ConfigFile       string            `json:"configFile"`
	ConfigFileFound  bool              `json:"configFileFound"`
}

func newConfigShowCmd(st *state) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show",
		Short: "Show the settings in effect and where each one comes from",
		Example: "  gerrit config show\n" +
			"  GERRIT_HOST=review.example.com gerrit config show --json",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if st.err != nil {
				return st.err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return output.JSON(out, configView{
					Host: st.opts.Host, Port: st.opts.Port, User: st.opts.User, SSHCommand: st.opts.SSHCommand,
					HTTPURL: st.opts.HTTPURL, HTTPUser: st.opts.HTTPUser, HTTPTokenSet: st.opts.HTTPToken != "",
					HTTPTokenCommand: st.opts.HTTPTokenCommand,
					Pager:            st.pager,
					Sources:          st.sources,
					ConfigFile:       st.configPath, ConfigFileFound: st.configFound,
				})
			}
			user := st.opts.User
			if user == "" {
				user = "(not set: ssh config decides)"
			}
			port := strconv.Itoa(st.opts.Port)
			if st.opts.Port == 0 {
				port = "0 (ssh config decides)"
			}
			rows := [][]string{
				{"host", orNotSet(st.opts.Host), st.sources["host"]},
				{"port", port, st.sources["port"]},
				{"user", user, st.sources["user"]},
				{"ssh_command", orDefault(st.opts.SSHCommand, "ssh"), st.sources["ssh_command"]},
				{"http_url", orDefault(st.opts.HTTPURL, "(the server's change URLs decide)"), st.sources["http_url"]},
				{"http_user", orDefault(st.opts.HTTPUser, "(user)"), st.sources["http_user"]},
				{"http_token", tokenState(st.opts.HTTPToken, st.opts.HTTPTokenCommand), st.sources["http_token"]},
				{"http_token_command", orNotSet(st.opts.HTTPTokenCommand), st.sources["http_token_command"]},
				{"pager", pagerState(st.pager), st.sources["pager"]},
			}
			if err := output.Table(out, []string{"SETTING", "VALUE", "SOURCE"}, rows); err != nil {
				return err
			}
			note := ""
			if !st.configFound {
				note = " (not created yet: run `gerrit config init`)"
			}
			fmt.Fprintf(out, "\nConfig file: %s%s\n", st.configPath, note)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// tokenState says whether a token is set and where it comes from, never what it is. It
// doesn't run http_token_command.
func tokenState(token, command string) string {
	switch {
	case token != "":
		return "(set)"
	case command != "":
		return "(from http_token_command)"
	default:
		return "(not set: no REST API features)"
	}
}

// pagerState is the pager command, saying when it turns paging off.
func pagerState(command string) string {
	switch {
	case strings.TrimSpace(command) == "":
		return "(empty: no paging)"
	case pager.Off(command):
		return command + " (no paging)"
	default:
		return command
	}
}

func orNotSet(s string) string {
	if s == "" {
		return "(not set)"
	}
	return s
}
