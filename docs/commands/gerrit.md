## gerrit

Work with Gerrit code review from the command line

### Synopsis

gerrit wraps Gerrit's SSH commands in friendly subcommands.

It connects with your own ssh setup (keys, agent, ~/.ssh/config), so anything
that works with `ssh -p 29418 <host> gerrit …` works here.

### Options

```
  -h, --help          help for gerrit
      --host string   Gerrit SSH host or ~/.ssh/config alias (env GERRIT_HOST)
      --port int      Gerrit SSH port; 0 leaves it to your ssh config (env GERRIT_PORT) (default 29418)
      --user string   Gerrit user name; empty leaves it to your ssh config (env GERRIT_USER)
```

### SEE ALSO

* [gerrit version](gerrit_version.md)	 - Print the CLI version and the Gerrit server's version

