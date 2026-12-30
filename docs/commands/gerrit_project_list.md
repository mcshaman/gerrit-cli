## gerrit project list

List projects

```
gerrit project list [flags]
```

### Examples

```
  gerrit project list --prefix tools/
  gerrit project list --match api --description
  gerrit project list --json | jq -r '.[].name'
```

### Options

```
  -d, --description      include project descriptions
  -h, --help             help for list
  -i, --interactive      open the interactive view on a terminal, whatever the settings say (env GERRIT_INTERACTIVE)
      --json             print JSON
  -n, --limit int        list at most this many projects (0 for the server's limit)
  -m, --match string     only projects whose name contains this
  -I, --no-interactive   print the output instead of opening the interactive view
  -p, --prefix string    only projects whose name starts with this
```

### Options inherited from parent commands

```
      --host string   Gerrit SSH host or ~/.ssh/config alias (env GERRIT_HOST)
      --port int      Gerrit SSH port; 0 leaves it to your ssh config (env GERRIT_PORT) (default 29418)
      --user string   Gerrit user name; empty leaves it to your ssh config (env GERRIT_USER)
```

### SEE ALSO

* [gerrit project](gerrit_project.md)	 - Work with projects (repositories)

