## gerrit group

Work with groups of accounts

### Examples

```
  gerrit group list --member alice
  gerrit group members "Release Team"
```

### Options

```
  -h, --help   help for group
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

* [gerrit](gerrit.md)	 - Work with Gerrit code review from the command line
* [gerrit group list](gerrit_group_list.md)	 - List groups
* [gerrit group members](gerrit_group_members.md)	 - List the members of a group

