## gerrit change checkout

Fetch a change and switch to it in a local branch

### Synopsis

Fetches the change's current patch set (or --patch-set) into a branch named
change/<number>/<patch set> and switches to it. The branch tracks the change's
target branch, which is fetched too so that it's up to date, and `gerrit push`
from it uploads a new patch set. If the branch already exists and still holds
the patch set, it just switches to it; if you have committed there since, it
stops unless --force resets the branch.

Without a change, it takes the one HEAD belongs to (the Change-Id in its commit
message) and fetches its latest patch set, unless HEAD already is that.

```
gerrit change checkout [<number|Change-Id>] [flags]
```

### Examples

```
  gerrit change checkout
  gerrit change checkout 12345
  gerrit change checkout 12345 --patch-set 2
  gerrit change checkout 12345 --force --dry-run
```

### Options

```
      --dry-run         print the git commands instead of running them
      --force           reset the patch set's branch even if you committed there
  -h, --help            help for checkout
  -s, --patch-set int   patch set to check out (default: the current one)
      --remote string   git remote of the Gerrit server (default "origin")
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

