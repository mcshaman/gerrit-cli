## gerrit change rebase

Rebase a change onto the latest commit of its branch

### Synopsis

Rebases the change on the server, as the Rebase button in the web UI does: its
current patch set goes on top of the latest commit of its target branch (or of
the change it depends on), as a new patch set. Gerrit refuses when that would
conflict; `gerrit change conflicts` shows where, and how to rebase it locally.
Your clone isn't changed: `gerrit checkout` fetches the new patch set.

Without a change, it rebases the one HEAD belongs to (the Change-Id in its
commit message).

```
gerrit change rebase [<number|Change-Id>] [flags]
```

### Examples

```
  gerrit change rebase
  gerrit change rebase 12345
  gerrit change rebase 12345 --dry-run
```

### Options

```
      --dry-run   print the ssh command instead of running it
  -h, --help      help for rebase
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

