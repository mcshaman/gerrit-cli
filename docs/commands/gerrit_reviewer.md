## gerrit reviewer

Add or remove a change's reviewers

### Examples

```
  gerrit reviewer add 12345 alice
  gerrit reviewer remove 12345 bob
```

### Options

```
  -h, --help   help for reviewer
```

### Options inherited from parent commands

```
      --host string   Gerrit SSH host or ~/.ssh/config alias (env GERRIT_HOST)
      --port int      Gerrit SSH port; 0 leaves it to your ssh config (env GERRIT_PORT) (default 29418)
      --user string   Gerrit user name; empty leaves it to your ssh config (env GERRIT_USER)
```

### SEE ALSO

* [gerrit](gerrit.md)	 - Work with Gerrit code review from the command line
* [gerrit reviewer add](gerrit_reviewer_add.md)	 - Add people or groups as reviewers of a change
* [gerrit reviewer remove](gerrit_reviewer_remove.md)	 - Remove reviewers from a change

