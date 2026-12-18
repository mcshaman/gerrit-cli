## gerrit change reviewer add

Add people or groups as reviewers of a change

```
gerrit change reviewer add <number|Change-Id> <reviewer>... [flags]
```

### Examples

```
  gerrit change reviewer add 12345 alice bob@example.com
  gerrit change reviewer add 12345 "Release Team" --dry-run
```

### Options

```
      --dry-run   print the ssh command instead of running it
  -h, --help      help for add
```

### Options inherited from parent commands

```
      --host string   Gerrit SSH host or ~/.ssh/config alias (env GERRIT_HOST)
      --no-pager      don't page the output
      --pager         page the output with the pager (env GERRIT_PAGER), even of a command that doesn't by default
      --port int      Gerrit SSH port; 0 leaves it to your ssh config (env GERRIT_PORT) (default 29418)
      --user string   Gerrit user name; empty leaves it to your ssh config (env GERRIT_USER)
```

### SEE ALSO

* [gerrit change reviewer](gerrit_change_reviewer.md)	 - Add or remove a change's reviewers

