## gerrit change conflicts

Check whether a change merges cleanly into its branch

### Synopsis

Checks whether the change's current patch set merges cleanly into the latest
commit of its target branch, as Gerrit does before it lets you submit. It fetches
both into the clone you're in and merges them in memory with git (2.38 or later),
so your working tree and branches stay as they are.

It follows the project's submit settings, read from refs/meta/config: when the
branch only takes fast-forwards, a change not on top of it needs a rebase; when
content merges are off, a file changed on both sides conflicts. Settings it
can't read (a parent project's are often for administrators only) take Gerrit's
defaults, and it says so. Gerrit merges with its own code, so in rare cases its
answer still differs.

Without a change, it checks the one HEAD belongs to (the Change-Id in its commit
message).

Exit status: 0 when it merges cleanly or the change is closed, 1 when it
conflicts, 2 when the check couldn't be done.

```
gerrit change conflicts [<number|Change-Id>] [flags]
```

### Examples

```
  gerrit change conflicts
  gerrit change conflicts 12345
  gerrit change conflicts 12345 --json
```

### Options

```
  -h, --help            help for conflicts
      --json            print JSON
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

