## gerrit version

Print the CLI version and the Gerrit server's version

```
gerrit version [flags]
```

### Examples

```
  gerrit version
  gerrit version --host review.example.com
  gerrit version --client
  gerrit version --json
```

### Options

```
      --client   print only the CLI version, without contacting the server
  -h, --help     help for version
      --json     print JSON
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

