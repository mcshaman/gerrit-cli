# AGENTS.md

Instructions for AI coding agents (and humans) working in this repository. Read
[README.md](README.md) for what the tool does and [docs/project-structure.md](docs/project-structure.md)
for where things live.

## Project in one paragraph

`gerrit` is a Go command-line tool that wraps Gerrit's SSH interface
(`ssh -p 29418 <host> gerrit <command>`) in friendly subcommands, with shell completion for
projects, accounts, branches and changes. It talks to Gerrit by running the system `ssh`
binary, so users' keys, agent and `~/.ssh/config` work unchanged. It supports Linux only and
is released as a single static binary. The repository is **public**.

## Rules

### Definition of done

A change is done when all of these hold:

1. `scripts/ci.sh` passes (lint, vulnerability audit, tests, release build).
2. New behaviour has tests: every command gets tests against `gerrittest.Fake`, and output
   that users see is covered by golden files once there is formatted output.
3. Docs are checked and updated per the rules below.
4. The work is committed on a branch, never on `main`, with messages that follow the rules below.
5. For a code change, verification steps are written up (next section).

### Verification steps for code changes

The maintainer checks every commit before pushing it. When a change that touches code is
complete, hand over a **How to verify** section that lets them confirm it works without
reading the diff:

- **Automated:** `scripts/ci.sh` (everything the GitHub Actions workflow runs), plus any narrower
  command that exercises the change, e.g. `go test -run TestVersion ./internal/cli/`.
- **By hand:** exact commands to run with `bin/gerrit` after `scripts/build.sh`, and what each should
  print or do. Cover the new behaviour and at least one error or edge case.
  - Read-only commands may run against the maintainer's server (`--host <your-gerrit-host>`).
  - Write commands are shown with `--dry-run`, or against a local Docker Gerrit, never
    against the real server.
- **What changed for users:** new or changed commands, flags, env vars, output or files, in a
  sentence or two.
- **What wasn't verified**, if anything, and why.

Give the section in the hand-off message only. Commit messages describe what changed and
never carry verification steps.

### Code

- Commands in `internal/cli/` stay thin: parse flags, call into another `internal/` package,
  print the result. Logic lives in packages that can be tested without Cobra.
- Commands talk to Gerrit only through the `gerrit.Client` interface. Only
  `internal/sshexec` knows about ssh. Never build a remote command string by hand; pass
  separate arguments and let `sshexec.Quote` quote them.
- Commands run git only through the `gitrepo.Git` interface (`gittest.Fake` in tests), with
  values after `--` or as option values so they can't become options.
- No global mutable state. Pass dependencies in (`cli.Deps`) so tests can replace them.
- Wrap errors with what was being attempted (`fmt.Errorf("get server version: %w", err)`).
  User-facing errors say what to do next.
- Flag defaults never come from the environment or the machine (help text and generated docs
  must be identical everywhere); environment variables are applied in `PersistentPreRunE`.
- Every command has `--help` examples (`Example`), using only flags it has;
  `TestEveryCommandHasExamples` checks both.
- Every read command gets `--json`.
- Write commands (review, submit, abandon…) get `--dry-run`, which prints the SSH command
  instead of running it.

### Testing

- `scripts/test.sh` runs `go test -race` and fails under 80% statement coverage of `internal/`
  (excluding `internal/tools/`).
- Unit tests use `gerrittest.Fake`, which fails on any command it wasn't scripted for, so a
  test notices when a command runs something it shouldn't.
- Tests never contact a real Gerrit server. Integration tests (`internal/itest/`, build tag
  `integration`) run only through `scripts/itest.sh`, which starts a throwaway Docker Gerrit
  seeded with invented data. Every command, and every write command, gets one there.
- To try things by hand, `scripts/gerrit_up.sh` runs a dev Gerrit (docker compose) on
  127.0.0.1 and copies `testing/gerrit/config.yaml` for it; setting `GERRIT_CONFIG` to the
  copy (the script prints the path) points `gerrit` at it, and `scripts/gerrit_down.sh` removes it.
- Test data for both is invented and lives in `testing/seed/gerrit.seed`, one REST request per
  line; add what a new test needs there.
- The Gerrit replies that `internal/cli`'s golden tests replay are recorded from the Docker
  Gerrit into `internal/cli/testdata/gerrit/` by `scripts/record_fixtures.sh`, never written by
  hand or taken from a real server. To change one, change the seed, re-record, run
  `go test ./internal/cli/ -update` and check the golden diffs. Hand-write a reply only for a
  case the Docker Gerrit can't produce (an error, a vote from several people), and say so.

### Safety and privacy (non-negotiable)

- **Never run a write command against a real Gerrit server.** That includes `gerrit review`,
  `set-reviewers`, `set-topic`, `create-*`, `delete-*`, `git push` to it, and this CLI's own
  write commands (`review`, `submit`, `abandon`, `push`, …). Use `--dry-run`,
  `gerrittest.Fake`, `gittest.Fake`, or the Docker Gerrit.
  Read-only commands (`version`, `ls-projects`, `query`, …) against the maintainer's server
  are fine when they help.
- This repo is public. Never commit anything taken from a real Gerrit server: names, email
  addresses, account IDs, project or group names, hostnames, change contents. Fixtures are
  invented or recorded from the Docker Gerrit. Examples use `review.example.com`.
- Never commit secrets, and never ask the user to paste credentials into the conversation.

### Documentation must stay current

- After any major change (new command or flag, changed config key or env var, changed output
  format, changed script, changed folder layout), re-read `README.md` and every
  file in `docs/` and fix anything that is now inaccurate.
- Documentation updates go in the **same commit** as the change they describe.
- When something marked _(planned)_ is implemented, remove the marker.
- Keep the project-structure trees in `README.md` and `docs/project-structure.md` in sync with
  the real layout: adding, moving or deleting any file means updating them.
- `docs/commands/` is generated from the Cobra commands. After changing any command, flag or
  help text, run `scripts/docs.sh` and commit the result.
- Before finishing a task, state explicitly whether docs were checked and what (if anything)
  was updated.

### Commit messages

Use [Conventional Commits](https://www.conventionalcommits.org/):

```
<type>(<optional scope>): <imperative summary, lower case, no trailing period>

<optional body: what changed, as short bullet points, wrapped at 72 chars>

<optional footer: BREAKING CHANGE: ..., Refs: #123>
```

- **Types:** `feat`, `fix`, `docs`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `style`.
- **Scopes** (use when it helps): `cli`, `ssh`, `completion`, `cache`, `config`, `output`,
  `git`, `release`, `deps`, `docs`.
- Subject line ≤ 72 characters, imperative mood ("add", not "added"/"adds").
- Keep the body short: a few `- ` bullets saying what changed (and why, when it isn't
  obvious). No verification steps, test output or file-by-file lists.
- One logical change per commit; don't mix refactors with features.
- No `Change-Id` trailers and no AI attribution lines.
- Examples:
  - `feat(completion): complete owner names from the account cache`
  - `fix(ssh): report a missing key instead of hanging`
  - `docs: add completion setup for fish`
- Release notes are generated from these messages (`scripts/release_notes.sh`, git-cliff), so a
  subject is what a reader of the release notes sees. `test`, `ci`, `chore` and `style`
  commits are left out of them.

### Branches and pull requests

- Only commit when asked, and only locally: never push. The maintainer pushes and opens pull
  requests.
- Never commit or push directly to `main`: one branch per piece of work (e.g.
  `change-list-command`), merged by pull request once CI is green, using a merge commit or rebase
  (never squash, which would lose the individual commit subjects the release notes are built from).
- GitHub can't enforce this on the free plan, so the `pre-push` hook (`scripts/install_git_hooks.sh`) refuses
  pushes to `main`. Never bypass it with `--no-verify` unless the user explicitly asks.

### Releases

Versions follow [Semantic Versioning](https://semver.org), tagged `vX.Y.Z`; before 1.0.0 a
minor version may break things. To release, on an up-to-date `main`:
`git tag -a vX.Y.Z -m vX.Y.Z` and `git push origin vX.Y.Z`. There is no changelog file: each
version's notes are on its GitHub Release.

The tag runs `.github/workflows/release.yml`: it checks the tag is on `main`, runs lint, audit
and tests, and publishes a GitHub Release with the archives and notes from
`scripts/release_notes.sh`. Tags are created and pushed by the maintainer only.

## Scripts

Every task has a bash script in `scripts/` (`#!/bin/bash`, `set -eufo pipefail`, runs from
any directory). There is no Makefile.

| Script                            | What it does                                                        |
| --------------------------------- | ------------------------------------------------------------------- |
| `scripts/install_git_hooks.sh`    | Use the repo's pre-push hook (run once per clone)                   |
| `scripts/ci.sh`                   | Everything the GitHub Actions workflow runs, in order (Docker)      |
| `scripts/lint.sh`                 | Formatting, golangci-lint, tidy go.mod, shellcheck                  |
| `scripts/lint_fix.sh`             | Format code, apply lint fixes, tidy go.mod, then lint               |
| `scripts/audit.sh`                | govulncheck                                                         |
| `scripts/test.sh`                 | Tests with the race detector and the 80% coverage gate              |
| `scripts/itest.sh`                | Integration tests against a throwaway Docker Gerrit                 |
| `scripts/itest_latest.sh`         | Integration and golden tests on the newest Gerrit image (nightly)   |
| `scripts/gerrit_up.sh`            | Start a dev Gerrit (docker compose) with test data                  |
| `scripts/gerrit_down.sh`          | Remove the dev Gerrit and its data                                  |
| `scripts/gerrit_seed.sh`          | Load `testing/seed/gerrit.seed` into a local Gerrit                 |
| `scripts/record_fixtures.sh`      | Record the Gerrit replies unit tests replay, from a Docker Gerrit   |
| `scripts/build.sh`                | Build `bin/gerrit`                                                  |
| `scripts/docs.sh`                 | Regenerate `docs/commands/`                                         |
| `scripts/release_files.sh`        | Generate the man pages and completion scripts into `build/`         |
| `scripts/snapshot.sh`             | Release archives and `.deb` packages into `dist/` (Docker)          |
| `scripts/release_notes.sh vX.Y.Z` | Print one version's release notes (Docker)                          |

New scripts follow the same style: `#!/bin/bash`, `set -eufo pipefail`, `cd` to the project
directory first, tabs for indentation, `local` variables in functions, and a header comment
saying what the script does and how to call it.
