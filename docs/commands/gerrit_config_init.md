## gerrit config init

Write the config file with your Gerrit host, port and user

### Synopsis

Writes the config file (~/.config/gerrit-cli/config.yaml, or $GERRIT_CONFIG).
Values come from --host, --port and --user; without --host it asks for the host.

```
gerrit config init [flags]
```

### Examples

```
  gerrit config init --host review.example.com
  gerrit config init --host review --port 0   # ssh config alias decides port and user
```

### Options

```
      --force   replace an existing config file
  -h, --help    help for init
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

