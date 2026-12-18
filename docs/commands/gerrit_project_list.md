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
  -d, --description     include project descriptions
  -h, --help            help for list
      --json            print JSON
  -n, --limit int       list at most this many projects (0 for the server's limit)
  -m, --match string    only projects whose name contains this
  -p, --prefix string   only projects whose name starts with this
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

* [gerrit project](gerrit_project.md)	 - Work with projects (repositories)

