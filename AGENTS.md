# AGENTS.md

Rules for AI coding agents and humans working in this repository. [README.md](README.md) says
what the tool does; [docs/project-structure.md](docs/project-structure.md) says where things
live. The repository is **public**.

## Definition of done

1. `scripts/ci.sh` passes (lint, vulnerability audit, tests, release build).
2. New behaviour has tests: every command against `gerrittest.Fake`, and output users see in
   golden files.
3. Docs are checked and updated (below).
4. The work is committed on a branch, never `main`, following the commit rules.
5. For a code change, the hand-off includes **How to verify** (next section).

### How to verify

The maintainer checks every commit before pushing it. Hand over, in the message only (never in
the commit):

- **Automated:** `scripts/ci.sh`, plus a narrower command that exercises the change, e.g.
  `go test -run TestVersion ./internal/cli/`.
- **By hand:** exact `bin/gerrit` commands (after `scripts/build.sh`) and what each should print,
  covering the new behaviour and at least one error or edge case. Read-only commands may use the
  maintainer's server (`--host <your-gerrit-host>`); write commands use `--dry-run` or a local
  Docker Gerrit.
- **What changed for users:** commands, flags, env vars, output or files, in a sentence or two.
- **What wasn't verified**, and why.

## Code

- Commands in `internal/cli/` stay thin: parse flags, call another `internal/` package, print.
  Logic lives where it can be tested without Cobra.
- Gerrit is reached only through `gerrit.Client` and, for what SSH doesn't show,
  `gerrit.REST`; only `internal/sshexec` knows about ssh and only `internal/gerritrest` about
  HTTP. Pass separate arguments and let `sshexec.Quote` quote them; never build a command
  string.
- SSH is the baseline and REST an optional extra, used only when the user has set an HTTP
  access token. A feature only the REST API supports degrades gracefully without one: the
  command works over SSH alone and shows the best SSH-only layout, never an empty section or
  a note about the missing token (e.g. `change view` lists every vote by label in place of
  Submit Requirements and Trigger Votes). With a token set, a failing REST request is an
  error, not a silent fallback. Test both layouts, and say in the command's help what the
  token adds. The README's "HTTP access token" section stays generic: it lists no features.
- Every config file key has a `GERRIT_*` environment variable, and the README lists both.
  Secrets never have flags (they'd end up in shell history) and are never printed:
  `config show` says only whether one is set.
- git runs only through `gitrepo.Git` (`gittest.Fake` in tests), with values after `--` or as
  option values so they can't become options.
- No global mutable state: dependencies come in through `cli.Deps`.
- Wrap errors with what was being attempted (`fmt.Errorf("get server version: %w", err)`).
  User-facing errors say what to do next.
- Flag defaults never come from the environment or the machine, so help and generated docs
  are the same everywhere; environment variables are applied in `PersistentPreRunE`.
- Every command has `--help` examples using only flags it has (`TestEveryCommandHasExamples`).
- Every read command gets `--json`; every write command gets `--dry-run`, which prints the
  command instead of running it.

## Testing

- `scripts/test.sh` runs `go test -race` and fails under 80% statement coverage of `internal/`
  (excluding `internal/tools/`).
- Unit tests use `gerrittest.Fake`, which fails on any command it wasn't scripted for.
- Tests never contact a real Gerrit. Integration tests (`internal/itest/`, build tag
  `integration`) run only through `scripts/itest.sh`, against a throwaway Docker Gerrit. Every
  command, and every write command, gets one.
- Test data is invented and lives in `testing/seed/gerrit.seed`, one REST request per line.
- The Gerrit replies the golden tests replay (`internal/cli/testdata/gerrit/`) are recorded by
  `scripts/record_fixtures.sh`, never hand-written or taken from a real server. To change one:
  change the seed, re-record, run `go test ./internal/cli/ -update` and check the golden diffs.
  Hand-write a reply only for what the Docker Gerrit can't produce, and say so.
- The Gerrit image pinned in `docker/docker-compose.yml` and `testing/gerrit-seed.yml` is the
  oldest Gerrit we support: tests, fixtures and CI run on it. `scripts/itest_latest.sh` runs
  nightly on the newest image, so a newer Gerrit that behaves differently shows up as a failure.
- Where a newer Gerrit's output rightly differs, its golden file sits beside the pinned one as
  `<name>.gerrit-<X.Y>.golden` and applies to X.Y and newer (`internal/golden`).
  `scripts/itest_latest.sh --update [image]` writes them; review them before committing.
- Code that exists only for a supported Gerrit older than some version carries a comment
  starting `compat: Gerrit < X.Y` (e.g. `// compat: Gerrit < 3.15 counts ...`), saying what
  the old version does differently.
- To drop support for old versions, move both pins up, re-record, run
  `go test ./internal/cli/ -update` and check the golden diffs. Delete the
  `*.gerrit-<X.Y>.golden` files for versions up to the new pin. Then
  `grep -rn 'compat: Gerrit < '` and, for every version up to the new pin, remove the old path
  and keep only the new one.

## Safety and privacy (non-negotiable)

- **Never run a write command against a real Gerrit server**: `gerrit review`, `set-reviewers`,
  `set-topic`, `create-*`, `delete-*`, `git push` to it, or this CLI's own write commands
  (`review`, `submit`, `abandon`, `push`, …). Use `--dry-run`, the fakes or the Docker Gerrit.
  Read-only commands against the maintainer's server are fine.
- Never commit anything taken from a real Gerrit server: names, email addresses, account IDs,
  project or group names, hostnames, change contents. Examples use `review.example.com`.
- Never commit secrets, and never ask the user to paste credentials into the conversation.

## Documentation

- After any change users or contributors would notice (command, flag, config key, env var,
  output, script, folder layout), re-read `README.md` and `docs/` and fix what is now wrong, in
  the **same commit**.
- Keep `docs/project-structure.md` in step with the packages and the files it lists.
- `docs/commands/` is generated: after changing any command, flag or help text, run
  `scripts/docs.sh` and commit the result.
- The hand-off says which docs were checked and what changed.

## Commits

[Conventional Commits](https://www.conventionalcommits.org/):

```
<type>(<optional scope>): <imperative summary, lower case, no trailing period>

<optional body: a few "- " bullets on what changed (and why, if not obvious), wrapped at 72>

<optional footer: BREAKING CHANGE: ..., Refs: #123>
```

- **Types:** `feat`, `fix`, `docs`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `style`.
- **Scopes**, when they help: `cli`, `ssh`, `completion`, `cache`, `config`, `output`, `git`,
  `release`, `deps`, `docs`.
- Subject at most 72 characters, imperative ("add", not "added").
- No verification steps, test output or file lists in the body. One logical change per commit.
- No `Change-Id` trailers and no AI attribution lines.
- Release notes are built from the subjects (`scripts/release_notes.sh`, git-cliff), leaving
  out `test`, `ci`, `chore` and `style`. Example: `fix(ssh): report a missing key instead of
  hanging`.

## Branches and releases

- Only commit when asked, and only locally: the maintainer pushes and opens pull requests.
- Never commit or push to `main`. One branch per piece of work, merged by pull request with a
  merge commit or rebase, never squash (it loses the subjects the release notes need). The
  `pre-push` hook refuses pushes to `main`; never bypass it with `--no-verify` unless asked.
- Versions are [SemVer](https://semver.org) tags `vX.Y.Z` (before 1.0.0 a minor version may
  break things), created and pushed by the maintainer only, on an up-to-date `main`:
  `git tag -a vX.Y.Z -m vX.Y.Z && git push origin vX.Y.Z`. The tag runs
  `.github/workflows/release.yml`, which checks it is on `main`, tests, and publishes a GitHub
  Release with its notes; there is no changelog file.

## Scripts

Every task has a script in `scripts/`; there is no Makefile. Scripts start with `#!/bin/bash`
and `set -eufo pipefail`, `cd` to the project first, use tabs and `local` variables, and begin
with a comment saying what they do and how to call them.

| Script                            | What it does                                                      |
| --------------------------------- | ----------------------------------------------------------------- |
| `scripts/install_git_hooks.sh`    | Use the repo's pre-push hook (once per clone)                     |
| `scripts/ci.sh`                   | Everything the GitHub Actions workflow runs, in order (Docker)    |
| `scripts/lint.sh`                 | Formatting, golangci-lint, tidy go.mod, shellcheck                |
| `scripts/lint_fix.sh`             | Format code and apply lint fixes, then lint                       |
| `scripts/audit.sh`                | govulncheck                                                       |
| `scripts/test.sh`                 | Tests with the race detector and the 80% coverage gate            |
| `scripts/itest.sh`                | Integration tests against a throwaway Docker Gerrit               |
| `scripts/itest_latest.sh`         | Integration and golden tests on the newest Gerrit image (nightly) |
| `scripts/gerrit_up.sh`            | Start a dev Gerrit with test data; prints its `GERRIT_CONFIG`     |
| `scripts/gerrit_down.sh`          | Remove the dev Gerrit and its data                                |
| `scripts/gerrit_seed.sh`          | Load `testing/seed/gerrit.seed` into a local Gerrit               |
| `scripts/record_fixtures.sh`      | Record the Gerrit replies unit tests replay                       |
| `scripts/build.sh`                | Build `bin/gerrit`                                                |
| `scripts/docs.sh`                 | Regenerate `docs/commands/`                                       |
| `scripts/release_files.sh`        | Man pages and completion scripts into `build/`                    |
| `scripts/snapshot.sh`             | Release archives and `.deb` packages into `dist/` (Docker)        |
| `scripts/release_notes.sh vX.Y.Z` | One version's release notes (Docker)                              |
| `scripts/check_push_target.sh`    | Used by the pre-push hook: refuse pushes to `main`                |
