## gerrit push

Push the current commit to Gerrit for review (gerrit change push)

### Synopsis

Shortcut for `gerrit change push`.

Pushes HEAD to refs/for/<branch> on the remote, creating or updating a change
for each new commit. Gerrit's reply, with the change's address, is printed as git
shows it.

Without --branch, it pushes to the branch the current branch tracks. When that
isn't one on the remote, it asks Gerrit: if HEAD, or a commit it's built on,
belongs to a change, it pushes to that change's branch; failing that, to the
remote's default branch. It says which branch it chose, and why.

```
gerrit push [flags]
```

### Examples

```
  gerrit push
  gerrit push --branch stable --topic login-fix -r alice -r bob
  gerrit push --wip --hashtag ux --dry-run
```

### Options

```
  -b, --branch string          target branch (default: the branch the current branch tracks)
      --cc stringArray         CC someone (repeatable)
      --dry-run                print the git command instead of running it
      --hashtag stringArray    add a hashtag (repeatable)
  -h, --help                   help for push
      --ready                  mark the changes ready for review
      --remote string          git remote of the Gerrit server (default "origin")
  -r, --reviewer stringArray   add a reviewer (repeatable)
  -t, --topic string           set the changes' topic
      --wip                    mark the changes work in progress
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

