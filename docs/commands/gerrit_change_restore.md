## gerrit change restore

Restore an abandoned change

```
gerrit change restore <number|Change-Id> [flags]
```

### Examples

```
  gerrit change restore 12345
  gerrit change restore 12345 -m "Still needed after all" --dry-run
```

### Options

```
      --dry-run          print the ssh command instead of running it
  -h, --help             help for restore
  -m, --message string   comment to post on the change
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

* [gerrit change](gerrit_change.md)	 - Find, inspect and update changes

