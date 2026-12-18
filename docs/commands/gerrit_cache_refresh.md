## gerrit cache refresh

Fetch completion values from the server now

### Synopsis

Fetches the given kinds, or all of them. Branches are fetched for --project, or
for the current repository's project; they are skipped when there is neither.

```
gerrit cache refresh [projects|groups|accounts|changes|branches...] [flags]
```

### Examples

```
  gerrit cache refresh
  gerrit cache refresh accounts
  gerrit cache refresh branches --project tools/cli
```

### Options

```
  -h, --help             help for refresh
  -p, --project string   project whose branches to fetch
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

* [gerrit cache](gerrit_cache.md)	 - Manage the completion cache

