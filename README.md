# gerrit-cli

`gerrit` is a command-line tool for [Gerrit Code Review](https://www.gerritcodereview.com/). It
wraps Gerrit's SSH commands (`ssh -p 29418 <host> gerrit …`) in friendly subcommands, with tab
completion for projects, people, branches and changes.

It connects with your own ssh setup (keys, agent, `~/.ssh/config`), so if you can push to
Gerrit over ssh, `gerrit` works with no extra credentials. Linux only.

> **Status:** early development; what works is under [Usage](#usage).

## Install

On Ubuntu or Debian, install the `.deb` from the latest
[GitHub Release](https://github.com/mcshaman/gerrit-cli/releases):

```sh
version=$(curl -fsSLI -o /dev/null -w '%{url_effective}' \
	https://github.com/mcshaman/gerrit-cli/releases/latest | sed 's|.*/v||')
deb="gerrit-cli_${version}_$(dpkg --print-architecture).deb"
curl -fLO "https://github.com/mcshaman/gerrit-cli/releases/download/v${version}/${deb}"
sudo apt install "./${deb}"
```

That installs `gerrit`, its short name `grr`, man pages (`man gerrit-change-list`) and shell
completion for bash, zsh and fish; open a new shell to use them. To upgrade, run the same
commands again.

On other Linux systems, take the binary and man pages from the `.tar.gz` archive and set up
[shell completion](#shell-completion) yourself:

```sh
version=$(curl -fsSLI -o /dev/null -w '%{url_effective}' \
	https://github.com/mcshaman/gerrit-cli/releases/latest | sed 's|.*/v||')
arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
curl -fL "https://github.com/mcshaman/gerrit-cli/releases/download/v${version}/gerrit-cli_${version}_linux_${arch}.tar.gz" |
	tar -xz gerrit man
install -m 755 gerrit ~/.local/bin/
ln -s gerrit ~/.local/bin/grr   # the short name, if you want it
install -m 644 -D -t ~/.local/share/man/man1 man/man1/*.1
```

Or build it with Go 1.27 or later:
`go install github.com/mcshaman/gerrit-cli/cmd/gerrit@latest`. Keep only one copy: one in
`~/.local/bin` or `~/go/bin` usually hides the package's in `/usr/bin`.

To uninstall, run `sudo apt remove gerrit-cli`, or delete the files you installed. Settings and
the completion cache stay in `~/.config/gerrit-cli` and `~/.cache/gerrit-cli`.

## Setup

Save your server once, then check the connection:

```sh
gerrit config init --host review.example.com   # add --user or --port if ssh needs them
gerrit version
```

The config file is `~/.config/gerrit-cli/config.yaml` (or `$GERRIT_CONFIG`):

```yaml
host: review.example.com
port: 29418   # optional; 0 leaves it to your ssh config
user: alice   # optional; defaults to your ssh config
ssh_command: ssh -i ~/.ssh/gerrit_key   # optional; replaces ssh, like GIT_SSH_COMMAND
```

Flags beat environment variables, which beat the config file; `gerrit config show` prints the
settings in use and where each came from.

| Flag     | Environment          | Default                                                                    |
| -------- | -------------------- | -------------------------------------------------------------------------- |
| `--host` | `GERRIT_HOST`        | none (required to reach a server); a `~/.ssh/config` alias works           |
| `--port` | `GERRIT_PORT`        | `29418`; `0` leaves it to your ssh config                                  |
| `--user` | `GERRIT_USER`        | your ssh config                                                            |
| —        | `GERRIT_SSH_COMMAND` | `ssh`; run by `sh`, so it can hold options (`ssh -F ~/.ssh/gerrit_config`) |

The settings for the REST API are under [HTTP access token](#http-access-token-optional).

ssh never prompts (`BatchMode=yes`): keys need to be in your agent or have no passphrase, and
the server's host key must already be known. When ssh fails for a common reason, `gerrit` says
what went wrong and what to do.

### HTTP access token (optional)

Everything works over ssh. Some things only Gerrit's REST API shows, so with an HTTP access
token `gerrit` also reads that, and commands show more of what the web UI does; each
command's `--help` says what it adds. Without a token those commands show what ssh can tell
them. With one set, a command that needs the REST API stops with the error when it can't use
it, so a wrong token or username doesn't go unnoticed.

To get a token, open **Settings → HTTP Credentials** in the web UI, enter an ID to recognise it
by (e.g. `gerrit-cli`), optionally an expiration date, click **Generate** and copy the token
it shows. (Older Gerrit versions show a single HTTP password there instead; that works too.)
The **Username** on that page is your `http_user`; the ID is only a label for the token.

| Config file          | Environment                 | Default                                                 |
| -------------------- | --------------------------- | ------------------------------------------------------- |
| `http_token_command` | `GERRIT_HTTP_TOKEN_COMMAND` | none; a command that prints the token, run by `sh`      |
| `http_token`         | `GERRIT_HTTP_TOKEN`         | none; the token itself, which wins over the command     |
| `http_user`          | `GERRIT_HTTP_USER`          | `user`; needed when only your ssh config sets that      |
| `http_url`           | `GERRIT_HTTP_URL`           | the root of the server's change URLs                    |

Without either token setting the REST API isn't used.

**Keep the token out of plain-text files.** It acts as you on the server, so treat it like a
password. The recommended way is your desktop keyring (`secret-tool`, from libsecret, works
with GNOME Keyring and KWallet), with `http_token_command` fetching the token when a command
needs it, and only then:

```sh
secret-tool store --label='gerrit-cli' service gerrit-cli user alice   # paste the token when asked
```

```yaml
http_token_command: secret-tool lookup service gerrit-cli user alice
```

Any command that prints the token works, e.g. `pass show gerrit-cli` or
`op read op://Private/gerrit-cli/token`. It runs with your terminal, so it can ask for a
passphrase, and an error from it stops the command that needed the token. If you do put
`http_token` in the config file, only you may be able to read it: like ssh with a private key,
`gerrit` refuses the file otherwise and says to run `chmod 600` on it (`gerrit config init`
creates it that way).
Give the token an expiration date if you can, and delete it under **HTTP Credentials** when
you no longer use it. `gerrit config show` only ever says whether a token is set.

**If the token command fails**, the command that needed the token stops, and the error says
what ran and where it was set (`gerrit config show` says so too). Run the command yourself
to see why. A keyring or password manager that is locked is the usual cause: keyrings
generally unlock when you log in to the desktop, so over ssh, or after a reboot with no
desktop login, one may be locked and unable to ask for its password, and the command fails
without a word. Unlock it, or use a tool that asks in the terminal, such as `pass` with
gpg-agent. To run one command without the token, over ssh only, set the variable to nothing
in front of it, e.g. `GERRIT_HTTP_TOKEN_COMMAND= gerrit change chain`; delete
`http_token_command` from the config file to stop using it.

### Pager

Like git, `gerrit` shows long output through a pager when it prints to a terminal: `change
list`, `change view`, `change chain`, `project list`, `group list` and `group members` do so
by default. `--pager` pages any command's output and `--no-pager` turns paging off, for one
command. `less` gets `LESS=FRX` unless you set `LESS`, so output that fits on the screen
is printed as usual and keeps its colour. The pager starts with the first output, so an error
before then, such as an unreachable server, shows without one.

| Config file | Environment                  | Default                                                 |
| ----------- | ---------------------------- | ------------------------------------------------------- |
| `pager`     | `GERRIT_PAGER`, then `PAGER` | `less`; run by `sh`, so it can hold options (`less -S`) |

`GERRIT_PAGER` beats the config file, which beats `PAGER`. To turn paging off, set the pager
to `cat` or to nothing:

```yaml
pager: cat
```

## Usage

```sh
gerrit project list --prefix tools/          # projects
gerrit change list --owner self              # your open changes
gerrit change list --reviewer self -A        # changes you review, in every project
gerrit change list --status merged -n 10     # recently merged
gerrit change list -A owner:alice -is:wip    # any Gerrit search operator; Tab completes them
gerrit change view 12345                     # status, votes, files, latest comments
gerrit change chain                          # the stack you're on, and what's built beside it
gerrit change chain --owner self             # ... with only the side branches that have your changes
gerrit group members "Release Team"

gerrit review 12345 -l Code-Review=+2 -m "Nice work"   # vote and comment on the current patch set
gerrit change reviewer add 12345 alice "Release Team"  # add people or groups as reviewers
gerrit change topic 12345 progress-bar                 # or --clear to remove the topic
gerrit change abandon 12345 -m "Superseded by 12399"
gerrit change submit 12345
gerrit change rebase 12345                             # the web UI's Rebase button
gerrit change rebase 12345 --chain                     # ... and every open change it's built on

gerrit push --topic login-fix -r alice --wip   # upload HEAD for review, with Gerrit's push options
gerrit checkout 12345                          # fetch the change into branch change/12345/<patch set>
gerrit change conflicts                        # does the change you're on still merge into its branch?
gerrit open 12345                              # open the change in the browser
```

Every change command is under `gerrit change`; `push`, `checkout`, `review` and `open` also
work at the top level. Every command has examples in `--help`, and the full reference is in
[docs/commands/](docs/commands/gerrit.md) and the man pages.

- **Inside a clone**, `change list` shows that project's changes for the branch you track
  (`-A`, `--project`, `--branch` and `--all-branches` widen it). Without a change number,
  `checkout`, `open` and the `change` commands use the change HEAD belongs to, from the
  `Change-Id` in its commit message.
- **`change list`** shows each change's subject, then its details in the order of the web
  UI's change list: owner and reviewers with their Code-Review votes, repo, branch, size,
  status (Ready, Not ready, WIP, Merged or Abandoned) and the votes on whichever labels the
  server has, positive in green and negative in red (`NO_COLOR` turns colour off). With an
  [HTTP access token](#http-access-token-optional), every submit requirement shows with a
  tick or cross, voted on or not. Scripts should use `--json`.
- **`change view`** follows the web UI's change page: the status in its colours (Merged,
  Abandoned, Merge Conflict, Work in Progress or Active), the change's details with each
  person's Code-Review vote next to their name, every vote by label, then the commit
  message, files and comments. With an [HTTP access token](#http-access-token-optional),
  Submit Requirements and Trigger Votes take the place of the plain votes, and Merge Conflict
  always shows; without one Merge Conflict needs a server that computes mergeability
  (`change.mergeabilityComputationBehavior`, off by default). `change conflicts` checks
  with git instead.
- **Search operators** such as `is:wip` or `owner:alice` work as `change list` arguments, and
  replace what the flags would default to: `status:merged` instead of open changes,
  `project:` instead of the clone's.
- **`push`** goes to the branch you track; otherwise to the branch of the change HEAD is
  built on, then the remote's default branch, saying which. `checkout` won't reset a branch
  you have committed to without `--force`.
- **`change conflicts`** checks whether a change still merges cleanly into its branch, as the
  web UI's "Merge Conflict" label does, following the project's submit settings. It needs a
  clone and git 2.38 or later, leaves your working tree alone, and exits 0 (clean), 1
  (conflicts or needs a rebase) or 2 (couldn't check).
- **`change chain`** draws the stack a change is in as a graph, newest first, down to its
  branch, like `git log --graph`: the changes it is built on, and every open change built on
  it or beside it (including on an older patch set of the merged change at the bottom), each
  branch in a column of its own. Each change shows its subject, its
  number and what the web UI's Relation chain says about it, in its colours: Not current
  (the chain is built on a replaced patch set), Indirect relation, Merge Conflict (it needs
  a rebase before it can be merged), Merged, Abandoned, WIP, Submittable or Active, then its
  owner. `--owner self` (or any account) leaves out the side branches with none of that
  account's changes and greys out the others' changes in the line. `--json` lists the
  `change rebase`s that bring it up to date.
- **`change rebase --chain`** is the web UI's "Rebase all ancestors": name the top change and
  every open change it is built on is rebased too, bottom up. If one conflicts, it says how to
  rebase the chain locally. The changes below the conflict stay rebased; with an
  [HTTP access token](#http-access-token-optional) it's all of them or none.
- **Read commands** take `--json`. **Write commands** take `--dry-run`, which prints the ssh,
  git or curl command instead of running it; `change abandon` and `change submit` ask first
  (`--yes` skips that).

## Shell completion

`gerrit` completes commands, flags, projects, branches, groups, people, change numbers and
search operators. The `.deb` sets it up; otherwise install the script for your shell and open a
new shell:

```sh
# bash (needs the bash-completion package)
mkdir -p ~/.local/share/bash-completion/completions
gerrit completion bash > ~/.local/share/bash-completion/completions/gerrit
ln -s gerrit ~/.local/share/bash-completion/completions/grr

# zsh: at the end of ~/.zshrc, after compinit or oh-my-zsh
echo 'source <(gerrit completion zsh)' >> ~/.zshrc

# fish
gerrit completion fish > ~/.config/fish/completions/gerrit.fish
ln -s gerrit.fish ~/.config/fish/completions/grr.fish
```

Values come from a cache in `~/.cache/gerrit-cli` (or `$GERRIT_CACHE_DIR`), so completion
doesn't wait for the server. `gerrit config init` starts filling it, entries are refreshed in
the background once they're a day old (5 minutes for your changes), and `gerrit cache refresh`
and `gerrit cache clear` manage it by hand. People are the owners and reviewers of the last 180
days' changes, since Gerrit's SSH commands can't list accounts. With many projects, type a few
letters before Tab; `project:` and `--prefix` offer one folder level at a time.

If `grr` or a new command doesn't complete in zsh with oh-my-zsh, its completion cache is
stale: `rm -f "$ZSH_COMPDUMP" "$ZSH_COMPDUMP.zwc"; exec zsh`.

## Development

```sh
scripts/install_git_hooks.sh   # once per clone: refuse pushes to main
scripts/ci.sh                  # everything GitHub Actions runs (needs Docker)
scripts/gerrit_up.sh           # a Gerrit with invented test data on 127.0.0.1 (docker compose)
export GERRIT_CONFIG="$PWD/.gerrit-dev/gerrit-cli-dev/config.yaml"   # point bin/gerrit at it
scripts/gerrit_down.sh         # remove it
```

Contribution rules and every script are in [AGENTS.md](AGENTS.md); the layout is in
[docs/project-structure.md](docs/project-structure.md).

## License

[MIT](LICENSE)
