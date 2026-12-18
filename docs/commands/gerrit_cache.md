## gerrit cache

Manage the completion cache

### Synopsis

Shell completion reads projects, groups, people, branches and your open changes
from a cache in ~/.cache/gerrit-cli (or $GERRIT_CACHE_DIR). Entries older than a
day (5 minutes for changes) are refreshed in the background as you complete.

### Examples

```
  gerrit cache refresh
  gerrit cache clear
```

### Options

```
  -h, --help   help for cache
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
* [gerrit cache clear](gerrit_cache_clear.md)	 - Delete the completion cache for every server
* [gerrit cache refresh](gerrit_cache_refresh.md)	 - Fetch completion values from the server now

