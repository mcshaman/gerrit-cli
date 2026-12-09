# gerrit-cli

`gerrit` is a command-line tool for [Gerrit Code Review](https://www.gerritcodereview.com/). It
wraps Gerrit's SSH commands (`ssh -p 29418 <host> gerrit …`) in friendly subcommands, with tab
completion for projects, people, branches and changes.

It connects with your own ssh setup (keys, agent, `~/.ssh/config`), so if you can push to
Gerrit over ssh, `gerrit` works with no extra credentials. Linux only.

> **Status:** early development. Read-only commands (projects, changes, groups), reviewing
> (votes, comments, reviewers, topics, abandon, restore, submit), pushing and checking out
> changes, merge-conflict checks, rebasing, relation chains and shell completion work.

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

That installs `gerrit` in `/usr/bin` with its man pages (`man gerrit`, `man gerrit-change-list`)
and shell completion for bash, zsh and fish; open a new shell to use it. It also installs
`grr`, a short name for `gerrit`: `grr change list` is `gerrit change list`, with the same
completion. To upgrade, run the same commands again.

On other Linux systems, take the binary and man pages from the `.tar.gz` archive instead and
set up [shell completion](#shell-completion) yourself (the archive's `completions/` folder has
the scripts):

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

Or build it with Go 1.27 or later (`ln -s gerrit ~/go/bin/grr` adds the short name):

```sh
go install github.com/mcshaman/gerrit-cli/cmd/gerrit@latest
```

Only keep one: a copy in `~/.local/bin` or `~/go/bin` usually comes before `/usr/bin` on your
`PATH` and hides the package's.

### Uninstall

```sh
sudo apt remove gerrit-cli
```

For the archive, delete `~/.local/bin/gerrit` and `~/.local/bin/grr`,
`~/.local/share/man/man1/gerrit*.1` and the completion setup; for `go install`,
`~/go/bin/gerrit` and `~/go/bin/grr`. Your settings and the completion cache
stay in your home folder either way; to start completely afresh, also run
`rm -rf ~/.config/gerrit-cli ~/.cache/gerrit-cli`.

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

Each setting can also come from an environment variable or a flag. Flags beat environment
variables, which beat the config file. `gerrit config show` prints the settings in use and
where each one came from.

| Flag     | Environment          | Default                                                                    |
| -------- | -------------------- | -------------------------------------------------------------------------- |
| `--host` | `GERRIT_HOST`        | none (required to reach a server); a `~/.ssh/config` alias works           |
| `--port` | `GERRIT_PORT`        | `29418`; `0` leaves it to your ssh config                                  |
| `--user` | `GERRIT_USER`        | your ssh config                                                            |
| —        | `GERRIT_SSH_COMMAND` | `ssh`; run by `sh`, so it can hold options (`ssh -F ~/.ssh/gerrit_config`) |

`gerrit` runs ssh with `BatchMode=yes`, so it never prompts: keys need to be in your ssh agent
or have no passphrase, and the server's host key must already be known.

When ssh fails for a common reason (key not accepted, unknown or changed host key, host not
found, wrong port), `gerrit` says what went wrong and what to do, followed by ssh's own message.

## Usage

```sh
gerrit project list --prefix tools/          # projects
gerrit change list --owner self              # your open changes
gerrit change list --reviewer self -A        # changes you review, in every project
gerrit change list --status merged -n 10     # recently merged
gerrit change list -A owner:alice -is:wip    # any Gerrit search operator; Tab completes them
gerrit change view 12345                     # status, votes, files, latest comments
gerrit change chain                          # the stack you're on, and which changes need a rebase
gerrit group list --member alice             # groups alice belongs to
gerrit group members "Release Team"

gerrit review 12345 -l Code-Review=+2 -m "Nice work"   # vote and comment on the current patch set
gerrit change reviewer add 12345 alice "Release Team"  # add people or groups as reviewers
gerrit change topic 12345 progress-bar                 # or --clear to remove the topic
gerrit change abandon 12345 -m "Superseded by 12399"
gerrit change restore 12345
gerrit change submit 12345
gerrit change rebase 12345                             # rebase on the server, like the web UI's Rebase button

gerrit push                                    # upload HEAD for review (to the branch you track, see below)
gerrit push --topic login-fix -r alice --wip   # with Gerrit's push options
gerrit checkout 12345                          # fetch the change into branch change/12345/<patch set>
gerrit checkout                                # the latest patch set of the change you're on
gerrit change conflicts                        # does the change you're on still merge into its branch?
gerrit open 12345                              # open the change in the browser (--print: just the address)
```

Everything you do to a change is under `gerrit change` (see `gerrit change --help`). The ones
used most, `push`, `checkout`, `review` and `open`, also work without `change`: `gerrit push`
is `gerrit change push`, and so on. `gerrit reviewer` moved to `gerrit change reviewer`; the
old name still works for now, with a note, and will be removed.

Inside a git repository cloned from the configured server, `change list` shows only that
project's changes, for the branch your current branch tracks; pass `--project`, `--branch`,
`--all-branches` or `--all-projects` (`-A`) to change that. `push` uses the same branch by
default, and a branch made by `checkout` tracks the change's branch, so pushing from it
uploads a new patch set. When the current branch doesn't track one (a local branch, or a
detached HEAD), `push` takes the branch of the change HEAD, or a commit under it, belongs to,
and failing that the remote's default branch, and says which it chose; `--branch` overrides it. `checkout` won't reset a branch you have committed to unless you
pass `--force`. Without a change number, `checkout`, `change view`, `change chain`,
`change conflicts`, `change rebase` and `open` use the change HEAD belongs to, found by the `Change-Id` line in its
commit message; `checkout` then fetches its latest patch set, or says you already have it.

Any of Gerrit's search operators works as an argument to `change list`, and Tab completes
them and their values (`is:<Tab>`, `owner:<Tab>`, `project:<Tab>`):
`gerrit change list -A owner:alice -is:wip`. An operator replaces what the matching flag would
have defaulted to: `status:merged` or `is:closed` instead of only open changes, `project:` or
`branch:` instead of the current repository's, `limit:` instead of 25. The flags remain as
shortcuts for the common filters.

`change conflicts` tells you whether a change still merges cleanly into its branch, as the web
UI's "Merge Conflict" label does. Gerrit's SSH commands don't report that, so it fetches the
branch and the patch set into the clone you're in and merges them in memory with git (2.38 or
later), leaving your working tree and branches alone. It follows the project's submit
settings from `refs/meta/config`: on a branch that only takes fast-forwards, a change that
isn't on top needs a rebase even without conflicts, and with content merges off, a file
changed on both sides conflicts. Settings it can't read take Gerrit's defaults, and it says
so. On a conflict it lists the files and the steps to rebase locally, and exits 1; it exits 0 when the change merges cleanly and 2 when it
couldn't check. `change rebase` is the web UI's Rebase button: it only works without
conflicts, and otherwise points you to `change conflicts`.

`change chain` shows the stack of changes built on each other that a change belongs to, newest
first, like the web UI's "Relation chain". A change built on a patch set its parent has since
replaced ("Not current" in the web UI) is marked as needing a rebase, and the `change rebase`
commands that bring the stack up to date are listed in order; it then exits 1. `change view`
shows the change a change depends on, and those that need it.

Every read command takes `--json` for scripting, e.g.
`gerrit project list --json | jq -r '.[].name'`.

Every write command takes `--dry-run`, which looks the change up but only prints the ssh
(or, for `push` and `checkout`, git) command it would run. `change abandon` and `change submit` ask before they act; `--yes` (`-y`)
skips the question, and they refuse to run without it when there is no terminal to ask in.
`review` checks afterwards that each vote landed, because Gerrit quietly skips a label the
change doesn't have.

Every command has examples in `gerrit <command> --help`. Full reference:
[docs/commands/gerrit.md](docs/commands/gerrit.md), or the man pages.

## Shell completion

`gerrit` completes commands and flags, and also project, branch and group names, people
(`--owner`, `--reviewer`, `--member`) and the numbers of your open changes. The `.deb`
package sets it up for bash, zsh and fish. Otherwise install the script for your shell, then
open a new shell:

```sh
# bash (needs the bash-completion package)
mkdir -p ~/.local/share/bash-completion/completions
gerrit completion bash > ~/.local/share/bash-completion/completions/gerrit

# zsh: load it from the end of ~/.zshrc, after compinit or oh-my-zsh
echo 'source <(gerrit completion zsh)' >> ~/.zshrc

# fish
gerrit completion fish > ~/.config/fish/completions/gerrit.fish
```

The scripts complete `grr` too. zsh needs nothing more; bash and fish look completions up by
the name you type, so if you use `grr` there, link the file under that name as well:
`ln -s gerrit ~/.local/share/bash-completion/completions/grr` (bash) or
`ln -s gerrit.fish ~/.config/fish/completions/grr.fish` (fish).

With hundreds of projects, type the first few letters before pressing Tab: the shell then
completes straight away instead of offering to list everything. Press Tab again to pick from
the list with the arrow keys (zsh with oh-my-zsh, or `zstyle ':completion:*' menu select`).
`project list --prefix` offers project names one folder at a time (`tools/`, then what's in it).

Values come from a cache in `~/.cache/gerrit-cli` (or `$GERRIT_CACHE_DIR`), so completion
doesn't wait for the server. `gerrit config init` starts filling it in the background, and
`gerrit cache refresh` fills it by hand. After that, entries older than a day (5 minutes for
your changes) are refreshed in the background as you complete. Inside a clone, the project's
branches are fetched ahead of time too. People are the owners and reviewers of changes from
the last 180 days, because Gerrit's SSH commands can't list accounts. Branches are read with
`git ls-remote`. `gerrit cache clear` deletes the cache.

Anything not in the cache yet (another project's branches, say) takes a moment to fetch the
first time. In zsh with oh-my-zsh, set `COMPLETION_WAITING_DOTS="true"` in `~/.zshrc` (before
oh-my-zsh is loaded) to see a `…` while any completion works.

## Development

```sh
scripts/install_git_hooks.sh   # once per clone: refuse pushes to main
scripts/ci.sh                  # everything GitHub Actions runs (needs Docker)
scripts/lint.sh                # or one step: lint.sh, lint_fix.sh, audit.sh, test.sh, build.sh
scripts/itest.sh               # integration tests against a throwaway Gerrit in Docker
scripts/itest_latest.sh        # the same, plus golden tests, on the newest Gerrit image
scripts/snapshot.sh            # release archives and .deb packages into dist/, to try out
```

To try commands, including write commands, against a Gerrit of your own:

```sh
scripts/gerrit_up.sh     # Gerrit 3.14 (docker compose) on 127.0.0.1, with test data
export GERRIT_CONFIG="$PWD/.gerrit-dev/gerrit-cli-dev/config.yaml"   # point gerrit at it
bin/gerrit change list --all-projects
scripts/gerrit_down.sh   # remove it and its data
```

The test data is invented: one API request per line in `testing/seed/gerrit.seed`, applied by
`scripts/gerrit_seed.sh`. The Gerrit replies the unit tests replay are recorded from that
Gerrit with `scripts/record_fixtures.sh`.

The Gerrit image is pinned in `docker/docker-compose.yml` and `testing/gerrit-seed.yml`. CI
runs `scripts/itest_latest.sh` nightly, so a new Gerrit release that changes what `gerrit`
shows fails there. To move to it, change the pinned version in both files, re-record and run
`go test ./internal/cli/ -update`.

Needs Go, bash, `shellcheck`, and Docker with Compose for `scripts/itest*.sh`, the
`scripts/gerrit_*.sh` scripts, `scripts/snapshot.sh` and `scripts/release_notes.sh`.
Contribution rules (code, tests, docs, commit messages) are in [AGENTS.md](AGENTS.md).

```
gerrit-cli/
├── cmd/gerrit/                  # Entry point
├── internal/
│   ├── cache/                   # Completion cache on disk
│   ├── cli/                     # Cobra commands
│   ├── completion/              # Completion values: what to fetch, when to refresh
│   ├── config/                  # Config file
│   ├── gerrit/                  # Gerrit commands and their results, plus a test fake
│   ├── gitrepo/                 # The current git repo: its Gerrit project, push, checkout, conflicts
│   ├── itest/                   # Integration tests (scripts/itest.sh)
│   ├── output/                  # Tables and JSON
│   └── sshexec/                 # Client that runs the system ssh binary
├── docker/                      # Compose file for the development and test Gerrit
├── docs/
│   ├── commands/                # Generated command reference
│   └── project-structure.md     # Full annotated layout
├── scripts/                     # Lint, test, build and release scripts; git hook checks
├── testing/                     # Dev Gerrit config templates, seed service and test data
└── AGENTS.md                    # Rules for contributors and coding agents
```

## License

[MIT](LICENSE)
