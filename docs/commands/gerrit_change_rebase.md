## gerrit change rebase

Rebase a change, or its whole chain, onto the latest commit of its branch

### Synopsis

Rebases the change on the server, as the Rebase button in the web UI does: its
current patch set goes on top of the latest commit of its target branch (or of
the change it depends on), as a new patch set. Gerrit refuses when that would
conflict; `gerrit change conflicts` shows where, and how to rebase it locally.
Your clone isn't changed: `gerrit checkout` fetches the new patch set.

--chain is the web UI's "Rebase all ancestors": it rebases every open change this
one is built on too, from the bottom of the chain up, whoever owns them. Changes
built on this one stay as they are, so name the top one to rebase a whole chain.
When one of them conflicts, the ones below it stay rebased; with an HTTP access
token (see `gerrit --help`), Gerrit rebases all of them or none.

Without a change, it rebases the one HEAD belongs to (the Change-Id in its
commit message).

```
gerrit change rebase [<number|Change-Id>] [flags]
```

### Examples

```
  gerrit change rebase
  gerrit change rebase 12345
  gerrit change rebase 12345 --chain
  gerrit change rebase 12345 --dry-run
```

### Options

```
      --chain     also rebase every open change it is built on
      --dry-run   print the ssh or curl commands instead of running them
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

