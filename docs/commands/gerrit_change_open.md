## gerrit change open

Open a change in the web browser

### Synopsis

Opens the change in the web browser; without one, the change HEAD belongs to.

```
gerrit change open [<number|Change-Id>] [flags]
```

### Examples

```
  gerrit change open
  gerrit change open 12345
  gerrit change open 12345 --print
```

### Options

```
  -h, --help    help for open
      --print   print the address instead of opening it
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

