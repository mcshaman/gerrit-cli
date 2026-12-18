## gerrit

Work with Gerrit code review from the command line

### Synopsis

gerrit wraps Gerrit's SSH commands in friendly subcommands.

It connects with your own ssh setup (keys, agent, ~/.ssh/config), so anything
that works with `ssh -p 29418 <host> gerrit …` works here. Settings come from
flags, then GERRIT_* environment variables, then the config file
(see `gerrit config init`). With an HTTP access token (http_token_command or
http_token in the config file, or GERRIT_HTTP_TOKEN_COMMAND or GERRIT_HTTP_TOKEN)
it also reads the REST API, for what SSH doesn't show.

### Examples

```
  gerrit config init --host review.example.com
  gerrit change list --reviewer self --all-projects
  gerrit change view 12345
  gerrit review 12345 -l Code-Review=+1 -m "Looks good"
  gerrit push --topic login-fix -r alice
```

### Options

```
  -h, --help          help for gerrit
      --host string   Gerrit SSH host or ~/.ssh/config alias (env GERRIT_HOST)
      --no-pager      don't page the output
      --pager         page the output with the pager (env GERRIT_PAGER), even of a command that doesn't by default
      --port int      Gerrit SSH port; 0 leaves it to your ssh config (env GERRIT_PORT) (default 29418)
      --user string   Gerrit user name; empty leaves it to your ssh config (env GERRIT_USER)
```

### SEE ALSO

* [gerrit cache](gerrit_cache.md)	 - Manage the completion cache
* [gerrit change](gerrit_change.md)	 - Find, inspect and update changes
* [gerrit checkout](gerrit_checkout.md)	 - Fetch a change and switch to it in a local branch (gerrit change checkout)
* [gerrit completion](gerrit_completion.md)	 - Print the shell completion script
* [gerrit config](gerrit_config.md)	 - Set up and show connection settings
* [gerrit group](gerrit_group.md)	 - Work with groups of accounts
* [gerrit open](gerrit_open.md)	 - Open a change in the web browser (gerrit change open)
* [gerrit project](gerrit_project.md)	 - Work with projects (repositories)
* [gerrit push](gerrit_push.md)	 - Push the current commit to Gerrit for review (gerrit change push)
* [gerrit review](gerrit_review.md)	 - Vote on and comment on a change's current patch set (gerrit change review)
* [gerrit version](gerrit_version.md)	 - Print the CLI version and the Gerrit server's version

