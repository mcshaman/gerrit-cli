## gerrit group members

List the members of a group

```
gerrit group members <group> [flags]
```

### Examples

```
  gerrit group members "Release Team"
  gerrit group members "Release Team" --recursive --json
```

### Options

```
  -h, --help        help for members
      --json        print JSON
      --recursive   include members of included groups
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

* [gerrit group](gerrit_group.md)	 - Work with groups of accounts

