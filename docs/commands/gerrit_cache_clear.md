## gerrit cache clear

Delete the completion cache for every server

```
gerrit cache clear [flags]
```

### Examples

```
  gerrit cache clear
```

### Options

```
  -h, --help   help for clear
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

