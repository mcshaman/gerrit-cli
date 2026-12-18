## gerrit config

Set up and show connection settings

### Examples

```
  gerrit config init --host review.example.com
  gerrit config show
```

### Options

```
  -h, --help   help for config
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
* [gerrit config init](gerrit_config_init.md)	 - Write the config file with your Gerrit host, port and user
* [gerrit config show](gerrit_config_show.md)	 - Show the settings in effect and where each one comes from

