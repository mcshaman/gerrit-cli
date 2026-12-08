## gerrit change view

Show a change: status, votes, reviewers, files and comments

### Synopsis

Shows a change's status, votes, reviewers, files and comments; without a change,
the one HEAD belongs to (the Change-Id in its commit message).

```
gerrit change view [<number|Change-Id>] [flags]
```

### Examples

```
  gerrit change view
  gerrit change view 12345
  gerrit change view I8473b95934b5732ac55d26311a706c9c2bde9940 --all-comments
  gerrit change view 12345 --json | jq -r '.currentPatchSet.revision'
```

### Options

```
      --all-comments   show every comment, not only the latest 5
  -h, --help           help for view
      --json           print JSON
```

### Options inherited from parent commands

```
      --host string   Gerrit SSH host or ~/.ssh/config alias (env GERRIT_HOST)
      --port int      Gerrit SSH port; 0 leaves it to your ssh config (env GERRIT_PORT) (default 29418)
      --user string   Gerrit user name; empty leaves it to your ssh config (env GERRIT_USER)
```

### SEE ALSO

* [gerrit change](gerrit_change.md)	 - Find, inspect and update changes

