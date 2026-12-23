// Package cli defines the gerrit command tree. Commands stay thin: they parse flags, call
// into other internal packages and print the result.
package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/mcshaman/gerrit-cli/internal/cache"
	"github.com/mcshaman/gerrit-cli/internal/config"
	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/gerritrest"
	"github.com/mcshaman/gerrit-cli/internal/gitrepo"
	"github.com/mcshaman/gerrit-cli/internal/output"
	"github.com/mcshaman/gerrit-cli/internal/pager"
	"github.com/mcshaman/gerrit-cli/internal/sshexec"

	"github.com/spf13/cobra"
)

// DefaultPort is Gerrit's standard SSH port.
const DefaultPort = 29418

var errNoHost = errors.New("no Gerrit host configured: run `gerrit config init`, pass --host or set GERRIT_HOST")

// Options are the connection settings shared by every command.
type Options struct {
	Host       string
	Port       int
	User       string
	SSHCommand string // replaces "ssh"; empty means ssh from PATH
	// HTTPURL, HTTPUser and HTTPToken reach the REST API; without a token it isn't used.
	// HTTPTokenCommand prints the token when HTTPToken isn't set.
	HTTPURL          string
	HTTPUser         string
	HTTPToken        string
	HTTPTokenCommand string
}

// Deps holds what commands need from the outside world, so tests can replace it.
type Deps struct {
	NewClient func(Options) gerrit.Client
	// RunTokenCommand runs http_token_command and returns what it prints.
	RunTokenCommand func(ctx context.Context, command string) (string, error)
	// NewREST connects to the REST API at url with user's access token.
	NewREST    func(url, user, token string) gerrit.REST
	ConfigPath func() (string, error)
	// Git runs git in the repository in the current directory.
	Git gitrepo.Git
	// OpenURL opens a web page in the user's browser.
	OpenURL  func(ctx context.Context, url string) error
	Location *time.Location
	CacheDir func() (string, error)
	Now      func() time.Time
	// StartRefresh runs gerrit with args in the background without waiting for it.
	StartRefresh func(args []string) error
	// Color reports whether output to w may use colour. nil means never.
	Color func(w io.Writer) bool
	// Terminal reports whether w is a terminal, so output to it may be paged. nil means never.
	Terminal func(w io.Writer) bool
	// StartPager runs the pager command with its output going to out and its errors to
	// errOut. What is written to the writer it returns is paged; Close waits for the pager.
	StartPager func(command string, out, errOut io.Writer) (io.WriteCloser, error)
}

// DefaultDeps connects through the system ssh binary and reads the user's config file.
func DefaultDeps() Deps {
	return Deps{
		NewClient: func(o Options) gerrit.Client {
			return &sshexec.Client{Host: o.Host, Port: o.Port, User: o.User, Command: o.SSHCommand}
		},
		NewREST: func(url, user, token string) gerrit.REST {
			return &gerritrest.Client{URL: url, User: user, Token: token}
		},
		RunTokenCommand: runTokenCommand,
		ConfigPath:      config.DefaultPath,
		Git:             gitrepo.Local{},
		OpenURL:         openURL,
		Location:        time.Local,
		CacheDir:        cache.DefaultDir,
		Now:             time.Now,
		StartRefresh:    startDetached,
		Color:           output.ColorTerminal,
		Terminal:        output.Terminal,
		StartPager: func(command string, out, errOut io.Writer) (io.WriteCloser, error) {
			return pager.Start(command, out, errOut)
		},
	}
}

// Execute runs the CLI with args (without the program name) and returns the exit code.
func Execute(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	root := NewRootCmd(DefaultDeps())
	root.SetOut(stdout)
	root.SetErr(stderr)
	err := Run(ctx, root, args)
	var exit *exitError
	if err != nil && (!errors.As(err, &exit) || exit.err != nil) {
		fmt.Fprintf(stderr, "gerrit: %v\n", err)
	}
	return ExitCode(err)
}

// exitError ends the program with code. err, when set, is reported like any other error;
// without it the command has already said what happened.
type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string {
	if e.err == nil {
		return fmt.Sprintf("exit status %d", e.code)
	}
	return e.err.Error()
}

func (e *exitError) Unwrap() error { return e.err }

// ExitCode is the exit code for what a command returned: 0 for nil, 1 for an error, unless
// the command chose another.
func ExitCode(err error) int {
	var exit *exitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.code
	default:
		return 1
	}
}

// Groups of the root command's subcommands in --help.
const (
	commandsGroup  = "commands"
	shortcutsGroup = "shortcuts"
)

// shortcut makes cmd, a second copy of a gerrit change command, the same command at the root.
func shortcut(cmd *cobra.Command) *cobra.Command {
	name := cmd.Name()
	cmd.GroupID = shortcutsGroup
	cmd.Short = fmt.Sprintf("%s (gerrit change %s)", cmd.Short, name)
	cmd.Example = strings.ReplaceAll(cmd.Example, "gerrit change "+name, "gerrit "+name)
	long := cmd.Long
	if long == "" {
		long = cmd.Short + "."
	}
	cmd.Long = fmt.Sprintf("Shortcut for `gerrit change %s`.\n\n%s", name, long)
	return cmd
}

// deprecated keeps cmd, a second copy of a gerrit change command that used to be at the
// root, working there for now: hidden, and saying on stderr to use the new one. (Cobra's
// Deprecated would say it on stdout, in the way of --json.)
func deprecated(cmd *cobra.Command) *cobra.Command {
	var mark func(c *cobra.Command, path string)
	mark = func(c *cobra.Command, path string) {
		path += " " + c.Name()
		c.Hidden = true
		c.Example = strings.ReplaceAll(c.Example, "gerrit change "+cmd.Name(), "gerrit "+cmd.Name())
		if run := c.RunE; run != nil {
			c.RunE = func(c *cobra.Command, args []string) error {
				fmt.Fprintf(c.ErrOrStderr(), "Note: use `gerrit change%s`; `gerrit%s` will be removed.\n", path, path)
				return run(c, args)
			}
		}
		for _, sub := range c.Commands() {
			mark(sub, path)
		}
	}
	mark(cmd, "")
	return cmd
}

// state is shared by every command: the resolved settings and where each came from.
type state struct {
	deps        Deps
	flags       Options
	opts        Options
	sources     map[string]string
	configPath  string
	configFound bool
	err         error // a config file or env problem, reported by commands that need settings
	// The HTTP access token from http_token_command, once it has run.
	tokenRun bool
	token    string
	tokenErr error
	// The pager command ("cat" or "" for none), and the --pager and --no-pager flags.
	pager    string
	usePager bool
	noPager  bool
	// While output is paged: what commands write to, and the output the pager shows on.
	paged    io.Writer
	pagedOut io.Writer
}

// NewRootCmd builds the full command tree.
func NewRootCmd(deps Deps) *cobra.Command {
	st := &state{deps: deps}
	root := &cobra.Command{
		Use:   "gerrit",
		Short: "Work with Gerrit code review from the command line",
		Long: "gerrit wraps Gerrit's SSH commands in friendly subcommands.\n\n" +
			"It connects with your own ssh setup (keys, agent, ~/.ssh/config), so anything\n" +
			"that works with `ssh -p 29418 <host> gerrit …` works here. Settings come from\n" +
			"flags, then GERRIT_* environment variables, then the config file\n" +
			"(see `gerrit config init`). With an HTTP access token (http_token_command or\n" +
			"http_token in the config file, or GERRIT_HTTP_TOKEN_COMMAND or GERRIT_HTTP_TOKEN)\n" +
			"it also reads the REST API, for what SSH doesn't show.",
		Example: "  gerrit config init --host review.example.com\n" +
			"  gerrit change list --reviewer self --all-projects\n" +
			"  gerrit change view 12345\n" +
			"  gerrit review 12345 -l Code-Review=+1 -m \"Looks good\"\n" +
			"  gerrit push --topic login-fix -r alice",
		SilenceUsage:      true,
		SilenceErrors:     true,
		DisableAutoGenTag: true,
		// Our own completion command replaces Cobra's, which also offers PowerShell.
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
		PersistentPreRun: func(cmd *cobra.Command, _ []string) {
			st.resolve(cmd)
		},
	}

	f := root.PersistentFlags()
	f.StringVar(&st.flags.Host, "host", "", "Gerrit SSH host or ~/.ssh/config alias (env GERRIT_HOST)")
	f.IntVar(&st.flags.Port, "port", DefaultPort, "Gerrit SSH port; 0 leaves it to your ssh config (env GERRIT_PORT)")
	f.StringVar(&st.flags.User, "user", "", "Gerrit user name; empty leaves it to your ssh config (env GERRIT_USER)")
	f.BoolVar(&st.usePager, "pager", false,
		"page the output with the pager (env GERRIT_PAGER), even of a command that doesn't by default")
	f.BoolVar(&st.noPager, "no-pager", false, "don't page the output")

	root.AddGroup(
		&cobra.Group{ID: commandsGroup, Title: "Commands:"},
		&cobra.Group{ID: shortcutsGroup, Title: "Shortcuts for the change commands you use most:"},
	)
	root.AddCommand(
		newVersionCmd(st),
		newConfigCmd(st),
		newProjectCmd(st),
		newChangeCmd(st),
		newGroupCmd(st),
		newCacheCmd(st),
		newCompletionCmd(),
	)
	for _, cmd := range root.Commands() {
		cmd.GroupID = commandsGroup
	}
	root.SetHelpCommandGroupID(commandsGroup)
	root.AddCommand(
		shortcut(newPushCmd(st)),
		shortcut(newCheckoutCmd(st)),
		shortcut(newReviewCmd(st)),
		shortcut(newOpenCmd(st)),
		deprecated(newReviewerCmd(st)),
	)
	offerNothingByDefault(root)
	st.pageOutput(root)
	return root
}

// resolve merges the settings: default, then config file, then environment, then flags.
func (st *state) resolve(cmd *cobra.Command) {
	st.opts = Options{Port: DefaultPort}
	st.sources = map[string]string{"host": notSet, "port": byDefault, "user": notSet, "ssh_command": byDefault,
		"http_url": byDefault, "http_user": byDefault, "http_token": notSet, "http_token_command": notSet,
		"pager": byDefault,
	}
	st.pager = pager.Default
	if v, ok := os.LookupEnv("PAGER"); ok {
		st.pager, st.sources["pager"] = v, "env PAGER"
	}
	st.err = st.loadConfig()
	if st.err == nil {
		st.err = st.applyEnv()
	}
	flags := cmd.Flags()
	if flags.Changed("host") {
		st.opts.Host, st.sources["host"] = st.flags.Host, "flag --host"
	}
	if flags.Changed("port") {
		st.opts.Port, st.sources["port"] = st.flags.Port, "flag --port"
	}
	if flags.Changed("user") {
		st.opts.User, st.sources["user"] = st.flags.User, "flag --user"
	}
}

// Sources of a setting: the config file gave it, it has its default, or nothing set it.
const (
	fromConfigFile = "config file"
	byDefault      = "default"
	notSet         = "not set"
)

func (st *state) loadConfig() error {
	path, err := st.deps.ConfigPath()
	if err != nil {
		return err
	}
	st.configPath = path
	file, found, err := config.Load(path)
	st.configFound = found
	if err != nil {
		return err
	}
	if file.Host != "" {
		st.opts.Host, st.sources["host"] = file.Host, fromConfigFile
	}
	if file.Port != 0 {
		st.opts.Port, st.sources["port"] = file.Port, fromConfigFile
	}
	if file.User != "" {
		st.opts.User, st.sources["user"] = file.User, fromConfigFile
	}
	if file.SSHCommand != "" {
		st.opts.SSHCommand, st.sources["ssh_command"] = file.SSHCommand, fromConfigFile
	}
	if file.HTTPURL != "" {
		st.opts.HTTPURL, st.sources["http_url"] = file.HTTPURL, fromConfigFile
	}
	if file.HTTPUser != "" {
		st.opts.HTTPUser, st.sources["http_user"] = file.HTTPUser, fromConfigFile
	}
	if file.HTTPToken != "" {
		st.opts.HTTPToken, st.sources["http_token"] = file.HTTPToken, fromConfigFile
	}
	if file.HTTPTokenCommand != "" {
		st.opts.HTTPTokenCommand, st.sources["http_token_command"] = file.HTTPTokenCommand, fromConfigFile
	}
	if file.Pager != nil {
		st.pager, st.sources["pager"] = *file.Pager, fromConfigFile
	}
	return nil
}

func (st *state) applyEnv() error {
	if v, ok := os.LookupEnv("GERRIT_HOST"); ok {
		st.opts.Host, st.sources["host"] = v, "env GERRIT_HOST"
	}
	if v, ok := os.LookupEnv("GERRIT_USER"); ok {
		st.opts.User, st.sources["user"] = v, "env GERRIT_USER"
	}
	if v, ok := os.LookupEnv("GERRIT_SSH_COMMAND"); ok {
		st.opts.SSHCommand, st.sources["ssh_command"] = v, "env GERRIT_SSH_COMMAND"
	}
	if v, ok := os.LookupEnv("GERRIT_HTTP_URL"); ok {
		st.opts.HTTPURL, st.sources["http_url"] = v, "env GERRIT_HTTP_URL"
	}
	if v, ok := os.LookupEnv("GERRIT_HTTP_USER"); ok {
		st.opts.HTTPUser, st.sources["http_user"] = v, "env GERRIT_HTTP_USER"
	}
	if v, ok := os.LookupEnv("GERRIT_HTTP_TOKEN"); ok {
		st.opts.HTTPToken, st.sources["http_token"] = v, "env GERRIT_HTTP_TOKEN"
	}
	if v, ok := os.LookupEnv("GERRIT_HTTP_TOKEN_COMMAND"); ok {
		st.opts.HTTPTokenCommand, st.sources["http_token_command"] = v, "env GERRIT_HTTP_TOKEN_COMMAND"
	}
	if v, ok := os.LookupEnv("GERRIT_PAGER"); ok {
		st.pager, st.sources["pager"] = v, "env GERRIT_PAGER"
	}
	if v, ok := os.LookupEnv("GERRIT_PORT"); ok {
		port, err := strconv.Atoi(v)
		if err != nil || port < 0 || port > 65535 {
			return fmt.Errorf("GERRIT_PORT=%q is not a port number", v)
		}
		st.opts.Port, st.sources["port"] = port, "env GERRIT_PORT"
	}
	return nil
}

// client returns a connection to the configured server.
func (st *state) client() (gerrit.Client, error) {
	if st.err != nil {
		return nil, st.err
	}
	if st.opts.Host == "" {
		return nil, errNoHost
	}
	return st.deps.NewClient(st.opts), nil
}

// rest returns the REST API of the server ch is on, or nil when no HTTP access token is set.
// Its address is http_url, or else the root of ch's URL (Gerrit's canonical web address).
func (st *state) rest(ctx context.Context, ch gerrit.Change) (gerrit.REST, error) {
	token, err := st.httpToken(ctx)
	if err != nil || token == "" {
		return nil, err
	}
	url := st.opts.HTTPURL
	if url == "" {
		root, _, ok := strings.Cut(ch.URL, "/c/")
		if !ok {
			return nil, fmt.Errorf("can't tell the server's web address from %q: set http_url", ch.URL)
		}
		url = root + "/"
	}
	user := st.opts.HTTPUser
	if user == "" {
		user = st.opts.User
	}
	if user == "" {
		return nil, errors.New("http_token is set, but not the username it belongs to: " +
			"set http_user to the Username under Settings → HTTP Credentials")
	}
	return st.deps.NewREST(url, user, token), nil
}

// httpToken returns the HTTP access token: http_token, or else what http_token_command
// prints, run at most once; "" when neither is set.
func (st *state) httpToken(ctx context.Context) (string, error) {
	if st.opts.HTTPToken != "" || st.opts.HTTPTokenCommand == "" {
		return st.opts.HTTPToken, nil
	}
	if st.tokenRun {
		return st.token, st.tokenErr
	}
	st.tokenRun = true
	out, err := st.deps.RunTokenCommand(ctx, st.opts.HTTPTokenCommand)
	switch token := strings.TrimSpace(out); {
	case err != nil:
		st.tokenErr = fmt.Errorf("get the HTTP access token: http_token_command failed: %w.\n%s",
			err, st.tokenCommandHelp())
	case token == "":
		st.tokenErr = fmt.Errorf("get the HTTP access token: http_token_command printed nothing.\n%s",
			st.tokenCommandHelp())
	default:
		st.token = token
	}
	return st.token, st.tokenErr
}

// tokenCommandHelp says, for a failed http_token_command, what ran, where it was set, how to
// find out why it failed and how to do without it. A keyring or password manager that is
// locked is the usual cause: over ssh it can't ask for its password, so the command fails
// without saying why.
func (st *state) tokenCommandHelp() string {
	setIn := st.configPath
	if st.sources["http_token_command"] != fromConfigFile {
		setIn = "$GERRIT_HTTP_TOKEN_COMMAND"
	}
	return fmt.Sprintf("  It ran: %s\n"+
		"  Set in: %s\n"+
		"  Run it yourself to see why. If it reads a keyring or password manager, check that it\n"+
		"  is unlocked: over ssh, or before you log in to the desktop, it may not be able to ask\n"+
		"  for its password.\n"+
		"  To run without the token (over ssh only), put GERRIT_HTTP_TOKEN_COMMAND= in front of\n"+
		"  the command.", st.opts.HTTPTokenCommand, setIn)
}

// runTokenCommand runs command with sh, so it can hold options and pipes, and returns what it
// prints. It gets the user's stdin and stderr, so it can ask for a passphrase or report a
// locked keyring.
func runTokenCommand(ctx context.Context, command string) (string, error) {
	cmd := exec.CommandContext(ctx, "sh", "-c", command) //nolint:gosec // the user's own command
	cmd.Stdin, cmd.Stderr = os.Stdin, os.Stderr
	out, err := cmd.Output()
	return string(out), err
}

// repoProject returns the Gerrit project of the git repository in the current directory, or
// "" when there isn't one or its origin remote points at a different server.
func (st *state) repoProject(ctx context.Context) string {
	raw, err := st.deps.Git.RemoteURL(ctx, "origin")
	if err != nil {
		return ""
	}
	remote, ok := gitrepo.ParseRemoteURL(raw)
	if !ok || !remote.Matches(st.opts.Host, st.opts.Port) {
		return ""
	}
	return remote.Project
}

// repoBranch returns the branch the current branch tracks on origin, when the current
// repository is a clone of the configured server; otherwise "".
func (st *state) repoBranch(ctx context.Context) string {
	if st.repoProject(ctx) == "" {
		return ""
	}
	up, err := st.deps.Git.Upstream(ctx)
	if err != nil || up.Remote != "origin" {
		return ""
	}
	return up.Branch
}

// openURL opens url with xdg-open, the desktop's handler for web pages.
func openURL(ctx context.Context, url string) error {
	cmd := exec.CommandContext(ctx, "xdg-open", url) //nolint:gosec // the URL comes from the Gerrit server
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			err = fmt.Errorf("%s: %w", msg, err)
		}
		return fmt.Errorf("open %s with xdg-open: %w (use --print to only show the address)", url, err)
	}
	return nil
}
