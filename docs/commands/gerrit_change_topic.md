## gerrit change topic

Set or remove a change's topic

```
gerrit change topic <number|Change-Id> [topic] [flags]
```

### Examples

```
  gerrit change topic 12345 progress-bar
  gerrit change topic 12345 --clear
```

### Options

```
      --clear     remove the topic
      --dry-run   print the ssh command instead of running it
  -h, --help      help for topic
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

