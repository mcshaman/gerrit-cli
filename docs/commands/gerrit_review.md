## gerrit review

Vote on and comment on a change's current patch set (gerrit change review)

### Synopsis

Shortcut for `gerrit change review`.

Vote on and comment on a change's current patch set (gerrit change review).

```
gerrit review <number|Change-Id> [flags]
```

### Examples

```
  gerrit review 12345 --label Code-Review=+2
  gerrit review 12345 -l Code-Review=-1 -m "Needs a test"
  gerrit review 12345 -l Code-Review=+1 -l Verified=+1 --dry-run
```

### Options

```
      --dry-run             print the ssh command instead of running it
  -h, --help                help for review
  -l, --label stringArray   vote as Name=value, e.g. Code-Review=+2 (repeatable)
  -m, --message string      comment to post on the change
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

