## gerrit change chain

Show the stack of changes a change belongs to, and which need a rebase

### Synopsis

Shows the relation chain a change belongs to, newest first, as the web UI does:
the open changes built on it, and the ones it is built on down to the branch.
A change built on a patch set its parent has since replaced ("Not current" in
the web UI), or on an abandoned change, is marked as needing a rebase, and the
rebases that bring the chain up to date are listed in order.

Without a change, it uses the one HEAD belongs to (the Change-Id in its commit
message).

Exit status: 0 when the chain is up to date, 1 when a change needs a rebase,
2 when the chain couldn't be read.

```
gerrit change chain [<number|Change-Id>] [flags]
```

### Examples

```
  gerrit change chain
  gerrit change chain 12345
  gerrit change chain 12345 --json
```

### Options

```
  -h, --help   help for chain
      --json   print JSON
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

