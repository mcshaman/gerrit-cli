## gerrit group list

List groups

```
gerrit group list [flags]
```

### Examples

```
  gerrit group list --match release
  gerrit group list --member alice
```

### Options

```
  -h, --help             help for list
  -i, --interactive      open the interactive view on a terminal, whatever the settings say (env GERRIT_INTERACTIVE)
      --json             print JSON
  -n, --limit int        list at most this many groups (0 for no limit)
  -m, --match string     only groups whose name contains this
      --member string    only groups this account (username or email) belongs to
  -I, --no-interactive   print the output instead of opening the interactive view
      --owned            only groups you own
  -p, --project string   only groups with rights on this project
```

### Options inherited from parent commands

```
      --host string   Gerrit SSH host or ~/.ssh/config alias (env GERRIT_HOST)
      --port int      Gerrit SSH port; 0 leaves it to your ssh config (env GERRIT_PORT) (default 29418)
      --user string   Gerrit user name; empty leaves it to your ssh config (env GERRIT_USER)
```

### SEE ALSO

* [gerrit group](gerrit_group.md)	 - Work with groups of accounts

