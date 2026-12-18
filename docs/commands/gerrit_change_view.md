## gerrit change view

Show a change: status, votes, reviewers, files and comments

### Synopsis

Shows a change's status, votes, reviewers, files and comments; without a change,
the one HEAD belongs to (the Change-Id in its commit message).

It follows the web UI's change page: the subject, then the change's details, with
the owner's and each reviewer's Code-Review vote next to their name, positive in
green and negative in red; every vote on the current patch set by label; then the
commit message, files and latest comments. `gerrit change chain` shows the
changes it depends on and those that depend on it.

With an HTTP access token (see `gerrit --help`), it reads Gerrit's
REST API too and shows, in place of the votes, the web UI's Submit Requirements (a
green tick or grey cross each, with the votes on the labels it uses) and Trigger
Votes (labels no requirement uses, which start automation such as builds). If
the token is set but the REST API can't be reached with it, it stops with the error.

The status is the web UI's: Merged (dark grey) or Abandoned (light grey, struck
through) for a closed change; for an open one Merge Conflict (red) and Work in
Progress (brown), as they apply, or else Active (yellow). Merge Conflict needs the
HTTP access token or a server that computes mergeability for searches
(change.mergeabilityComputationBehavior, off by default); --json then includes
"mergeable". `gerrit change conflicts` checks with git instead. Set NO_COLOR to
turn colour off.

```
gerrit change view [<number|Change-Id>] [flags]
```

### Examples

```
  gerrit change view
  gerrit change view 12345
  gerrit change view I8473b95934b5732ac55d26311a706c9c2bde9940 --all-comments
  gerrit change view 12345 --json | jq -r '.currentPatchSet.revision'
```

### Options

```
      --all-comments   show every comment, not only the latest 5
  -h, --help           help for view
      --json           print JSON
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

* [gerrit change](gerrit_change.md)	 - Find, inspect and update changes

