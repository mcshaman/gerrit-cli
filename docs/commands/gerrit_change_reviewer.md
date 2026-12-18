## gerrit change reviewer

Add or remove a change's reviewers

### Examples

```
  gerrit change reviewer add 12345 alice
  gerrit change reviewer remove 12345 bob
```

### Options

```
  -h, --help   help for reviewer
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
* [gerrit change reviewer add](gerrit_change_reviewer_add.md)	 - Add people or groups as reviewers of a change
* [gerrit change reviewer remove](gerrit_change_reviewer_remove.md)	 - Remove reviewers from a change

