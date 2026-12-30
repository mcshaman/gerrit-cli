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
  -h, --help             help for members
  -i, --interactive      open the interactive view on a terminal, whatever the settings say (env GERRIT_INTERACTIVE)
      --json             print JSON
  -I, --no-interactive   print the output instead of opening the interactive view
      --recursive        include members of included groups
```

### Options inherited from parent commands

```
      --host string   Gerrit SSH host or ~/.ssh/config alias (env GERRIT_HOST)
      --port int      Gerrit SSH port; 0 leaves it to your ssh config (env GERRIT_PORT) (default 29418)
      --user string   Gerrit user name; empty leaves it to your ssh config (env GERRIT_USER)
```

### SEE ALSO

* [gerrit group](gerrit_group.md)	 - Work with groups of accounts

