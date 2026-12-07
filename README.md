# gerrit-cli

`gerrit` is a command-line tool for [Gerrit Code Review](https://www.gerritcodereview.com/). It
wraps Gerrit's SSH commands (`ssh -p 29418 <host> gerrit …`) in friendly subcommands, with tab
completion for projects, people, branches and changes.

It connects with your own ssh setup (keys, agent, `~/.ssh/config`), so if you can push to
Gerrit over ssh, `gerrit` works with no extra credentials. Linux only.

> **Status:** early development. Only `gerrit version` exists so far. Listing and viewing
> changes, completion, reviewing and pushing are planned.

## Install

Requires Go 1.27 or later:

```sh
go install github.com/mcshaman/gerrit-cli/cmd/gerrit@latest
```

Prebuilt Linux binaries will be published on GitHub Releases from v0.1.0.

## Usage

```sh
gerrit version --host review.example.com
```

Connection settings, as flags or environment variables (flags win):

| Flag     | Environment   | Default                         |
| -------- | ------------- | ------------------------------- |
| `--host` | `GERRIT_HOST` | none (required to reach a server); a `~/.ssh/config` alias works |
| `--port` | `GERRIT_PORT` | `29418`; `0` leaves it to your ssh config |
| `--user` | `GERRIT_USER` | your ssh config                 |

`gerrit` runs ssh with `BatchMode=yes`, so it never prompts: keys need to be in your ssh agent
or have no passphrase, and the server's host key must already be known.

Full reference: [docs/commands/gerrit.md](docs/commands/gerrit.md).

## Development

```sh
scripts/install_git_hooks.sh   # once per clone: refuse pushes to main
scripts/ci.sh                  # everything GitHub Actions runs (needs Docker)
scripts/lint.sh                # or one step: lint.sh, lint_fix.sh, audit.sh, test.sh, build.sh
```

Needs Go, bash, `shellcheck`, and Docker for `scripts/snapshot.sh` and `scripts/changelog.sh`. Contribution
rules (code, tests, docs, commit messages) are in [AGENTS.md](AGENTS.md).

```
gerrit-cli/
├── cmd/gerrit/                  # Entry point
├── internal/
│   ├── cli/                     # Cobra commands
│   ├── gerrit/                  # Client interface commands use, plus a test fake
│   └── sshexec/                 # Client that runs the system ssh binary
├── docs/
│   ├── commands/                # Generated command reference
│   └── project-structure.md     # Full annotated layout
├── scripts/                     # Lint, test, build and release scripts; git hook checks
└── AGENTS.md                    # Rules for contributors and coding agents
```

## License

[MIT](LICENSE)
