## gerrit config show

Show the settings in effect and where each one comes from

```
gerrit config show [flags]
```

### Examples

```
  gerrit config show
  GERRIT_HOST=review.example.com gerrit config show --json
```

### Options

```
  -h, --help   help for show
      --json   print JSON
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

* [gerrit config](gerrit_config.md)	 - Set up and show connection settings

